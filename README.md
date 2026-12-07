# zashboard

<p align="center">
  <img src="./readme/pc.png" height="300">
  <img src="./readme/mobile.png" height="300">
</p>

## **Requirement**

Browser support

- Chrome 111 (released March 2023)
- Firefox 128 (released July 2024)
- Safari 16.4 (released March 2023)
- Not supported on iOS 16.4 jailbroken version.

## **Download**

本 fork 不单独发布安装包；含配置管理能力的产物请按下方「构建与启动」生成。以下官方面板包由上游 [Zephyruso/zashboard](https://github.com/Zephyruso/zashboard) 提供，**不包含**本仓库的 `zashboard-manager` 管理能力：

> [!WARNING]
> Support for sing-box has been removed. [Learn more about this
> decision](./docs/sing-box-deprecation.md).

release:

- [dist.zip (7.81 MB)](https://github.com/Zephyruso/zashboard/releases/latest/download/dist.zip) – Includes better font-loading experience.
- [dist-no-fonts.zip (1.44 MB)](https://github.com/Zephyruso/zashboard/releases/latest/download/dist-no-fonts.zip) – No fonts included, uses system fonts only.
- [dist-cdn-fonts.zip (1.44 MB)](https://github.com/Zephyruso/zashboard/releases/latest/download/dist-cdn-fonts.zip) – Fonts loaded from unpkg.com, If you have trouble connecting to unpkg.com, **you may experience slow page loading**.
- [dist-firasans-only.zip (1.67 MB)](https://github.com/Zephyruso/zashboard/releases/latest/download/dist-firasans-only.zip) – Only with FiraSans Font
- [dist-misans-only.zip (3.54 MB)](https://github.com/Zephyruso/zashboard/releases/latest/download/dist-misans-only.zip) – Only with MiSans Font
- [dist-pingfang-only.zip (3.25 MB)](https://github.com/Zephyruso/zashboard/releases/latest/download/dist-pingfang-only.zip) – Only with PingFang Font
- [dist-sarasa-only.zip (3.67 MB)](https://github.com/Zephyruso/zashboard/releases/latest/download/dist-sarasa-only.zip) – Only with Sarasa Font

dev:

- [gh-pages.zip (7.81 MB)](https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages.zip)
- [gh-pages-no-fonts.zip (1.44 MB)](https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages-no-fonts.zip)
- [gh-pages-cdn-fonts.zip (1.44 MB)](https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages-cdn-fonts.zip)
- [gh-pages-firasans-only.zip (1.67 MB)](https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages-firasans-only.zip)
- [gh-pages-misans-only.zip (3.54 MB)](https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages-misans-only.zip)
- [gh-pages-pingfang-only.zip (3.25 MB)](https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages-pingfang-only.zip)
- [gh-pages-sarasa-only.zip (3.67 MB)](https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages-sarasa-only.zip)

## **Docker Setup**

To run zashboard via Docker, use the following command:

```
docker run -d -p 80:80 ghcr.io/zephyruso/zashboard:latest
```

## Mihomo 裸核配置管理

此版本增加了可选的 `zashboard-manager` 同机管理服务，支持代理提供商、策略组、域名/IP 分流、分类规则和规则集的增删改。普通 Mihomo 连接不受影响；连接管理服务后才显示“配置管理”。**只替换静态面板文件不能获得持久化管理能力。**

### 构建与启动

需要 Node/pnpm，以及 Go 1.23+。管理器目前面向 Linux，构建不依赖 C 运行库：

```sh
pnpm install --frozen-lockfile
pnpm build
pnpm build:manager
```

前端生成在 `dist/`，管理器生成在 `release/`，分别支持 Linux amd64、arm64 和 armv7（文件名 `linux-arm`）。将对应管理器和完整 `dist/` 复制到 Mihomo 所在机器，使用运行 Mihomo 的同一个非特权用户运行。

1. 先备份原配置，并确认 Mihomo 用固定的本地配置文件启动，例如 `mihomo -d /opt/mihomo -f /opt/mihomo/config.yaml`。其控制接口应监听 `127.0.0.1:9090` 并设置非空 `secret`。
2. 在 UI 目录之外创建仅该用户可读的令牌文件，例如 `/opt/mihomo/manager-token`，内容为至少 16 字符的随机令牌，权限 `0600`。另建 `/opt/mihomo/core-token`，内容与现有 Mihomo `secret` 相同；不要把令牌放进命令参数或公开链接。
3. 启动管理器（路径按实际位置调整）：

```sh
./zashboard-manager-linux-amd64 \
  -listen 127.0.0.1:9091 \
  -config /opt/mihomo/config.yaml \
  -workdir /opt/mihomo \
  -mihomo /usr/local/bin/mihomo \
  -controller http://127.0.0.1:9090 \
  -token-file /opt/mihomo/manager-token \
  -core-token-file /opt/mihomo/core-token \
  -ui /opt/zashboard/dist
```

4. 打开 `http://127.0.0.1:9091/ui/`。在面板连接设置中填写**管理器**的地址、端口 `9091` 和管理令牌，而非裸核的端口与密钥。如需局域网访问，将 `-listen` 改为可信 LAN 地址；优先使用同源 HTTPS 反向代理，转发 WebSocket，不要暴露到公网。

`-core-token-file` 可省略，此时使用管理令牌访问 Mihomo。`-state-dir` 默认为 `-workdir` 目录下的 `.zashboard-manager`。管理器需要读写配置所在目录、工作目录和状态目录，且 `-workdir` 必须与核心的 `-d` 一致。请在核心可用后启动管理器，并自行配置所用系统的进程守护。

注意：给原本无 `secret` 的 Mihomo 新增 `secret` 时，热重载（`PUT /configs`）**不会启用鉴权**，必须完整重启核心进程才生效。验证方式是访问未鉴权的 `/proxies`，返回 `401` 才算锁上（`/version` 与 `/configs` 本身免鉴权，不能用来判断）。

### 使用与恢复

- **保存草稿**只保存管理数据，不改变运行配置。**校验并应用**先运行指定 Mihomo 的 `-t` 校验，再原子写文件并调用核心重载；失败会恢复旧文件并尝试恢复运行配置。
- 新规则优先级为“域名/IP 分流 → 分类规则 → 原有规则”，同类列表从上向下匹配；需要 Mihomo 处于 `rule` 模式。分流目标可选择策略组，分类规则通过规则集（`RULE-SET`）绑定目标。订阅 URL 必须是 Mihomo 代理提供商格式，不自动转换机场的完整配置/其他订阅格式。
- 连接详情中有主机域名时，可点击“为此域名创建分流”，进入预填域名的管理页；IP 地址不显示此入口。
- 原配置的 DNS、TUN、独立节点等保持原意；原有 `rules` 作为基础规则保留，不在新列表中重复显示。提供商、策略组、规则集导入为可编辑条目，高级 JSON 保留未展示的字段。已存在对象名称不允许直接改名，避免静默破坏引用。
- 在面板删除代理提供商时，会自动从所有策略组的 `use` 解除引用；不会删除策略组或分流规则，也不会自动改成直连。若删除后组内已无节点／提供商，页面会提示补充，应用仍需通过 Mihomo 校验。
- 添加提供商时默认关联已有提供商引用的组及空组，纯手动节点组默认不选；添加／编辑弹窗可一次勾选关联的策略组。`include-all`／`include-all-providers` 的组由核心自动纳入新提供商，无需添加重复引用。策略组编辑器也会显示缺失的旧引用供取消。
- 被基础规则或其他策略组引用的策略组、被规则引用的规则集不能直接删除；先解除引用。基础规则需要在原 YAML 中调整。新分类名称仅是面板标签，不会自动下载“AI/流媒体”等规则，请添加对应规则集。
- **恢复上一版**恢复最近一次应用前的配置和草稿。仅保留一份上一版；每次进入应用／恢复事务时会覆盖它。整个状态目录包含订阅链接与完整备份，应与配置文件一起备份，不能放在公开 UI 目录下。
- 外部改动或旧标签页提交会被拒绝。重新读取可解决旧版本提交；外部文件改动需要显式“重新导入当前配置”，这会清除草稿，并把当前生效规则纳入基础规则。其他程序持续覆写同一文件不受管理器锁约束，请停用此类写入任务。
- 中断应用的恢复日志为 `pending.json`。若核心不可用导致恢复未完成，管理接口返回错误并保留日志；修复控制接口后重启管理器完成恢复，**不要直接删除日志**。
- 管理令牌拥有配置写入和核心 API 的完整权限，订阅下载与高级字段可访问核心运行用户能访问的资源。仅授权可信管理员，使用最小系统权限，并避免面板的“更新 UI”覆盖自定义管理版；原有静态 Docker 镜像不包含该管理服务。

### 验证

```sh
(cd manager && go test ./...)
pnpm type-check
pnpm build
MANAGER_BIN="$PWD/release/zashboard-manager-linux-amd64" \
  MIHOMO_BIN=/path/to/mihomo CHROME_BIN=/path/to/chrome pnpm test:manager
pnpm test:setup
```

集成测试只使用临时配置、回环地址和独立进程，验证真实提供商/策略组、规则匹配流量、草稿、校验拒绝、恢复、重启持久化、冲突及桌面/手机界面。运行测试需要已构建的 `dist/` 和可用的 Chrome；截图输出至 `.cache/`。未设置 `MANAGER_BIN` 时测试默认使用 `.tools/zashboard-manager`，重跑 `scripts/build-manager.sh` 后需把最新产物同步到该路径，否则测的是旧构建的行为。

## Tips

1. The connection table can be dragged with the left mouse button, and right-clicking can copy cell content.
2. Right-clicking on a node / node group card will perform a speedtest for the node / node group.
3. The proxy group sorting is based on the node order in the GLOBAL group, which follows the configuration file order. If you need custom ordering, you can specify the order by overriding the GLOBAL group.
4. The dashboard supports PWA (Progressive Web App), which can provide a native app-like experience on mobile devices through "Add to Home Screen".
5. The dashboard's upgrade button and auto-upgrade functionality require proper configuration of the core's UI download path ([mihomo](https://wiki.metacubex.one/config/general/#_9)), otherwise clicking update may result in updating to the core's default panel.

## 提示

1. 连接表格可被鼠标左键拖动，右键可复制单元格内容。
2. 右键点击节点/节点组卡片可对节点/节点组进行测速。
3. 面板的节点组排序是根据GLOBAL组中的节点顺序排序的，即按配置文件的顺序，如果你需要自定义顺序，可通过覆盖GLOBAL组指定顺序
4. 面板支持PWA（Progressive Web App），可以在移动设备上通过"添加到主屏幕"获得类原生app的体验
5. 面板的更新按钮和自动更新功能需要正确的配置核心的ui下载路径 ([mihomo](https://wiki.metacubex.one/config/general/#_9)), 否则可能会在点击更新后更新为核心默认面板

## URL params format

#### basic example

http://host:port/#/setup?hostname=ipordomain&port=9090&secret=123456

1. **`protocol`**
   - Determines the protocol, `http` or `https`.
   - Default: current page protocol
   - The legacy `http` / `https` flag params (e.g. `?http=1`) are still supported for backward compatibility, but `protocol` takes precedence when both are present.

2. **`hostname`**
   - The Clash API's IP or domain.

3. **`port`**
   - The Clash API port.

4. **`secondaryPath`**
   - Optional path appended to the base URL.
   - Default: An empty string.

5. **`secret`**
   - Password for authentication.

6. **`disableUpgradeCore`**
   - Set '1' to hide upgrade core button

7. **`disableTunMode`**
   - Set '1' to hide tun switch

#### Automatic backend connection

When no backends have been saved and `hostname` is not specified in the URL query, zashboard tries to connect to the Clash API at the page's origin (the same protocol, hostname, and port). This applies to pages served over HTTP or HTTPS. The `protocol` and `port` URL parameters do not change this address. URL parameters such as `secret`, `label`, `type`, `disableUpgradeCore`, and `disableTunMode` also apply to the detected backend.

For example, with this mihomo configuration on remote server `192.168.1.1`:

```yaml
external-ui: ui
external-ui-url: https://github.com/Zephyruso/zashboard/archive/refs/heads/gh-pages.zip
external-controller: 0.0.0.0:9090
secret: ''
```

Opening `http://192.168.1.1:9090/ui` automatically connects to `http://192.168.1.1:9090` and saves the backend if the API probe succeeds. If mihomo requires authentication, pass its secret using `http://192.168.1.1:9090/ui?secret=your-secret`.

`http://127.0.0.1:9090` with an empty secret is probed at the same time as a fallback, and the same-origin backend takes priority. If a candidate rejects the secret, the form keeps that address so you only need to enter the secret. If no candidate responds, the form shows `http://127.0.0.1:9090` for manual configuration. Editing or submitting the form during detection cancels automatic connection.

Saved backends and explicit URL backend parameters retain their existing behavior. Automatic same-origin detection does not override them.

### I code just for fun, not for money. If you really want to donate, please consider donating to [UNICEF](https://www.unicef.org/) to help hungry children.
