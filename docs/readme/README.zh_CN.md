<!-- LUCX-HOOK: LucX-UI fork README — Streamlined ZH README. Keep in sync with LICENSING.md and AGENTS.md. -->
# LucX-UI

> **高级 Xray 控制面板** — AmneziaWG（内核 + 原生，至 3.1）、导入已有 AWG、隧道 Sidecar 与 Sidecar 出站（NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy）、伪装站点 Cover + Gateway、Scanner Guard、Clash / Amnezia `vpn://` / Happ 订阅、RoscomVPN + Geo-Aggregator geo、Happ 路由。

<p align="center">
  <a href="https://github.com/AlexeyLCP/lucx-ui/releases"><img src="https://img.shields.io/github/v/release/AlexeyLCP/lucx-ui" alt="Release"></a>
  <a href="https://github.com/AlexeyLCP/lucx-ui/actions"><img src="https://img.shields.io/github/actions/workflow/status/AlexeyLCP/lucx-ui/release.yml.svg" alt="Build"></a>
  <a href="https://github.com/AlexeyLCP/lucx-ui/releases/latest"><img src="https://img.shields.io/github/downloads/AlexeyLCP/lucx-ui/total.svg" alt="Downloads"></a>
  <a href="../LICENSING.md"><img src="https://img.shields.io/badge/license-GPL--3.0%20%2B%20PolyForm--NC-blue" alt="License"></a>
  <a href="https://yoomoney.ru/to/41001989176429"><img src="https://img.shields.io/badge/donate-☕-yellow" alt="Donate"></a>
  <a href="https://boosty.to/alexeylcp"><img src="https://img.shields.io/badge/boosty-subscribe-orange" alt="Boosty"></a>
</p>

<p align="center">
  <a href="README.en_US.md">English</a> |
  <a href="../../README.md">Русский</a> |
  <a href="README.fa_IR.md">فارسی</a> |
  <a href="README.ar_EG.md">العربية</a> |
  <b>中文</b> |
  <a href="README.es_ES.md">Español</a> |
  <a href="README.tr_TR.md">Türkçe</a>
</p>

> [!WARNING]
> **仅限个人、非商业、科学、研究和教育用途。** 商业使用 —— 包括转售 VPN 或付费面板 —— 需要根据 PolyForm Noncommercial 1.0.0 获得明确的书面许可。

---

## ⚡ 快速开始

在 **Linux (Ubuntu / Debian / CentOS / AlmaLinux / Arch 等)** 上的一键安装：

```bash
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

如果 GitHub 不可达 —— 同样的文件可以从 Yandex（SourceCraft）获取。无需 token 和 git：面板、geo 文件与脚本打成一个压缩包下载：

```bash
mkdir -p /tmp/lucx-dist && curl -fsSL https://codeload.sourcecraft.tech/alexeylcp/lucx-ui/tarball/refs/heads/dist | tar -xz --strip-components=1 -C /tmp/lucx-dist && sudo bash /tmp/lucx-dist/install.sh --yandex
```

之后 `x-ui update` 也从同一来源拉取更新（来源记录在 `/etc/x-ui/install-source`）。

<details>
<summary><b>🛠️ 更多安装方式（Cloud-Init、Docker、PostgreSQL、环境变量）</b></summary>

### 自动安装 (Cloud-Init)
```bash
XUI_NONINTERACTIVE=1 bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```
凭据保存在 `/etc/x-ui/install-result.env`。

### Docker
镜像随每个发布 tag 构建（`ghcr.io/alexeylcp/lucx-ui`）：

```bash
docker run -d \
  --name lucx-ui \
  --restart unless-stopped \
  --cap-add=NET_ADMIN \
  --cap-add=NET_RAW \
  -p 2053:2053 \
  -v $PWD/db/:/etc/x-ui/ \
  ghcr.io/alexeylcp/lucx-ui:latest
```

或 `docker compose up -d` —— 同一镜像；`docker compose build` 本地构建。

搭配 PostgreSQL：取消 `docker-compose.yml` 中 `XUI_DB_*` 的注释并启动：

```bash
docker compose --profile postgres up -d
```

### 核心环境变量 (`/etc/default/x-ui`)
| 变量 | 描述 | 默认值 |
| --- | --- | --- |
| `XUI_DB_TYPE` | 数据库后端 (`sqlite` 或 `postgres`) | `sqlite` |
| `XUI_DB_DSN` | PostgreSQL 连接串 | — |
| `XUI_ENABLE_FAIL2BAN` | 启用 Fail2ban 强制 IP 限制 | `true` |
| `XUI_LOG_LEVEL` | 日志级别 (`debug`, `info`, `notice`, `warning`, `error`) | `info` |

</details>

---

## 🛡️ 为什么选择 LucX-UI？

[3x-ui](https://github.com/MHSanaei/3x-ui) 是一款出色的多协议面板，前端现代化（React 19 + Ant Design 6）。LucX-UI 保留 3x-ui 的全部能力，并补充上游缺少的部分：**内核 AmneziaWG**（与上游原生 `amneziawg` 并存）、**导入已有 AWG**、**隧道 Sidecar**（NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy）、**伪装站点 Cover + Gateway** 与 **Scanner Guard**、**扩展订阅**（Clash Meta AWG、Amnezia `vpn://`、Happ）以及 **RoscomVPN / Geo-Aggregator geo 包 + Happ 配置**（geodata browser 已随 [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165) / v3.7.0 进入上游）：

