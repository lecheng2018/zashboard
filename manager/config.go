package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Object = map[string]any

type Rule struct {
	Type    string `json:"type"`
	Value   string `json:"value"`
	Target  string `json:"target"`
	Enabled bool   `json:"enabled"`
}

type Category struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	Target   string `json:"target"`
	Enabled  bool   `json:"enabled"`
}

type Model struct {
	Providers     map[string]Object `json:"providers"`
	Groups        []Object          `json:"groups"`
	RuleProviders map[string]Object `json:"ruleProviders"`
	Rules         []Rule            `json:"rules"`
	Categories    []Category        `json:"categories"`
}

type Record struct {
	Base     string `json:"base"`
	Expected string `json:"expected"`
	Model    Model  `json:"model"`
}

type Request struct {
	Revision string `json:"revision"`
	Model    Model  `json:"model"`
}

type Snapshot struct {
	Config []byte `json:"config"`
	Record []byte `json:"record"`
	Draft  []byte `json:"draft,omitempty"`
}

func hash(parts ...[]byte) string {
	h := sha256.New()
	for _, part := range parts {
		fmt.Fprintf(h, "%d:", len(part))
		h.Write(part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func decodeConfig(raw []byte) (*yaml.Node, error) {
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("configuration must be a YAML mapping")
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, errors.New("only one YAML document is supported")
	}
	var check Object
	if err := doc.Decode(&check); err != nil {
		return nil, err
	}
	return &doc, nil
}

func field(doc *yaml.Node, name string) *yaml.Node {
	root := doc.Content[0]
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			return root.Content[i+1]
		}
	}
	return nil
}

func setField(doc *yaml.Node, name string, value any) error {
	node := new(yaml.Node)
	if err := node.Encode(value); err != nil {
		return err
	}
	root := doc.Content[0]
	for i := 0; i < len(root.Content); i += 2 {
		if root.Content[i].Value == name {
			node.HeadComment = root.Content[i+1].HeadComment
			root.Content[i+1] = node
			return nil
		}
	}
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, node)
	return nil
}

