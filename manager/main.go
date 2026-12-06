package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Manager struct {
	mu                                               sync.Mutex
	config, workdir, state, binary, token, coreToken string
	core                                             *url.URL
	client                                           *http.Client
}

type State struct {
	Revision    string `json:"revision"`
	Model       Model  `json:"model"`
	Conflict    bool   `json:"conflict"`
	Dirty       bool   `json:"dirty"`
	CanRollback bool   `json:"canRollback"`
}

func (m *Manager) path(name string) string { return filepath.Join(m.state, name+".json") }

func (m *Manager) snapshot() (Snapshot, error) {
	config, err := os.ReadFile(m.config)
	if err != nil {
		return Snapshot{}, err
	}
	record, err := os.ReadFile(m.path("active"))
	if err != nil {
		return Snapshot{}, err
	}
	draft, err := os.ReadFile(m.path("draft"))
	if err != nil && !os.IsNotExist(err) {
		return Snapshot{}, err
	}
	return Snapshot{Config: config, Record: record, Draft: draft}, nil
}

func revision(s Snapshot) string { return hash(s.Config, s.Record, s.Draft) }

func (m *Manager) load() (State, Record, Snapshot, error) {
	s, err := m.snapshot()
	if err != nil {
		return State{}, Record{}, s, err
	}
	var record Record
	if err := json.Unmarshal(s.Record, &record); err != nil {
		return State{}, record, s, err
	}
	model := record.Model
	if len(s.Draft) != 0 {
		model = Model{}
		if err := json.Unmarshal(s.Draft, &model); err != nil {
			return State{}, record, s, err
		}
	}
	_, backupErr := os.Stat(m.path("backup"))
	return State{Revision: revision(s), Model: model, Conflict: hash(s.Config) != record.Expected, Dirty: len(s.Draft) > 0, CanRollback: backupErr == nil}, record, s, nil
}

func (m *Manager) restore(s Snapshot) error {
	if err := atomicWrite(m.config, s.Config); err != nil {
		return err
	}
	if err := atomicWrite(m.path("active"), s.Record); err != nil {
		return err
	}
	if len(s.Draft) > 0 {
		return atomicWrite(m.path("draft"), s.Draft)
	}
	return remove(m.path("draft"))
}