<details>
<summary><b>与 3x-ui 对比</b></summary>

| 特性 | 3x-ui | LucX-UI |
|---|:---:|:---:|
| AmneziaWG 入站（通过 `awg-quick` 的内核 Sidecar） | ✗ | ✓ |
| 原生 AmneziaWG 入站（`amneziawg`，用户态） | ✓ | ✓ |
| 导入已有 AWG（awg-multi / toolza3 / Docker） | ✗ | ✓ |
| 无内核模块时 kernel AWG → 内置 amneziawg-go | ✗ | ✓ |
| 面板内 AWG 客户端/入站实时速率 | ✗ | ✓ |
| AWG CPS 混淆（TLS / DNS / SIP / QUIC + 浏览器指纹） | ✗ | ✓ |
| AWG outbound —— VPN 链式连接上游 AWG 服务器 (`awgo-N`) | ✗ | ✓ |
| AWG3 / HeaderProtectionKey | ✗ | ✓ |
| AWG 3.1（`RandomTrailers` / `DisableCookies`，抗 DPI） | ✗ | ✓ |
| 客户端配置版本预设 (1.5 / 2 / 3 / 3.1) | ✗ | ✓ |
| 面板内 AWG 诊断（路由 / NAT / peers / 握手） | ✗ | ✓ |
| AWG 接入 Clash Meta + Amnezia 订阅 `/awg/`（`.conf` / `vpn://`） | ✗ | ✓ |
| NaiveProxy 隧道 Sidecar（Caddy + forward_proxy，面板监管） | ✗ | ✓ |
| 每客户端 NaiveProxy 凭证 + 订阅中的 `naive+https://` | ✗ | ✓ |
| NaiveProxy → Xray 路由（SOCKS loopback 桥接，可选） | ✗ | ✓ |
| olcRTC 隧道 Sidecar（经会议房间的 WebRTC，面板监管） | ✗ | ✓ |
| qWDTT 隧道 Sidecar（经 VK TURN 的 WireGuard，面板监管） | ✗ | ✓ |
| CSQTT 隧道 Sidecar（TURN/RTP，面板监管；非 qWDTT） | ✗ | ✓ |
| MRTT 隧道 Sidecar（经 VK Teams/MAX 的 TCP-over-WebRTC，面板监管） | ✗ | ✓ |
| MasterDNSVPN 隧道 Sidecar（经委派域名的 DNS 隧道） | ✗ | ✓ |
| OpenFlux 隧道 Sidecar（l4-exit，Yandex / Mail.ru / Cups URL 通道） | ✗ | ✓ |
| wgosocks —— 基于 wgobfs 引擎的 SOCKS5 出口（`phobos://`，登录/密码） | ✗ | ✓ |
| 内核 WireGuard 混淆（wgobfs：MEDIA / TLS / AUTO / NONE） | ✗ | ✓ |
| 伪装站点 Cover（:80/:443、Behind cover、登录页）+ Gateway SNI 多路复用 | ✗ | ✓ |
| Scanner Guard —— 屏蔽 RKN 扫描器网段（ipset / nftables，自动更新） | ✗ | ✓ |
| AIVPN 隧道 Sidecar（抗 DPI UDP VPN，QUIC/STUN 伪装，`aivpn://` 密钥） | ✗ | ✓ |
| mieru 隧道 Sidecar（`mita`，每客户端流量，面板监管） | ✗ | ✓ |
| AnyTLS 隧道 Sidecar（anytls-go，TLS 代理） | ✗ | ✓ |
| TrustTunnel Sidecar（AdGuard VPN 协议，类 HTTPS，面板监管） | ✗ | ✓ |
| Sidecar 出站（Naive / mieru / TrustTunnel 客户端 → SOCKS，路由与负载均衡池） | ✗ | ✓ |
| Geodata browser —— 在面板中选择 geosite/geoip 分类 | ✓ | ✓ |
| RoscomVPN geo 包（`geoip/geosite_ROSCOM.dat`，RKN 名单） | ✗ | ✓ |
| Geo-Aggregator geo 包（`geoip/geosite_GA.dat`，RU 黑名单聚合） | ✗ | ✓ |
| Happ 路由配置（RoscomVPN deeplink + 自定义） | ✗ | ✓ |
| Smart Cluster outbound 链接（由入站生成 outbound 配置） | ✗ | ✓ |
| React 19 + AntD 6 + Vite 8 + Zod 4 前端 | ✓ | ✓（继承） |
| 所有 Xray 协议（VLESS / VMess / Trojan / Shadowsocks / ...） | ✓ | ✓ |
| Telegram WEB proxy 入站（`tproxy`，t.me/webproxy） | ✗ | ✓ |
| 无摩擦上游同步（LUCX-HOOK 隔离） | — | ✓ |