func importRecord(raw []byte) (Record, error) {
	doc, err := decodeConfig(raw)
	if err != nil {
		return Record{}, err
	}
	model := Model{Providers: map[string]Object{}, Groups: []Object{}, RuleProviders: map[string]Object{}, Rules: []Rule{}, Categories: []Category{}}
	for name, dest := range map[string]any{"proxy-providers": &model.Providers, "proxy-groups": &model.Groups, "rule-providers": &model.RuleProviders} {
		if node := field(doc, name); node != nil {
			if err := node.Decode(dest); err != nil {
				return Record{}, fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	if model.Providers == nil {
		model.Providers = map[string]Object{}
	}
	if model.RuleProviders == nil {
		model.RuleProviders = map[string]Object{}
	}
	if model.Groups == nil {
		model.Groups = []Object{}
	}
	return Record{Base: string(raw), Expected: hash(raw), Model: model}, nil
}

var domainPattern = regexp.MustCompile(`^(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(?:\.(?i:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?))*$`)

func nameOK(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && !strings.ContainsAny(name, ",\r\n\x00") && len(name) <= 200
}

func stringList(value any) ([]string, error) {
	if value == nil {
		return nil, nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var result []string
	err = json.Unmarshal(data, &result)
	return result, err
}

func compose(record Record, model Model) ([]byte, error) {
	doc, err := decodeConfig([]byte(record.Base))
	if err != nil {
		return nil, err
	}
	targets := map[string]bool{"DIRECT": true, "REJECT": true, "REJECT-DROP": true, "PASS": true, "COMPATIBLE": true}
	var proxies []Object
	if node := field(doc, "proxies"); node != nil {
		if err := node.Decode(&proxies); err != nil {
			return nil, err
		}
	}
	for _, proxy := range proxies {
		if name, ok := proxy["name"].(string); ok {
			targets[name] = true
		}
	}
	for _, group := range model.Groups {
		name, ok := group["name"].(string)
		if !ok || !nameOK(name) || targets[name] {
			return nil, fmt.Errorf("invalid or duplicate group name: %q", name)
		}
		targets[name] = true
	}
	for name, provider := range model.Providers {
		if !nameOK(name) {
			return nil, fmt.Errorf("invalid provider name: %q", name)
		}
		kind, _ := provider["type"].(string)
		if kind != "http" && kind != "file" && kind != "inline" {
			return nil, fmt.Errorf("provider %s has invalid type", name)
		}
		if kind == "http" {
			u, err := url.Parse(fmt.Sprint(provider["url"]))
			if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
				return nil, fmt.Errorf("provider %s needs an HTTP(S) URL", name)
			}
		}
	}
	for _, group := range model.Groups {
		uses, err := stringList(group["use"])
		if err != nil {
			return nil, errors.New("group use must be a list of names")
		}
		for _, name := range uses {
			if _, ok := model.Providers[name]; !ok {
				return nil, fmt.Errorf("group %s references missing provider %s", group["name"], name)
			}
		}
		members, err := stringList(group["proxies"])
		if err != nil {
			return nil, errors.New("group proxies must be a list of names")
		}
		for _, name := range members {
			if !targets[name] {
				return nil, fmt.Errorf("group %s references unknown proxy/group %s; use providers through use", group["name"], name)
			}
		}
	}
	var baseRules []string
	if node := field(doc, "rules"); node != nil {
		if err := node.Decode(&baseRules); err != nil {
			return nil, err
		}
	}
	rules := make([]string, 0, len(baseRules)+len(model.Rules)+len(model.Categories))
	for _, rule := range model.Rules {
		if !rule.Enabled {
			continue
		}
		if !targets[rule.Target] || !nameOK(rule.Target) {
			return nil, fmt.Errorf("unknown rule target: %s", rule.Target)
		}
		if strings.ContainsAny(rule.Value, ",\r\n\x00") || rule.Value == "" {
			return nil, errors.New("invalid rule value")
		}
		switch rule.Type {
		case "DOMAIN", "DOMAIN-SUFFIX":
			if len(rule.Value) > 253 || !domainPattern.MatchString(rule.Value) || net.ParseIP(rule.Value) != nil {
				return nil, errors.New("enter a domain without scheme, path or wildcard (use punycode for international domains)")
			}
		case "DOMAIN-KEYWORD":
		case "IP-CIDR", "IP-CIDR6":
			ip, _, err := net.ParseCIDR(rule.Value)
			if err != nil || ((ip.To4() == nil) != (rule.Type == "IP-CIDR6")) {
				return nil, errors.New("invalid CIDR address")
			}
		default:
			return nil, fmt.Errorf("unsupported custom rule type: %s", rule.Type)
		}
		rules = append(rules, rule.Type+","+rule.Value+","+rule.Target)
	}
	for _, category := range model.Categories {
		if !nameOK(category.Name) {
			return nil, errors.New("category needs a valid name")
		}
		if !category.Enabled {
			continue
		}
		if _, ok := model.RuleProviders[category.Provider]; !ok || !nameOK(category.Provider) {
			return nil, fmt.Errorf("missing category rule provider: %s", category.Provider)
		}
		if !targets[category.Target] || !nameOK(category.Target) {
			return nil, fmt.Errorf("unknown category target: %s", category.Target)
		}
		rules = append(rules, "RULE-SET,"+category.Provider+","+category.Target)
	}
	rules = append(rules, baseRules...)
	fields := []struct {
		name  string
		value any
	}{
		{"proxy-providers", model.Providers},
		{"proxy-groups", model.Groups},
		{"rule-providers", model.RuleProviders},
		{"rules", rules},
	}
	for _, entry := range fields {
		if err := setField(doc, entry.name, entry.value); err != nil {
			return nil, err
		}
	}
	return yaml.Marshal(doc)
}

func atomicWrite(path string, data []byte) error {
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".zashboard-*")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if err := file.Chmod(0600); err != nil {
		file.Close()
		return err
	}
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err != nil {
		return err
	}
	parent, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}

func marshal(value any) []byte {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		panic(err)
	}
	return data
}