func remove(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (m *Manager) reload() error {
	data := marshal(map[string]string{"path": m.config})
	req, err := http.NewRequest(http.MethodPut, m.core.String()+"/configs?force=true", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+m.coreToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := m.client.Do(req)
	if err != nil {
		return errors.New("Mihomo reload failed: controller unavailable")
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
	if res.StatusCode != http.StatusNoContent {
		return fmt.Errorf("Mihomo rejected reload (HTTP %d)", res.StatusCode)
	}
	return nil
}

func (m *Manager) validate(raw []byte) error {
	file, err := os.CreateTemp(m.workdir, ".zashboard-check-*.yaml")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return err
	}
	_, err = file.Write(raw)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.binary, "-t", "-d", m.workdir, "-f", path)
	cmd.Dir = m.workdir
	if err := cmd.Run(); err != nil {
		return errors.New("Mihomo configuration validation failed; check provider formats, group references and rule syntax")
	}
	return nil
}

func (m *Manager) transaction(before, after Snapshot) error {
	if err := atomicWrite(m.path("backup"), marshal(before)); err != nil {
		return err
	}
	if err := atomicWrite(m.path("pending"), marshal(before)); err != nil {
		return err
	}
	applyErr := m.restore(after)
	if applyErr == nil {
		applyErr = m.reload()
	}
	if applyErr != nil {
		restoreErr := m.restore(before)
		if restoreErr == nil {
			restoreErr = m.reload()
		}
		if restoreErr != nil {
			return fmt.Errorf("%v; recovery incomplete: %v; pending journal retained, fix controller access and restart manager", applyErr, restoreErr)
		}
		if err := remove(m.path("pending")); err != nil {
			return err
		}
		return fmt.Errorf("%v; previous configuration restored", applyErr)
	}
	return remove(m.path("pending"))
}

func (m *Manager) initialize() error {
	if err := os.MkdirAll(m.state, 0700); err != nil {
		return err
	}
	if err := os.Chmod(m.state, 0700); err != nil {
		return err
	}
	if pending, err := os.ReadFile(m.path("pending")); err == nil {
		var before Snapshot
		if err := json.Unmarshal(pending, &before); err != nil {
			return err
		}
		if err := m.restore(before); err != nil {
			return err
		}
		if err := m.reload(); err != nil {
			return fmt.Errorf("recovering interrupted apply: %w", err)
		}
		if err := remove(m.path("pending")); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if _, err := os.Stat(m.path("active")); os.IsNotExist(err) {
		raw, err := os.ReadFile(m.config)
		if err != nil {
			return err
		}
		record, err := importRecord(raw)
		if err != nil {
			return err
		}
		return atomicWrite(m.path("active"), marshal(record))
	} else {
		return err
	}
}

func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, status int, err error) {
	respond(w, status, map[string]string{"message": err.Error()})
}

func (m *Manager) manage(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := os.Stat(m.path("pending")); err == nil {
		fail(w, 503, errors.New("an interrupted transaction requires recovery; restart manager"))
		return
	}
	state, record, before, err := m.load()
	if err != nil {
		fail(w, 500, errors.New("cannot read manager state"))
		return
	}
	if r.URL.Path == "/manager/state" && r.Method == http.MethodGet {
		respond(w, 200, state)
		return
	}
	if r.Method != http.MethodPost {
		fail(w, 405, errors.New("method not allowed"))
		return
	}
	if r.URL.Path != "/manager/draft" && r.URL.Path != "/manager/preview" && r.URL.Path != "/manager/apply" && r.URL.Path != "/manager/rollback" && r.URL.Path != "/manager/import" {
		http.NotFound(w, r)
		return
	}
	var request Request
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		fail(w, 400, errors.New("invalid management request"))
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		fail(w, 400, errors.New("only one JSON object is allowed"))
		return
	}
	if request.Revision == "" || request.Revision != state.Revision {
		fail(w, 409, errors.New("configuration changed; refresh before saving"))
		return
	}
	if state.Conflict && r.URL.Path != "/manager/import" {
		fail(w, 409, errors.New("configuration was edited outside manager; explicitly re-import before editing"))
		return
	}
	switch r.URL.Path {
	case "/manager/import":
		record, err = importRecord(before.Config)
		if err == nil {
			err = atomicWrite(m.path("active"), marshal(record))
		}
		if err == nil {
			err = remove(m.path("draft"))
		}
	case "/manager/rollback":
		var raw []byte
		raw, err = os.ReadFile(m.path("backup"))
		var backup Snapshot
		if err == nil {
			err = json.Unmarshal(raw, &backup)
		}
		if err == nil {
			err = m.validate(backup.Config)
		}
		if err == nil {
			current, readErr := m.snapshot()
			if readErr != nil || revision(current) != state.Revision {
				fail(w, 409, errors.New("configuration changed during validation; refresh before restoring"))
				return
			}
			err = m.transaction(before, backup)
		}
	default:
		var candidate []byte
		candidate, err = compose(record, request.Model)
		if err != nil {
			fail(w, 400, err)
			return
		}
		if r.URL.Path == "/manager/preview" {
			respond(w, 200, map[string]string{"yaml": string(candidate)})
			return
		}
		if r.URL.Path == "/manager/draft" {
			err = atomicWrite(m.path("draft"), marshal(request.Model))
		} else {
			err = m.validate(candidate)
			if err == nil {
				record.Model = request.Model
				record.Expected = hash(candidate)
				after := Snapshot{Config: candidate, Record: marshal(record)}
				current, readErr := m.snapshot()
				if readErr != nil || revision(current) != state.Revision {
					fail(w, 409, errors.New("configuration changed during validation; refresh before applying"))
					return
				}
				err = m.transaction(before, after)
			}
		}
	}
	if err != nil {
		fail(w, 422, err)
		return
	}
	state, _, _, err = m.load()
	if err != nil {
		fail(w, 500, err)
		return
	}
	respond(w, 200, state)
}