</details>

内核 Sidecar（就像 3x-ui 的 MTProto `mtg` 一样）意味着 AWG 作为真正的内核接口运行，而非用户态封装：Xray 通过自身的 TUN 入站路由解密后的流量，因此 AWG 流量享受 Xray 的全部能力 —— 路由、嗅探、域名规则。模块编译失败时，同一个 LucX 入站 `awg` 改由内置 amneziawg-go 承载。上游原生协议 `amneziawg` 仍在面板中并列可选。

---

## 🌟 关于 LucX-UI

**LucX-UI** 是 [3x-ui](https://github.com/MHSanaei/3x-ui) 的增强分叉（现已同步上游 **v3.12.0**）。在标准 Xray 协议之外提供：两种模式的 **AmneziaWG** —— 内核 sidecar `awg`（思路同 MTProto/`mtg`）与上游原生 `amneziawg` —— 直至 **AWG 3.1**；**导入** awg-multi / toolza3 / Docker / AmneziaVPN；面板监管的**隧道 Sidecar**（NaiveProxy、olcRTC、qWDTT、CSQTT、MRTT、mieru、TrustTunnel、AnyTLS、AIVPN、MasterDNSVPN、OpenFlux、wgobfs/wgosocks）；**伪装站点 Cover + Gateway SNI 多路复用**与 **Scanner Guard**；扩展**订阅**（Clash Meta AWG、Amnezia `/awg/` + `vpn://`、Happ 路由）；**Telegram WEB proxy**（`tproxy`）与 **RoscomVPN / Geo-Aggregator geo 包**（分类浏览器自 v3.7.0 起与上游共用）。严格的 `LUCX-HOOK` 隔离保证与上游 100% 兼容。

<details>
<summary><b>🛡️ AmneziaWG (AWG) 特性</b></summary>

- **AWG 入站与出站** —— 内核 Sidecar (`awg-quick`)、客户端模式连接上游 AWG 服务器 (`awgo-{id}`)、每 10 秒自动协调循环，以及内置的 DKMS 内核模块构建器。
- **双引擎** —— 面板同时提供内核模式 `AmneziaWG (内核)`（有模块时走 `awg-quick`）与上游原生 `amneziawg`。无模块时 LucX 入站 `awg` 走内置 amneziawg-go（SOCKS 进入 Xray）；有模块时走内核，设置无需更改。
- **导入已有 AWG** —— Inbounds 页面出现导入横幅：awg-multi / toolza3 / Docker Amnezia / AmneziaVPN。密钥、IP、端口与混淆原样迁移；内核接口就地改名，握手不断。
- **实时速率** —— Clients / Inbounds 页面的 AWG 客户端与入站速率列（Xray 统计看不到 AWG）。
- **高级混淆** —— 预设 Lite / Standard / Pro / Premium / Minecraft（Jc/Jmin/Jmax/S1–S4/H1–H4，Premium 另含 TLS 1.3 handshake 尺寸 + HPK，Minecraft 则是 RakNet 尺寸 + 完整 I1–I5）、CPS 数据包伪装（TLS、DNS、SIP、QUIC）与浏览器 TLS 指纹（Chrome、Firefox、Safari）。
- **AWG3 / HeaderProtectionKey** —— AmneziaWG 3 头部保护，自动生成 32 字节密钥；服务端设定的最高协议版本决定哪些特性写入客户端配置。
- **AWG 3.1** —— `RandomTrailers`（随机包尾，破坏基于包大小的 DPI 分类）与 `DisableCookies`；内核模块与工具随面板自动升级至 v3.1。
- **客户端版本预设** —— 从单个入站生成 AWG 1.5 / 2 / 3 / 3.1 客户端配置：选择您的客户端应用能识别的格式。
- **真实签名抓取 (Live Signature Capture)** —— 混淆参数 I1–I5 从 front 域名的真实 QUIC 握手中采集。
- **路由与诊断** —— 两种路由模式（Kernel NAT 与带策略路由及 sniffing 的 Route through Xray），外加面板内一键 AWG 诊断。

</details>

<details>
<summary><b>🚇 隧道 Sidecar（NaiveProxy、olcRTC、qWDTT、CSQTT、MRTT、mieru、TrustTunnel、AnyTLS、AIVPN、MasterDNSVPN、OpenFlux、wgobfs、Telegram WEB proxy）</b></summary>

- **NaiveProxy** —— 带 `forward_proxy` 插件的 Caddy（[klzgrad](https://github.com/klzgrad/forwardproxy) 分叉，HTTP/2 与 HTTP/3 padding）作为面板监管的 Sidecar 运行：面板自行渲染 Caddyfile，管理 start/stop/restart 并在崩溃时自动重启，还有三级健康探测（进程 → TCP → TLS）。
- **每客户端凭证** —— 每个已启用的面板客户端自动获得个人 `basic_auth` 凭据对（由面板密钥派生，不落库）；禁用客户端会在下一次 reconcile 时吊销。
- **订阅** —— 每个客户端的订阅在 Xray/AWG 旁边还携带其个人 `naive+https://` 链接（NekoBox / husi / Exclave 标准）；面板内另有二维码与强密码生成器。
- **面板 UX** —— Auto TLS（Let's Encrypt）或自有 cert/key、带 `caddy adapt` 校验的 raw-Caddyfile 模式、Caddyfile 预览、进程日志、二进制上传/下载。
- **经 Xray 路由（可选）** —— Caddy 可经隐藏 loopback SOCKS 桥接拨号到目的地（`upstream socks5://127.0.0.1:…`，原生 forward_proxy，无需给二进制打补丁），标签 `lucx-tunnel-naive`：NaiveProxy 流量获得完整的 Xray 路由 / 嗅探 / 域名规则（同 MTProto）。默认出口为直连。
- **olcRTC** —— 经合法视频会议房间的 TCP-over-WebRTC 隧道（[ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) —— 已归档 [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc) 的维护分支，Apache-2.0）：Jitsi / Yandex Telemost / WB Stream。VPS 无需开放公网端口 —— 二进制以普通静默参会者身份加入房间。面板渲染 server YAML、看护进程，并生成可复制的 `olcrtc://` URI，供 [Ghostlane](https://github.com/ghostlane-project/ghostlane) / owenclave / olcbox 客户端使用。
- **qWDTT** —— 经 VK Calls TURN 中继的 WireGuard（[SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)，GPL-3.0 server）。需要 root（TUN + NAT）。面板看护进程并生成 `qwdtt://` / `wdtt://` 与 Android 客户端的 JSON 订阅。活跃 VK call hash 由运营者自行提供。
- **CSQTT** —— TURN/RTP 隧道（[amurcanov/csqtt](https://github.com/amurcanov/csqtt)，PolyForm NC）。与 qWDTT 不兼容（不能同宿主机共存）。一个密码 = 一台设备。分享链接 `csqtt://…` 自 core 2.5.0 起用 AES-256-GCM 加密（密码内嵌其中，不明文传输）。CSQTT 网页面板（成员、统计）可移到站点之后：自定义路径、登录名与密码（`webUser` / `webPass` / `webPath`），外部端口 46002 由此由防火墙关闭。客户端：Android CSQTT APK、iOS [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios)（CSQTT 模式）。LucX 商业许可不覆盖 CSQTT。
- **mieru** —— 构建在自有协议（而非 TLS）之上、抗审查的代理（[enfein/mieru](https://github.com/enfein/mieru) `mita`，GPL-3.0）。多客户端：面板的每个客户端都有自己的 HMAC 凭证、独立的流量计数器与在线状态，分享链接 `mierus://`。客户端：mieru CLI、mihomo、Clash Verge Rev、husi、Exclave。
- **TrustTunnel** —— AdGuard VPN 协议（[TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)，Apache-2.0）：流量与普通 HTTPS 无异（HTTP/1.1 + HTTP/2 + QUIC）。使用面板的 ACME 证书（需要有已签发证书的域名），为 Flutter / CLI 客户端生成 `tt://?` deep-link。
- **AnyTLS Sidecar** —— [anytls/anytls-go](https://github.com/anytls/anytls-go) `anytls-server` 加 LucX 证书覆盖层：一种 TLS 代理，拆分外层 TLS 握手以隐藏 TLS-in-TLS 指纹。证书来自面板 ACME（`webCertFile`/`webKeyFile`）或自备 certFile/keyFile（无证书或 SNI 不在 SAN 中时，入站无法保存）。每个入站一个共享密码；分享 `anytls://pass@host:port/?sni=…`。客户端：sing-box、mihomo、Shadowrocket、Stash、Loon。
- **Telegram WEB proxy (`tproxy`)** —— Sidecar `tproxy-server` + 官方 MTProxy + Caddy TLS reverse_proxy，监听 `hostname:443`，客户端获得 `t.me/webproxy`。后端可选：经典 `tproxy-server` + MTProxy，或新的 **MTProto Zig**（HTTPS/WebSocket 中继）。「经 Xray 路由」目前仍**搁置**（MTProxy 直连出口；见 lucx.211）。
- **MRTT** —— 经 VK Teams / MAX 通话中继的 TCP-over-WebRTC 隧道（[ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)，GPL-3.0）。多客户端：每个已启用的面板客户端都有自己的派生密码和 `mrtt://` 链接。需要 root（TUN + 面板托管的防火墙）。
- **MasterDNSVPN** —— DNS 隧道（[masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)）：委派域名的 NS 记录指向本主机，DNS 查询承载流量。二维码/订阅返回客户端 TOML（base64）—— 按 MasterDnsVPN 客户端说明解包。
- **OpenFlux** —— l4-exit（[p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)，GPL-3.0）：一条链接对应一个活跃客户端；新用户 = 新建带独立端口和 URL 通道的入站。直连模式使用入站端口；还可额外添加 Yandex / Mail.ru / Cups URL 通道。
- **wgosocks（wgobfs 引擎）** —— 基于混淆器引擎的 SOCKS5 出口（[Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`，GPL-3.0，[ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) 的分支）：应用与本地混淆客户端走 SOCKS5 通信，流量从本服务器出口。客户端获得带登录/密码的 `phobos://` 链接；伪装支持 MEDIA (RTP) / TLS / AUTO / NONE（仅 XOR）。同一引擎还为内核 WireGuard 入站（`wgo`）添加混淆预设。
- **AIVPN** —— 抗 DPI 的 UDP VPN（[infosave2007/aivpn](https://github.com/infosave2007/aivpn)，MIT）：数据包伪装成 Zoom、Telemost、Telegram 通话、WhatsApp 的 STUN / QUIC v1（HTTP/3 CONNECT-UDP）/ ICE 媒体流；内置 PFS ratchet。需要 root —— TUN 与 NAT 由内核自行配置。面板渲染 `server.json`、看护进程，并通过 management API 分发 `aivpn://` 密钥（密钥由内核铸造，面板不生成任何内容）。客户端：AIVPN 官方应用（Android / Windows / iOS）。每主机一个入站。
- **Sidecar 出站** —— 客户端模式 Naive / mieru / TrustTunnel：粘贴分享链接（`naive+https://` / `mierus://` / `tt://`）—— 标签出现在路由规则与负载均衡池中（与 AWG 出站相同）。禁用时流量进入 blackhole 而非 `direct` —— 什么都不泄漏。客户端二进制随 tar.gz 提供。

</details>

<details>
<summary><b>🛡️ 伪装与防护（Cover、Gateway、Scanner Guard）</b></summary>

- **Cover（伪装站点）** —— 挂在面板 TLS 证书之下的 :80/:443 伪装网站。NaiveProxy 与 Telegram WEB proxy 藏在 Cover 之后（Behind cover）；path 路由指向 Xray 的 loopback 入站（WS/HTTPUpgrade —— HTTP/1.1，XHTTP/gRPC —— HTTP/2）；「登录页」模式对任意地址都返回一张报错的表单 —— 无法登录，但网站看起来正常运作。
- **Gateway（SNI 多路复用）** —— 可选的 TCP 443 SNI 多路复用器（nginx `ssl_preread`）：多个 HTTPS 服务共用一个端口且互不冲突。在 Masking 页面一键开启，安装/更新时不触碰现有入站。
- **Scanner Guard** —— 通过 ipset + iptables 或原生 nftables，屏蔽来自已知 RKN/政府扫描器网段的入站连接（每个地址族一条 DROP 规则）。名单自动更新，面板客户端不受影响；面板内提供状态、丢包计数器与规则自动重装。

</details>

<details>
<summary><b>📦 订阅、Geodata 与客户端路由</b></summary>

- **Amnezia 订阅** —— 独立端点 `/awg/{subId}` 返回纯 AmneziaWG `.conf`（或 `?format=vpn` → `vpn://…` 正文），供 AmneziaVPN / Happ 使用；链接在面板和 Telegram 机器人中与 Clash / JSON / base64 并列显示。
- **Clash Meta 中的 AWG** —— 订阅通过 `amnezia-wg-option` 输出 AmneziaWG peers，Clash Meta 因此可在 VLESS/Trojan 旁接收 AWG。
- **Geodata browser** —— 在路由 UI 中直接打开任意 `geoip*.dat` / `geosite*.dat`：搜索分类、多选加入规则（上游自 [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165) / v3.7.0 起，作者 [STRENCH0](https://github.com/STRENCH0)）。
- **RoscomVPN geo 包** —— 最新 `geoip_ROSCOM.dat` / `geosite_ROSCOM.dat`（[hydraponique/roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip)、[roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)）：RKN 名单（`category-geoblock-ru`、`category-ru`、ads、YouTube / Telegram / Steam 等）。更新入口：面板 Version → Geofiles 或 `x-ui` 菜单。
- **Geo-Aggregator geo 包** —— `geoip_GA.dat` / `geosite_GA.dat`（[Ground-Zerro/Geo-Aggregator](https://github.com/Ground-Zerro/Geo-Aggregator)）：RU 黑名单聚合，19 个分类（含 youtube/telegram/steam + `itDog-russia-inside`），分类索引在 `db/catalog.json`。独立文件名，不会覆盖他人的自定义文件。
- **Happ 配置** —— Settings → Happ：选择路由来源 —— 内置 RoscomVPN deeplink（Default / JsonSub / Whitelist）或自定义自由文本（基于 [hydraponique/roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing)）。

</details>

<details>
<summary><b>🚀 3x-ui 核心特性</b></summary>

- **协议支持：** VLESS, VMess, Trojan, Shadowsocks, WireGuard, Hysteria2, TUIC, MTProto, HTTP, SOCKS, TUN。
- **传输与安全：** REALITY, TLS, XTLS, gRPC, WebSocket, XHTTP, Fallbacks。
- **面板管理：** 流量配额、IP 限制 (Fail2ban)、在线状态、订阅、Telegram 机器人、REST API、多节点、SQLite / PostgreSQL。

</details>

<details>
<summary><b>📸 面板截图</b></summary>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../media/01-overview-dark.png">
  <img alt="Overview" src="../../media/01-overview-light.png">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="../../media/02-add-inbound-dark.png">
  <img alt="Inbounds" src="../../media/02-add-inbound-light.png">
</picture>

</details>

---

## 🔄 从 3x-ui 与已有 AWG 迁移

LucX-UI 与 3x-ui 共享相同的 Xray-core / SQLite（或 PostgreSQL）数据库架构，AWG 表在首次运行时自动创建。要在运行中的 3x-ui 上覆盖安装，请先备份数据库，再运行标准安装命令：

```bash
cp /etc/x-ui/x-ui.db /etc/x-ui/x-ui.db.bak
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

安装脚本会自动构建 AWG 内核模块 (`bin/install-awg-module.sh`, DKMS)。安装完成后，在控制台运行 `x-ui` 查看模块版本，然后从面板添加 AWG 入站。

**安装后：** 订阅端点（`/sub/`、`/json/`、`/clash/`、`/awg/`）监听**独立端口**（默认 **2096**），不是面板端口 —— 反向代理也必须转发该端口。自定义 geo 文件请放在**独立文件名**下 —— 预置名（`geoip.dat` / `geosite.dat` 以及 `_IR` / `_RU` / `_ROSCOM`）会在 geofile 更新时被覆盖。

<details>
<summary><b>面板中的 AWG 密钥</b></summary>

面板中没有单独的「密钥」页面 —— AmneziaWG 入站下的客户端即为密钥：

1. **Inbounds → Add inbound**，协议选择 **AmneziaWG (内核)**（或原生 `amneziawg`）。
2. **Clients → Add client**，绑定到该入站。
3. 二维码 / 下载 `.conf` / 订阅 `/awg/{subId}`。

默认入站获得 `/24` 子网 —— 最多约 253 个客户端。

</details>

<details>
<summary><b>从主机上已有的 AWG 迁移</b></summary>

若服务器上已在运行 **awg-multi**、**toolza3** 或 **Docker Amnezia**，面板**不会触碰**外来的 `awg0`/`awg1`。Inbounds 页面会出现 **「导入已有 AWG」** 横幅：预览对等端 → 每个接口一个入站。密钥 / IP / 端口 / 混淆原样复制。内核接口就地改名（`awg{id}`），握手不断。用户态/Docker：先停掉旧管理器 —— 客户端会重连一次。

没有内核模块时，LucX 入站 `awg` 仍会通过内置 amneziawg-go 启动。上游原生协议 `amneziawg` 在面板中并列可用。

</details>

---

## 🧿 Keenetic (Entware) 安装

面板可直接安装在带 Entware 的 **Keenetic / Netcraze** 上 —— Xray、隧道 Sidecar、订阅与 AWG 都能工作。但 AWG 内核**不会编译**（Keenetic 固件闭源，没有内核头文件）：LucX 入站 `awg` 走内置 amneziawg-go。Phobos/wgobfs 预设基于固件自带的内核 WireGuard 工作（KeeneticOS 4.1+），`wgosocks` 则完全无需内核。仅支持 **aarch64 / 64 位机型**（不支持 mips 和 armv7 —— LucX 发布版按 amd64/arm64 构建）。

```bash
opkg update && opkg install curl bash
curl -O https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/bin/lucx-keenetic.sh
bash lucx-keenetic.sh install
```

该封装改编自 [x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) 脚本（作者 [tommilevs](https://gitlab.com/tommilevs)，GPL-3.0）—— 感谢他。管理入口：`/opt/bin/x-ui`（不是压缩包里的 Linux 脚本）。详见[手册](../../docs/content/docs/en/guide/install-keenetic.mdx)。不要在路由器上运行 `install-awg`，也不要用上游 `x-ui.sh` 覆盖该封装；更新请通过 `bash lucx-keenetic.sh update`。

---

## 📜 许可证与条款

本项目自有代码采用**双重许可证**发布，第三方二进制/数据按其上游条款分发（完整矩阵见 [LICENSING.md](../LICENSING.md)）：

<details>
<summary><b>许可证矩阵</b></summary>

| 组件 | 许可证 |
|---|---|
| 原始 3x-ui 源代码 | **GPL-3.0** |
| LucX-UI 组件 (`internal/awg/`、`internal/lucx/`、LucX 前端页面) | **PolyForm Noncommercial 1.0.0** |
| `bin/caddy-naive-*`（Caddy） | **Apache-2.0** |
| `forward_proxy` 插件（[klzgrad](https://github.com/klzgrad/forwardproxy)） | **MIT** |
| NaiveProxy / `bin/naive-client-*`（[klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)） | **BSD-3-Clause** |
| `bin/olcrtc-*`（[ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) —— openlibrecommunity 的分支） | **Apache-2.0** |
| `bin/qwdtt-*`（[SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)） | **GPL-3.0** |
| `bin/csqtt-*` ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)) | **PolyForm Noncommercial 1.0.0**（amurcanov；LucX 授权不覆盖） |
| `bin/mrtt-*`（[ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)） | **GPL-3.0** |
| `bin/openflux-*`（[p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)） | **GPL-3.0** |
| `bin/masterdns-*`（[masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)） | MIT-family（见仓库） |
| `bin/wgobfs-*`（[Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`） | **GPL-3.0**（外部二进制） |
| `bin/nginx-*`（Gateway，`ssl_preread`） | **BSD-2-Clause** |
| `bin/mieru-*`（`mita`，[enfein/mieru](https://github.com/enfein/mieru)） | **GPL-3.0** |
| `bin/trusttunnel-*`（[TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)） | **Apache-2.0** |
| `bin/anytls-*`（[anytls/anytls-go](https://github.com/anytls/anytls-go)） | 上游无明确许可证（见 LICENSING.md） |
| `bin/aivpn-*`（[infosave2007/aivpn](https://github.com/infosave2007/aivpn)） | **MIT** |
| AmneziaWG 内核模块与工具（[amnezia-vpn](https://github.com/amnezia-vpn)） | **GPL-2.0**（模块；安装在主机） |
| 预置 geo `.dat`（Loyalsoldier / IR / RU / ROSCOM） | 各数据集自身条款（见 LICENSING.md） |

隧道二进制是**子进程** —— 面板不静态链接它们。qWDTT 的 GPL 适用于该二进制及其源码，不适用于 LucX 的 PolyForm 代码。CSQTT 是第三方的 PolyForm NC：再分发需附带其 LICENSE，LucX 商业授权不覆盖它。

</details>

---

## 🤝 致谢与来源

LucX-UI 建立在众多开源项目和许多人的劳动之上。感谢所有贡献者。

<details>
<summary><b>测试者与贡献者</b></summary>

- **VladufQa**, **Kirill Rudenko** ([PR #13](https://github.com/AlexeyLCP/lucx-ui/pull/13) —— AWG `routeThroughXray`)、**302ba (Alex)** ([PR #24](https://github.com/AlexeyLCP/lucx-ui/pull/24))、**Aleksandr SacredX**、**alireza0**、**[3x-ui](https://github.com/MHSanaei/3x-ui)** 团队（[MHSanaei](https://github.com/MHSanaei) 及贡献者）。

</details>

<details>
<summary><b>财务支持者</b>（Boosty，按等级）</summary>

同一列表也显示在面板的「赞助者」页面（`/panel/sponsors`）。

- **Handshake**: **VladufQa**, **пётр смолин**
- **Pong**: **Сила Растений**, **Mr. Zaic**
- **Ping**: **Камслат Глорихо**, **Михаил Ляшенко**
- 订阅用户: **Игорь**, **Aleksandr S.**

</details>

<details>
<summary><b>我们移植的上游 PR</b></summary>

- **[STRENCH0](https://github.com/STRENCH0)** —— [MHSanaei/3x-ui#6165](https://github.com/MHSanaei/3x-ui/pull/6165) *feat(xray): browse geosite/geoip categories from routing rules*（geodata browser）。

</details>

<details>
<summary><b>项目与灵感来源</b></summary>

| 项目 | 用途 | 许可证 |
|---|---|---|
| [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) | 基础面板 | GPL-3.0 |
| [amnezia-vpn](https://github.com/amnezia-vpn) —— 内核模块与工具 | AmneziaWG / AWG3 协议 | GPL-2.0（模块） |
| [klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) | NaiveProxy 协议 / 客户端参考 | BSD-3-Clause |
| [klzgrad/forwardproxy](https://github.com/klzgrad/forwardproxy) + Caddy | NaiveProxy Sidecar 二进制 | MIT + Apache-2.0 |
| [ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc)（[openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc) 的分支） | olcRTC 核心 | Apache-2.0 |
| [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) | WireGuard 混淆核心（STUN/AUTO/NONE） | GPL-3.0 |
| [Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) —— `src/phobos-obfuscator` | wgobfs 引擎：内核 WireGuard (`wgo`) 混淆预设与 wgosocks（mode=socks5、MEDIA/TLS 伪装、socks5-users），`phobos://` 格式 | GPL-3.0（核心），AGPL-3.0（其面板 —— 未使用） |
| [ttrroyy/MRTT](https://github.com/ttrroyy/MRTT) | MRTT 服务器 | GPL-3.0 |
| [p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux) | OpenFlux 服务器（l4-exit） | GPL-3.0 |
| [masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN) | MasterDNSVPN 服务器（DNS 隧道） | MIT-family |
| [nginx](https://nginx.org/) | Gateway SNI 多路复用（`ssl_preread`） | BSD-2-Clause |
| [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android) | qWDTT 服务器 | GPL-3.0 |
| [amurcanov/csqtt](https://github.com/amurcanov/csqtt) | CSQTT 服务器 | PolyForm NC |
| [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) | CSQTT iOS 客户端 | GPL-3.0 |
| [enfein/mieru](https://github.com/enfein/mieru) | mieru `mita` 服务器 | GPL-3.0 |
| [TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel) | TrustTunnel 端点 | Apache-2.0 |
| [anytls/anytls-go](https://github.com/anytls/anytls-go) | AnyTLS 服务器 | 无明确许可证 |
| [elector1337/3x-ui-naive](https://github.com/elector1337/3x-ui-naive) | Caddyfile 集成参考 | — |
| [Bebrik2283555/Ex3-ui](https://github.com/Bebrik2283555/Ex3-ui) | 面板内隧道 Sidecar 概念（qWDTT / olcRTC） | — |
| [hydraponique/3x-ui](https://github.com/hydraponique/3x-ui)、[roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip)、[roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)、[roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing) | RoscomVPN geo 包 + Happ 配置 | Upstream |
| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat)、[chocolate4u/Iran-v2ray-rules](https://github.com/chocolate4u/Iran-v2ray-rules)、[runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | 现成 geoip/geosite | Upstream |
| [pumbaX/awg-multi-script](https://github.com/pumbaX/awg-multi-script)、[hoaxisr/awg-manager](https://github.com/hoaxisr/awg-manager) | AWG 运维灵感 | — |
| [own-open-source/x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic)（[tommilevs](https://gitlab.com/tommilevs)） | Entware 封装 —— `bin/lucx-keenetic.sh`（Keenetic）的基础 | GPL-3.0 |
| [phenomenonRT](https://github.com/phenomenonRT)、[生成器 phenomenonrt.github.io/generatorM](https://phenomenonrt.github.io/generatorM/) | Minecraft Bedrock (RakNet) 的 AWG 预设：`minecraft` cps 配置 | — |
| [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client)、[refraction-networking/utls](https://github.com/refraction-networking/utls) | CPS 的 TLS 指纹参考 | — |

</details>

---

## ☕ 支持本项目

LucX-UI 个人使用完全免费。**喜欢就给仓库点 ⭐**：帮助更多人发现本项目，也支持开发。捐赠非必需，但总是令人愉快：

<details>
<summary><b>捐赠</b></summary>

| 方式 | 详情 |
|---|---|
| ⭐ **GitHub Star** | [Star AlexeyLCP/lucx-ui](https://github.com/AlexeyLCP/lucx-ui) |
| 🟠 **Boosty**（订阅） | [boosty.to/alexeylcp](https://boosty.to/alexeylcp) |
| 🟠 **Boosty**（单次） | [boosty.to/alexeylcp/donate](https://boosty.to/alexeylcp/donate) |
| 🇷🇺 **YooMoney**（卢布，俄罗斯） | [yoomoney.ru/to/41001989176429](https://yoomoney.ru/to/41001989176429) |
| 💎 **USDT (TON)** | `UQC48dE4i35bjEU4jljx0h1CGeXMu77eKZwN5W4gbcibmqDs` |
| 💠 **USDT (ERC-20)** | `0xA49aBc042c5BB3d682788D3DEB2eAC833343a873` |

</details>

---

## 🛠️ 开发者指南

<details>
<summary><b>架构、构建与上游同步（点击展开）</b></summary>

**架构与隔离规则。** 所有 LucX 代码都位于隔离的包中（`internal/awg/`、`internal/lucx/`）；对上游 3x-ui 文件的修改仅放在 `// LUCX-HOOK` / `// END LUCX-HOOK` 标记之间，因此每次上游发布都近乎平凡的移植。请参阅 [AGENTS.md](../../AGENTS.md) —— 完整的架构地图、项目规则、已知问题与调试模板都在那里。

**源码构建**（需 Go 1.27+、Node.js 24+、带 CGO 的 gcc 用于 SQLite —— 仅 Linux 可完整构建；Windows 无 gcc 时 CGO sqlite 包会编译失败）：

```bash
cd frontend && npm run build && cd ..
go build -o /tmp/x-ui .
# 推送前检查：bin/check-lucx.sh  (LUCX-HOOK + internal/awg|lucx)
```

**上游同步流程**（当前基线 —— 上游 **v3.12.0**；合并上游 tags/main，不要用旧的 v3.5→v3.6）：

```bash
git fetch origin --tags
git merge --no-commit --no-ff origin/main
# 逐块解决冲突（见 AGENTS.md 规则 8）—— 切勿整体 --ours/--theirs
git grep -c "LUCX-HOOK"  # 对比前后标记数量 —— 这样能看出丢失的块
go build ./... && go vet ./... && go test ./internal/awg/... ./internal/lucx/...
```

</details>

<!-- END LUCX-HOOK -->