func (m *Manager) handler(ui string) http.Handler {
	proxy := httputil.NewSingleHostReverseProxy(m.core)
	director := proxy.Director
	proxy.Director = func(r *http.Request) {
		director(r)
		r.Host = m.core.Host
		r.Header.Set("Authorization", "Bearer "+m.coreToken)
		r.Header.Del("Cookie")
		r.Header.Del("Origin")
		query := r.URL.Query()
		query.Del("token")
		r.URL.RawQuery = query.Encode()
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		fail(w, 502, errors.New("Mihomo controller unavailable"))
	}
	files := http.StripPrefix("/ui/", http.FileServer(http.Dir(ui)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/" || r.URL.Path == "/ui" {
			http.Redirect(w, r, "/ui/", 302)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/ui/") {
			files.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Host != r.Host || (u.Scheme != "http" && u.Scheme != "https") {
				fail(w, 403, errors.New("cross-origin API access is disabled"))
				return
			}
		}
		provided := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") && !strings.HasPrefix(r.URL.Path, "/manager/") {
			provided = r.URL.Query().Get("token")
		}
		a, b := shaToken(provided), shaToken(m.token)
		if subtle.ConstantTimeCompare(a, b) != 1 {
			fail(w, 401, errors.New("unauthorized"))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/manager/") {
			m.manage(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func shaToken(value string) []byte { return []byte(hash([]byte(value))) }

func run() error {
	listen := flag.String("listen", "127.0.0.1:9091", "listen address; expose only to trusted LAN or behind HTTPS")
	config := flag.String("config", "", "existing Mihomo startup configuration")
	workdir := flag.String("workdir", "", "Mihomo -d directory (defaults to configuration directory)")
	state := flag.String("state-dir", "", "private manager state directory")
	binary := flag.String("mihomo", "mihomo", "Mihomo executable")
	core := flag.String("controller", "http://127.0.0.1:9090", "loopback Mihomo controller URL")
	tokenFile := flag.String("token-file", "", "file containing manager token (at least 16 characters)")
	coreTokenFile := flag.String("core-token-file", "", "file containing Mihomo secret (defaults to manager token)")
	ui := flag.String("ui", "dist", "dashboard build directory")
	flag.Parse()
	if *config == "" || *tokenFile == "" {
		return errors.New("-config and -token-file are required")
	}
	configPath, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	configPath, err = filepath.EvalSymlinks(configPath)
	if err != nil {
		return err
	}
	if *workdir == "" {
		*workdir = filepath.Dir(configPath)
	}
	*workdir, err = filepath.Abs(*workdir)
	if err != nil {
		return err
	}
	if *state == "" {
		*state = filepath.Join(*workdir, ".zashboard-manager")
	}
	*state, err = filepath.Abs(*state)
	if err != nil {
		return err
	}
	info, err := os.Stat(*ui)
	if err != nil || !info.IsDir() {
		return errors.New("-ui must point to the built dashboard directory")
	}
	*ui, err = filepath.Abs(*ui)
	if err != nil {
		return err
	}
	*ui, err = filepath.EvalSymlinks(*ui)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*state, 0700); err != nil {
		return err
	}
	*state, err = filepath.EvalSymlinks(*state)
	if err != nil {
		return err
	}
	privatePaths := []string{configPath, *state, *tokenFile}
	if *coreTokenFile != "" {
		privatePaths = append(privatePaths, *coreTokenFile)
	}
	for _, private := range privatePaths {
		private, err = filepath.Abs(private)
		if err != nil {
			return err
		}
		private, err = filepath.EvalSymlinks(private)
		if err != nil {
			return err
		}
		if private == *ui || strings.HasPrefix(private, *ui+string(os.PathSeparator)) {
			return errors.New("private configuration, state and token files must not be inside the public UI directory")
		}
	}
	data, err := os.ReadFile(*tokenFile)
	if err != nil {
		return err
	}
	token := strings.TrimSpace(string(data))
	if len(token) < 16 {
		return errors.New("manager token must have at least 16 characters")
	}
	coreToken := token
	if *coreTokenFile != "" {
		data, err = os.ReadFile(*coreTokenFile)
		if err != nil {
			return err
		}
		coreToken = strings.TrimSpace(string(data))
	}
	coreURL, err := url.Parse(*core)
	if err != nil || coreURL.Host == "" || (coreURL.Scheme != "http" && coreURL.Scheme != "https") || coreURL.User != nil || coreURL.RawQuery != "" || coreURL.Fragment != "" || (coreURL.Path != "" && coreURL.Path != "/") {
		return errors.New("invalid loopback controller URL")
	}
	coreURL.Path = ""
	host := coreURL.Hostname()
	if host != "localhost" && (net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback()) {
		return errors.New("controller must use a loopback address")
	}
	executable, err := exec.LookPath(*binary)
	if err != nil {
		return err
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return err
	}
	m := &Manager{config: configPath, workdir: *workdir, state: *state, binary: executable, core: coreURL, token: token, coreToken: coreToken, client: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if err := os.MkdirAll(m.state, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(m.state, "manager.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("another manager is using this state directory")
	}
	if err := m.initialize(); err != nil {
		return err
	}
	server := &http.Server{Addr: *listen, Handler: m.handler(*ui), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	log.Printf("zashboard manager listening on %s; dashboard at /ui/", *listen)
	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
