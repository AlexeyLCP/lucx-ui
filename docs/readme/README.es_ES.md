<!-- LUCX-HOOK: LucX-UI fork README — Streamlined ES README. Keep in sync with LICENSING.md and AGENTS.md. -->
# LucX-UI

> **Panel avanzado de Xray** — AmneziaWG (kernel + nativo, hasta 3.1), importación de AWG existente, sidecars de túnel y sidecar outbounds (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy), sitio de camuflaje Cover + Gateway, Scanner Guard, suscripciones Clash / Amnezia `vpn://` / Happ, RoscomVPN + Geo-Aggregator geo, Happ routing.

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
  <a href="README.zh_CN.md">中文</a> |
  <b>Español</b> |
  <a href="README.tr_TR.md">Türkçe</a>
</p>

> [!WARNING]
> **Solo para uso personal, no comercial, científico, de investigación y educativo.** El uso comercial — incluida la reventa de VPN o paneles de pago — requiere un permiso expreso por escrito según la licencia PolyForm Noncommercial 1.0.0.

---

## ⚡ Inicio Rápido

Instalación de un solo comando en **Linux (Ubuntu / Debian / CentOS / AlmaLinux / Arch y otros)**:

```bash
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

Si GitHub no está disponible, los mismos archivos se pueden tomar de Yandex (SourceCraft). No hacen falta tokens ni git: el panel, los archivos geo y los scripts bajan en un solo paquete:

```bash
mkdir -p /tmp/lucx-dist && curl -fsSL https://codeload.sourcecraft.tech/alexeylcp/lucx-ui/tarball/refs/heads/dist | tar -xz --strip-components=1 -C /tmp/lucx-dist && sudo bash /tmp/lucx-dist/install.sh --yandex
```

Luego `x-ui update` baja las actualizaciones de ahí mismo (la fuente queda anotada en `/etc/x-ui/install-source`).

<details>
<summary><b>🛠️ Opciones de instalación adicionales (Cloud-Init, Docker, PostgreSQL, Variables de entorno)</b></summary>

### Instalación automática (Cloud-Init)
```bash
XUI_NONINTERACTIVE=1 bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```
Las credenciales se guardan en `/etc/x-ui/install-result.env`.

### Docker
Las imágenes se compilan en cada tag de release (`ghcr.io/alexeylcp/lucx-ui`):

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

O `docker compose up -d` — la misma imagen; `docker compose build` la compila localmente.

Con PostgreSQL: descomente `XUI_DB_*` en `docker-compose.yml` y arranque:

```bash
docker compose --profile postgres up -d
```

### Variables de entorno principales (`/etc/default/x-ui`)
| Variable | Descripción | Predeterminado |
| --- | --- | --- |
| `XUI_DB_TYPE` | Motor de BD (`sqlite` o `postgres`) | `sqlite` |
| `XUI_DB_DSN` | DSN para PostgreSQL | — |
| `XUI_ENABLE_FAIL2BAN` | Activar Fail2ban para límite IP | `true` |
| `XUI_LOG_LEVEL` | Nivel de registro (`debug`, `info`, `notice`, `warning`, `error`) | `info` |

</details>

---

## 🛡️ ¿Por qué LucX-UI?

[3x-ui](https://github.com/MHSanaei/3x-ui) es un excelente panel multiprotocolo con un frontend moderno (React 19 + Ant Design 6). LucX-UI mantiene todo lo de 3x-ui y añade lo que a upstream le falta: **kernel AmneziaWG** (junto al `amneziawg` nativo de upstream), **importación de AWG existente**, **sidecars de túnel** (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy), **sitio de camuflaje Cover + Gateway** y **Scanner Guard**, **suscripciones ampliadas** (Clash Meta AWG, Amnezia `vpn://`, Happ) y **packs RoscomVPN / Geo-Aggregator geo + perfiles Happ** (el geodata browser ya está en upstream — [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165), v3.7.0):

<details>
<summary><b>Comparación con 3x-ui</b></summary>

| Característica | 3x-ui | LucX-UI |
|---|:---:|:---:|
| Inbound AmneziaWG (sidecar de kernel vía `awg-quick`) | ✗ | ✓ |
| Inbound AmneziaWG nativo (`amneziawg`, userspace) | ✓ | ✓ |
| Importación de AWG existente (awg-multi / toolza3 / Docker) | ✗ | ✓ |
| Kernel AWG sin módulo → amneziawg-go embebido | ✗ | ✓ |
| Velocidad en vivo de clientes e inbounds AWG en el panel | ✗ | ✓ |
| Ofuscación AWG CPS (TLS / DNS / SIP / QUIC + huellas de navegador) | ✗ | ✓ |
| AWG outbound — encadenamiento VPN a servidores AWG upstream (`awgo-N`) | ✗ | ✓ |
| AWG3 / HeaderProtectionKey | ✗ | ✓ |
| AWG 3.1 (`RandomTrailers` / `DisableCookies`, anti-DPI) | ✗ | ✓ |
| Presets de versión de configs de cliente (1.5 / 2 / 3 / 3.1) | ✗ | ✓ |
| Diagnóstico AWG desde el panel (routing / NAT / peers / handshakes) | ✗ | ✓ |
| AWG en Clash Meta + suscripción Amnezia `/awg/` (`.conf` / `vpn://`) | ✗ | ✓ |
| Sidecar de túnel NaiveProxy (Caddy + forward_proxy, supervisado) | ✗ | ✓ |
| Credenciales por cliente NaiveProxy + `naive+https://` en suscripciones | ✗ | ✓ |
| NaiveProxy → enrutamiento Xray (puente SOCKS loopback, opcional) | ✗ | ✓ |
| Sidecar de túnel olcRTC (WebRTC vía salas meet, supervisado) | ✗ | ✓ |
| Sidecar de túnel qWDTT (WireGuard sobre VK TURN, supervisado) | ✗ | ✓ |
| Sidecar de túnel CSQTT (TURN/RTP, supervisado; no es qWDTT) | ✗ | ✓ |
| Sidecar de túnel MRTT (TCP-over-WebRTC vía VK Teams/MAX, supervisado) | ✗ | ✓ |
| Sidecar de túnel MasterDNSVPN (túnel DNS vía dominio delegado) | ✗ | ✓ |
| Sidecar de túnel OpenFlux (l4-exit, URLs de operador Yandex / Mail.ru / Cups) | ✗ | ✓ |
| wgosocks — salida SOCKS5 sobre el motor wgobfs (`phobos://`, login/contraseña) | ✗ | ✓ |
| Ofuscación kernel-WireGuard (wgobfs: MEDIA / TLS / AUTO / NONE) | ✗ | ✓ |
| Sitio de camuflaje Cover (:80/:443, Behind cover, página de entrada) + Gateway SNI-mux | ✗ | ✓ |
| Scanner Guard — bloqueo de subredes de escáneres RKN (ipset / nftables, auto-refresco) | ✗ | ✓ |
| Sidecar de túnel AIVPN (VPN UDP anti-DPI, máscaras QUIC/STUN, claves `aivpn://`) | ✗ | ✓ |
| Sidecar de túnel mieru (`mita`, tráfico por cliente, supervisado) | ✗ | ✓ |
| Sidecar de túnel AnyTLS (anytls-go, proxy TLS) | ✗ | ✓ |
| Sidecar TrustTunnel (protocolo AdGuard VPN, similar a HTTPS, supervisado) | ✗ | ✓ |
| Sidecar outbounds (cliente Naive / mieru / TrustTunnel → SOCKS, routing y pools) | ✗ | ✓ |
| Geodata browser — selección de categorías geosite/geoip desde el panel | ✓ | ✓ |
| Pack RoscomVPN geo (`geoip/geosite_ROSCOM.dat`, listas RKN) | ✗ | ✓ |
| Pack Geo-Aggregator geo (`geoip/geosite_GA.dat`, agregado de blocklists RU) | ✗ | ✓ |
| Perfiles de enrutamiento Happ (deeplink RoscomVPN + custom) | ✗ | ✓ |
| Enlaces outbound de Smart Cluster (generador de configs outbound desde un inbound) | ✗ | ✓ |
| Frontend React 19 + AntD 6 + Vite 8 + Zod 4 | ✓ | ✓ (heredado) |
| Todos los protocolos Xray (VLESS / VMess / Trojan / Shadowsocks / ...) | ✓ | ✓ |
| Inbound proxy WEB de Telegram (`tproxy`, t.me/webproxy) | ✗ | ✓ |
| Sincronización upstream sin fricción (aislamiento LUCX-HOOK) | — | ✓ |

</details>

Un sidecar de kernel (como el `mtg` de MTProto en 3x-ui) significa que AWG corre como una interfaz de kernel real, no como un envoltorio userspace: Xray enruta el tráfico descifrado por su propio TUN inbound, así que sobre el tráfico AWG funcionan todas las capacidades de Xray — routing, sniffing, reglas de dominio. Si el módulo no se pudo compilar, el mismo inbound LucX `awg` se levanta sobre el amneziawg-go embebido. El protocolo nativo de upstream `amneziawg` sigue en el panel al lado.

---

## 🌟 Acerca de LucX-UI

**LucX-UI** es un fork avanzado de [3x-ui](https://github.com/MHSanaei/3x-ui) (actualmente sincronizado con upstream **v3.12.0**). A los protocolos Xray de stock se añaden: **AmneziaWG** en dos modos — sidecar de kernel `awg` (como MTProto/`mtg`) y el `amneziawg` nativo de upstream — hasta **AWG 3.1**; **importación** awg-multi / toolza3 / Docker / AmneziaVPN; **sidecars de túnel** supervisados por el panel (NaiveProxy, olcRTC, qWDTT, CSQTT, MRTT, mieru, TrustTunnel, AnyTLS, AIVPN, MasterDNSVPN, OpenFlux, wgobfs/wgosocks); **sitio de camuflaje Cover + Gateway SNI-mux** y **Scanner Guard**; **suscripciones ampliadas** (Clash Meta AWG, Amnezia `/awg/` + `vpn://`, Happ routing); **proxy WEB de Telegram** (`tproxy`) y **packs RoscomVPN / Geo-Aggregator geo** (el browser de categorías es compartido con upstream desde v3.7.0). La compatibilidad 100% con upstream la garantiza el aislamiento estricto de `LUCX-HOOK`.

<details>
<summary><b>🛡️ Características de AmneziaWG (AWG)</b></summary>

- **Inbounds y Outbounds AWG** — sidecar de kernel (`awg-quick`), modo cliente dial-out hacia servidores AWG upstream (`awgo-{id}`), reconcile automático cada 10 segundos y builder DKMS integrado del módulo de kernel.
- **Dos motores** — en el panel están disponibles tanto el modo kernel `AmneziaWG (kernel)` (`awg-quick`, si el módulo está instalado) como el `amneziawg` nativo de upstream. Sin módulo, el inbound LucX `awg` funciona vía amneziawg-go embebido (SOCKS hacia Xray); con módulo — por kernel, sin cambiar los ajustes.
- **Importar AWG existente** — en Inbounds aparece el banner de importación: awg-multi / toolza3 / Docker Amnezia / AmneziaVPN. Claves, IPs, puerto y ofuscación se copian tal cual; la iface de kernel se renombra in situ y el handshake no se cae.
- **Velocidad en vivo** — columnas de velocidad de clientes e inbounds AWG en las páginas Clients / Inbounds (las stats de Xray no ven AWG).
- **Ofuscación avanzada** — presets Lite / Standard / Pro / Premium / Minecraft (Jc/Jmin/Jmax/S1–S4/H1–H4; Premium añade además tamaños del handshake TLS 1.3 + HPK, y Minecraft tamaños RakNet + I1–I5 completos), mimetización de paquetes CPS (TLS, DNS, SIP, QUIC) y huellas TLS de navegadores (Chrome, Firefox, Safari).
- **AWG3 / HeaderProtectionKey** — protección de cabecera AmneziaWG 3 con claves de 32 bytes autogeneradas; la versión máxima del protocolo fijada en el servidor determina qué features se escriben en los configs de cliente.
- **AWG 3.1** — `RandomTrailers` (cola de paquete aleatoria, rompe la clasificación DPI por tamaños) y `DisableCookies`; el módulo de kernel y las utilidades se actualizan automáticamente a v3.1 junto con el panel.
- **Presets de versión de cliente** — generación de configs de cliente AWG 1.5 / 2 / 3 / 3.1 desde un solo inbound: elija el formato que entienda su app cliente.
- **Live Signature Capture** — los parámetros de ofuscación I1–I5 se recolectan de handshakes QUIC reales con los dominios front.
- **Enrutamiento y diagnóstico** — dos modos de enrutamiento (Kernel NAT y Route through Xray con policy routing y sniffing) más diagnóstico AWG de un clic desde el panel.

</details>

<details>
<summary><b>🚇 Sidecars de túnel (NaiveProxy, olcRTC, qWDTT, CSQTT, MRTT, mieru, TrustTunnel, AnyTLS, AIVPN, MasterDNSVPN, OpenFlux, wgobfs, Telegram WEB proxy)</b></summary>

- **NaiveProxy** — Caddy con el plugin `forward_proxy` (fork de [klzgrad](https://github.com/klzgrad/forwardproxy), padding HTTP/2 y HTTP/3) corre como sidecar bajo la supervisión del panel: el panel renderiza el Caddyfile, gestiona start/stop/restart con re-arranque automático ante caídas y una comprobación de salud de tres niveles (proceso → TCP → TLS).
- **Credenciales por cliente** — cada cliente habilitado del panel obtiene automáticamente su par `basic_auth` personal (derivado del secreto del panel, no se guarda en ningún lado); si deshabilita al cliente, las credenciales se revocan en el siguiente reconcile.
- **Suscripciones** — en la suscripción de cada cliente, junto a Xray/AWG, aparece su enlace personal `naive+https://` (estándar de NekoBox / husi / Exclave); en el panel hay código QR y generador de contraseñas fuertes.
- **UX del panel** — Auto TLS (Let's Encrypt) o su propio cert/key, modo raw Caddyfile con validación vía `caddy adapt`, previsualización del Caddyfile, logs del proceso, carga/descarga del binario.
- **Ruta a través de Xray (opcional)** — Caddy puede ir hacia los destinos por un puente loopback SOCKS oculto (`upstream socks5://127.0.0.1:…` en el forward_proxy nativo, sin parches del binario) con la etiqueta `lucx-tunnel-naive`: el tráfico NaiveProxy recibe el routing / sniffing / reglas de dominio completas de Xray (como MTProto). Por defecto el egress es directo.
- **olcRTC** — túnel TCP-over-WebRTC a través de una sala de videollamada legal ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — fork mantenido del [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc) archivado, Apache-2.0): Jitsi / Yandex Telemost / WB Stream. No se necesitan puertos públicos en el VPS — el binario entra a la sala como un participante silencioso más. El panel renderiza el YAML del servidor, vigila el proceso y entrega un URI `olcrtc://` copiable para los clientes [Ghostlane](https://github.com/ghostlane-project/ghostlane) / owenclave / olcbox.
- **qWDTT** — WireGuard por los relés TURN de VK Calls ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android), GPL-3.0 en el servidor). Requiere root (TUN + NAT). El panel vigila el proceso y entrega `qwdtt://` / `wdtt://` y una suscripción JSON para el cliente Android. El operador pasa los hashes de las llamadas VK vivos él mismo.
- **CSQTT** — túnel TURN/RTP ([amurcanov/csqtt](https://github.com/amurcanov/csqtt), PolyForm NC). Incompatible con qWDTT (no conviven en el mismo host). Una contraseña = un dispositivo. El enlace `csqtt://…` se cifra con AES-256-GCM desde el core 2.5.0 (la contraseña va dentro, nunca en texto plano). El panel web de CSQTT (miembros, estadísticas) se puede poner detrás del sitio: ruta, login y contraseña propios (`webUser` / `webPass` / `webPath`), con el puerto externo 46002 cerrado por firewall. Clientes: APK CSQTT de Android, [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) en iOS en modo CSQTT. La licencia comercial de LucX no cubre CSQTT.
- **mieru** — proxy resistente a la censura sobre un protocolo propio en lugar de TLS ([enfein/mieru](https://github.com/enfein/mieru) `mita`, GPL-3.0). Multicliente: cada cliente del panel tiene sus credenciales HMAC propias, contador de tráfico aparte y estado online, con enlace `mierus://`. Clientes: mieru CLI, mihomo, Clash Verge Rev, husi, Exclave.
- **TrustTunnel** — el protocolo de AdGuard VPN ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel), Apache-2.0): tráfico indistinguible del HTTPS habitual (HTTP/1.1 + HTTP/2 + QUIC). Usa el certificado ACME del panel (necesita un dominio con cert emitido) y entrega un deep-link `tt://?` para clientes Flutter / CLI.
- **Sidecar AnyTLS** — [anytls/anytls-go](https://github.com/anytls/anytls-go) `anytls-server` con el overlay de certificados de LucX: proxy TLS que trocea el handshake TLS externo para esconder el fingerprint TLS-in-TLS. Certificados: los ACME del panel (`webCertFile`/`webKeyFile`) o unos certFile/keyFile propios (sin cert, o si el SNI no está en el SAN, el inbound no se guarda). Una contraseña común por inbound; share `anytls://pass@host:port/?sni=…`. Clientes: sing-box, mihomo, Shadowrocket, Stash, Loon.
- **Proxy WEB de Telegram (`tproxy`)** — sidecar `tproxy-server` + MTProxy oficial + Caddy TLS reverse_proxy en `hostname:443`; al cliente se le entrega `t.me/webproxy`. Backend a elegir: el clásico `tproxy-server` + MTProxy o el nuevo **MTProto Zig** (relé HTTPS/WebSocket). La ruta «a través de Xray» sigue **aparcada** (MTProxy sale directo; ver lucx.211).
- **MRTT** — túnel TCP-over-WebRTC por los relés de llamadas de VK Teams / MAX ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT), GPL-3.0). Multicliente: cada cliente habilitado del panel recibe su propia contraseña derivada y su enlace `mrtt://`. Requiere root (TUN + firewall gestionado por el panel).
- **MasterDNSVPN** — túnel DNS ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)): el registro NS de un dominio delegado apunta a este host y las consultas DNS transportan el tráfico. El QR/suscripción entrega el TOML del cliente en base64 — descomprimir según las instrucciones del cliente MasterDnsVPN.
- **OpenFlux** — l4-exit ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux), GPL-3.0): un enlace = un cliente activo; un usuario nuevo = un inbound nuevo con su propio puerto y URL de operador. El modo directo usa el puerto del inbound; opcionalmente se pueden añadir URLs de operador Yandex / Mail.ru / Cups.
- **wgosocks (motor wgobfs)** — salida SOCKS5 sobre el motor del ofuscador ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`, GPL-3.0, fork de [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator)): las apps hablan SOCKS5 con un cliente-ofuscador local y el tráfico sale por este servidor. El cliente recibe un enlace `phobos://` con login/contraseña; enmascaramiento MEDIA (RTP) / TLS / AUTO / NONE (solo XOR). El mismo motor añade los presets de ofuscación al inbound kernel-WireGuard (`wgo`).
- **AIVPN** — VPN UDP anti-DPI ([infosave2007/aivpn](https://github.com/infosave2007/aivpn), MIT): los paquetes se enmascaran como STUN / QUIC v1 (HTTP/3 CONNECT-UDP) / medios ICE de Zoom, Telemost, llamadas de Telegram y WhatsApp; incluye ratchet PFS. Requiere root — TUN y NAT los monta el núcleo por sí mismo. El panel renderiza el `server.json`, vigila el proceso y reparte las claves `aivpn://` vía el API de management (las claves las acuña el núcleo, el panel no genera nada). Clientes: las apps oficiales de AIVPN (Android / Windows / iOS). Un inbound por host.
- **Sidecar outbounds** — modo cliente Naive / mieru / TrustTunnel: pegue el enlace share (`naive+https://` / `mierus://` / `tt://`) y el tag aparece en el routing y en los pools de balanceadores (como el outbound AWG). Al desactivarlo el tráfico va a blackhole, no a `direct` — no se escapa nada. Los binarios de cliente van en el tar.gz.

</details>

<details>
<summary><b>🛡️ Enmascaramiento y protección (Cover, Gateway, Scanner Guard)</b></summary>

- **Cover (sitio de camuflaje)** — sitio señuelo en :80/:443 bajo el certificado TLS del panel. NaiveProxy y el proxy WEB de Telegram se esconden «detrás del cover» (Behind cover); las rutas path apuntan a inbounds loopback de Xray (WS/HTTPUpgrade — HTTP/1.1, XHTTP/gRPC — HTTP/2); el modo «página de entrada» responde con un formulario con error a cualquier URL — no se puede entrar y el sitio parece vivo.
- **Gateway (SNI-mux)** — multiplexor SNI opcional en TCP 443 (nginx `ssl_preread`): varios servicios HTTPS en el mismo puerto sin conflicto de nombres. Se activa con un botón en la página Masking y no toca los inbounds existentes al instalar/actualizar.
- **Scanner Guard** — bloquea las conexiones entrantes desde subredes de escáneres conocidas del RKN/organismos estatales vía ipset + iptables o nftables nativo (una regla DROP por familia de direcciones). Las listas se refrescan automáticamente y los clientes del panel nunca se ven afectados; en el panel hay estado, contador de conexiones descartadas y re-aplicación automática de las reglas.

</details>

<details>
<summary><b>📦 Suscripciones, geodata y enrutamiento de clientes</b></summary>

- **Suscripción Amnezia** — el endpoint aparte `/awg/{subId}` entrega un `.conf` limpio de AmneziaWG (o `?format=vpn` → cuerpo `vpn://…`) para AmneziaVPN / Happ; los enlaces aparecen junto a Clash / JSON / base64 en el panel y en el bot de Telegram.
- **AWG en Clash Meta** — la suscripción entrega los peers AmneziaWG vía `amnezia-wg-option`, de modo que Clash Meta acepta AWG junto a VLESS/Trojan.
- **Geodata browser** — abra cualquier `geoip*.dat` / `geosite*.dat` directamente desde el UI de routing: búsqueda de categorías, multi-select hacia la regla (en upstream desde el [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165) / v3.7.0, autor [STRENCH0](https://github.com/STRENCH0)).
- **Pack RoscomVPN geo** — `geoip_ROSCOM.dat` / `geosite_ROSCOM.dat` frescos ([hydraponique/roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip), [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)): listas RKN (`category-geoblock-ru`, `category-ru`, ads, YouTube / Telegram / Steam, …). Actualización: panel Version → Geofiles o el menú `x-ui`.
- **Pack Geo-Aggregator geo** — `geoip_GA.dat` / `geosite_GA.dat` ([Ground-Zerro/Geo-Aggregator](https://github.com/Ground-Zerro/Geo-Aggregator)): agregado de blocklists RU, 19 categorías (incluye youtube/telegram/steam + `itDog-russia-inside`), índice de categorías en `db/catalog.json`. Nombres de archivo separados; los customs ajenos no se sobrescriben.
- **Perfiles Happ** — Settings → Happ: elegir la fuente de enrutamiento — deeplinks RoscomVPN integrados (Default / JsonSub / Whitelist) o texto libre propio (basado en [hydraponique/roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing)).

</details>

<details>
<summary><b>🚀 Características base de 3x-ui</b></summary>

- **Protocolos:** VLESS, VMess, Trojan, Shadowsocks, WireGuard, Hysteria2, TUIC, MTProto, HTTP, SOCKS, TUN.
- **Transportes y seguridad:** REALITY, TLS, XTLS, gRPC, WebSocket, XHTTP, Fallbacks.
- **Gestión:** cuotas de tráfico, límites IP (Fail2ban), estado online, suscripciones, bot de Telegram, API REST, Multi-node, SQLite / PostgreSQL.

</details>

<details>
<summary><b>📸 Capturas de pantalla</b></summary>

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

## 🔄 Migración desde 3x-ui y AWG existente

LucX-UI usa el mismo esquema de BD Xray-core / SQLite (o PostgreSQL) que 3x-ui; las tablas AWG se crean automáticamente en el primer arranque. Para instalar sobre un 3x-ui en marcha, primero haga una copia de seguridad de la base de datos y luego ejecute el comando de instalación estándar:

```bash
cp /etc/x-ui/x-ui.db /etc/x-ui/x-ui.db.bak
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

El instalador compila automáticamente el módulo de kernel AWG (`bin/install-awg-module.sh`, DKMS). Tras instalar, ejecute `x-ui` en la consola para ver la versión del módulo y añada inbounds AWG desde el panel.

**Tras la instalación:** las suscripciones (`/sub/`, `/json/`, `/clash/`, `/awg/`) escuchan en un **puerto aparte** (por defecto **2096**), no en el del panel — el reverse proxy debe proxyar también ese puerto. Los archivos geo custom guárdelos bajo un **nombre aparte** — los nombres de stock (`geoip.dat` / `geosite.dat` y `_IR` / `_RU` / `_ROSCOM`) se sobrescriben al actualizar un geofile.

<details>
<summary><b>Claves AWG en el panel</b></summary>

No hay una pantalla de «claves» aparte en el panel — la clave es un cliente del inbound AmneziaWG:

1. **Inbounds → Add inbound**, protocolo **AmneziaWG (kernel)** (o el `amneziawg` nativo).
2. **Clients → Add client**, vinculado a ese inbound.
3. QR / descargar `.conf` / suscripción `/awg/{subId}`.

Por defecto el inbound recibe una subred /24 — hasta ~253 clientes.

</details>

<details>
<summary><b>Desde un AWG existente en el host</b></summary>

Si en el servidor ya corre **awg-multi**, **toolza3** o **Docker Amnezia** — el panel **no toca** los `awg0`/`awg1` ajenos. En la página Inbounds aparece el banner **«Importar AWG existente»**: previsualizar peers → un inbound por interfaz. Claves / IPs / puerto / ofuscación se copian tal cual. La iface de kernel se renombra in situ (`awg{id}`), sin que el handshake se rompa. Userspace/Docker: detenga el gestor antiguo — los clientes se reconectan una sola vez.

Sin módulo de kernel, los inbounds LucX `awg` igual se levantan sobre el amneziawg-go embebido. El protocolo nativo de upstream `amneziawg` está disponible en el panel al lado.

</details>

---

## 🧿 Instalación en Keenetic (Entware)

El panel se puede instalar directamente en **Keenetic / Netcraze** con Entware — funcionan Xray, los sidecars de túnel, las suscripciones y AWG. El núcleo AWG **no se compila** (el firmware de Keenetic es cerrado, sin headers del kernel): los inbounds LucX `awg` se levantan sobre el amneziawg-go embebido. Los presets Phobos/wgobfs funcionan sobre el kernel-WireGuard de stock del firmware (KeeneticOS 4.1+), y `wgosocks` funciona incluso sin núcleo. Solo **modelos aarch64 / de 64 bits** (mips y armv7 no están soportados — las releases de LucX se compilan para amd64/arm64).

```bash
opkg update && opkg install curl bash
curl -O https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/bin/lucx-keenetic.sh
bash lucx-keenetic.sh install
```

El wrapper está adaptado del script [x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) (autor [tommilevs](https://gitlab.com/tommilevs), GPL-3.0) — gracias. Gestión: `/opt/bin/x-ui` (no el script de Linux del archivo). Detalles en el [manual](../../docs/content/docs/en/guide/install-keenetic.mdx). No ejecute `install-awg` en el router ni sustituya el wrapper por el `x-ui.sh` de upstream; actualice con `bash lucx-keenetic.sh update`.

---

## 📜 Licencia y condiciones

El proyecto se publica con **doble licencia** para el código propio, mientras que los binarios/datos de terceros se distribuyen bajo los términos de su upstream (matriz completa en [LICENSING.md](../LICENSING.md)):

<details>
<summary><b>Matriz de licencias</b></summary>

| Componente | Licencia |
|---|---|
| Código fuente del 3x-ui original | **GPL-3.0** |
| Componentes LucX-UI (`internal/awg/`, `internal/lucx/`, páginas LucX del frontend) | **PolyForm Noncommercial 1.0.0** |
| `bin/caddy-naive-*` (Caddy) | **Apache-2.0** |
| Plugin `forward_proxy` ([klzgrad](https://github.com/klzgrad/forwardproxy)) | **MIT** |
| NaiveProxy / `bin/naive-client-*` ([klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)) | **BSD-3-Clause** |
| `bin/olcrtc-*` ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — fork de openlibrecommunity) | **Apache-2.0** |
| `bin/qwdtt-*` ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)) | **GPL-3.0** |
| `bin/csqtt-*` ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)) | **PolyForm Noncommercial 1.0.0** (amurcanov; el permiso de LucX no lo cubre) |
| `bin/mrtt-*` ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)) | **GPL-3.0** |
| `bin/openflux-*` ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)) | **GPL-3.0** |
| `bin/masterdns-*` ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)) | Familia MIT (ver repositorio) |
| `bin/wgobfs-*` ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`) | **GPL-3.0** (binario externo) |
| `bin/nginx-*` (Gateway, `ssl_preread`) | **BSD-2-Clause** |
| `bin/mieru-*` (`mita`, [enfein/mieru](https://github.com/enfein/mieru)) | **GPL-3.0** |
| `bin/trusttunnel-*` ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)) | **Apache-2.0** |
| `bin/anytls-*` ([anytls/anytls-go](https://github.com/anytls/anytls-go)) | Sin licencia explícita en upstream (ver LICENSING.md) |
| `bin/aivpn-*` ([infosave2007/aivpn](https://github.com/infosave2007/aivpn)) | **MIT** |
| AmneziaWG kernel module & tools ([amnezia-vpn](https://github.com/amnezia-vpn)) | **GPL-2.0** (módulo; se instala en el host) |
| Geo `.dat` listos (Loyalsoldier / IR / RU / ROSCOM) | Términos de cada dataset (ver LICENSING.md) |

Los binarios de túnel son **procesos hijos** — el panel no los enlaza estáticamente. El GPL de qWDTT aplica a ese binario y a sus fuentes, no al código PolyForm de LucX. CSQTT es un PolyForm NC ajeno: redistribúyalo con su LICENSE; el permiso comercial de LucX no lo cubre.

</details>

---

## 🤝 Agradecimientos y fuentes

LucX-UI está construido sobre muchos proyectos open-source y el trabajo de mucha gente. Gracias a todos.

<details>
<summary><b>Probadores y colaboradores</b></summary>

- **VladufQa**, **Kirill Rudenko** ([PR #13](https://github.com/AlexeyLCP/lucx-ui/pull/13) — AWG `routeThroughXray`), **302ba (Alex)** ([PR #24](https://github.com/AlexeyLCP/lucx-ui/pull/24)), **Aleksandr SacredX**, **alireza0**, el equipo de **[3x-ui](https://github.com/MHSanaei/3x-ui)** ([MHSanaei](https://github.com/MHSanaei) y colaboradores).

</details>

<details>
<summary><b>Apoyo financiero</b> (Boosty, por niveles)</summary>

La misma lista se muestra en la página «Spónsores» del propio panel (`/panel/sponsors`).

- **Handshake**: **VladufQa**, **пётр смолин**
- **Pong**: **Сила Растений**, **Mr. Zaic**
- **Ping**: **Камслат Глорихо**, **Михаил Ляшенко**
- Suscriptores: **Игорь**, **Aleksandr S.**

</details>

<details>
<summary><b>PRs upstream que hemos porteado</b></summary>

- **[STRENCH0](https://github.com/STRENCH0)** — [MHSanaei/3x-ui#6165](https://github.com/MHSanaei/3x-ui/pull/6165) *feat(xray): browse geosite/geoip categories from routing rules* (geodata browser).

</details>

<details>
<summary><b>Proyectos e inspiración</b></summary>

| Proyecto | Qué usamos | Licencia |
|---|---|---|
| [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) | Panel base | GPL-3.0 |
| [amnezia-vpn](https://github.com/amnezia-vpn) — kernel module & tools | Protocolo AmneziaWG / AWG3 | GPL-2.0 (módulo) |
| [klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) | Protocolo / cliente de referencia de NaiveProxy | BSD-3-Clause |
| [klzgrad/forwardproxy](https://github.com/klzgrad/forwardproxy) + Caddy | Binario del sidecar NaiveProxy | MIT + Apache-2.0 |
| [ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) (fork de [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc)) | Núcleo de olcRTC | Apache-2.0 |
| [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) | Núcleo de ofuscación WireGuard (STUN/AUTO/NONE) | GPL-3.0 |
| [Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) — `src/phobos-obfuscator` | Motor wgobfs: presets de ofuscación del kernel-WireGuard (`wgo`) y wgosocks (mode=socks5, enmascaramiento MEDIA/TLS, socks5-users), formato `phobos://` | GPL-3.0 (núcleo), AGPL-3.0 (su panel — no se usa) |
| [ttrroyy/MRTT](https://github.com/ttrroyy/MRTT) | Servidor MRTT | GPL-3.0 |
| [p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux) | Servidor OpenFlux (l4-exit) | GPL-3.0 |
| [masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN) | Servidor MasterDNSVPN (túnel DNS) | MIT-family |
| [nginx](https://nginx.org/) | Gateway SNI-mux (`ssl_preread`) | BSD-2-Clause |
| [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android) | Servidor qWDTT | GPL-3.0 |
| [amurcanov/csqtt](https://github.com/amurcanov/csqtt) | Servidor CSQTT | PolyForm NC |
| [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) | Cliente iOS de CSQTT | GPL-3.0 |
| [enfein/mieru](https://github.com/enfein/mieru) | Servidor mieru `mita` | GPL-3.0 |
| [TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel) | Endpoint TrustTunnel | Apache-2.0 |
| [anytls/anytls-go](https://github.com/anytls/anytls-go) | Servidor AnyTLS | Sin licencia explícita |
| [elector1337/3x-ui-naive](https://github.com/elector1337/3x-ui-naive) | Referencia de integración Caddyfile | — |
| [Bebrik2283555/Ex3-ui](https://github.com/Bebrik2283555/Ex3-ui) | Concepto de sidecars de túnel en el panel (qWDTT / olcRTC) | — |
| [hydraponique/3x-ui](https://github.com/hydraponique/3x-ui), [roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip), [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite), [roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing) | Pack RoscomVPN geo + perfiles Happ | Upstream |
| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat), [chocolate4u/Iran-v2ray-rules](https://github.com/chocolate4u/Iran-v2ray-rules), [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | geoip/geosite listos | Upstream |
| [pumbaX/awg-multi-script](https://github.com/pumbaX/awg-multi-script), [hoaxisr/awg-manager](https://github.com/hoaxisr/awg-manager) | Inspiración en ops AWG | — |
| [own-open-source/x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) ([tommilevs](https://gitlab.com/tommilevs)) | Wrapper Entware — base de `bin/lucx-keenetic.sh` (Keenetic) | GPL-3.0 |
| [phenomenonRT](https://github.com/phenomenonRT), [generador phenomenonrt.github.io/generatorM](https://phenomenonrt.github.io/generatorM/) | Preset AWG para Minecraft Bedrock (RakNet): perfiles `minecraft` cps | — |
| [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client), [refraction-networking/utls](https://github.com/refraction-networking/utls) | Referencias de huellas TLS para CPS | — |

</details>

---

## ☕ Apoyar el proyecto

LucX-UI es gratuito para uso personal. **Si te gustó, pon una ⭐ al repositorio**: ayuda a otros a encontrar el proyecto y apoya el desarrollo. Las donaciones son opcionales, pero siempre se agradecen:

<details>
<summary><b>Donaciones</b></summary>

| Método | Detalles |
|---|---|
| ⭐ **GitHub Star** | [Star AlexeyLCP/lucx-ui](https://github.com/AlexeyLCP/lucx-ui) |
| 🟠 **Boosty** (suscripción) | [boosty.to/alexeylcp](https://boosty.to/alexeylcp) |
| 🟠 **Boosty** (puntual) | [boosty.to/alexeylcp/donate](https://boosty.to/alexeylcp/donate) |
| 🇷🇺 **YooMoney** (RUB, Rusia) | [yoomoney.ru/to/41001989176429](https://yoomoney.ru/to/41001989176429) |
| 💎 **USDT (TON)** | `UQC48dE4i35bjEU4jljx0h1CGeXMu77eKZwN5W4gbcibmqDs` |
| 💠 **USDT (ERC-20)** | `0xA49aBc042c5BB3d682788D3DEB2eAC833343a873` |

</details>

---

## 🛠️ Para desarrolladores

<details>
<summary><b>Arquitectura, compilación y sync con upstream (clic para expandir)</b></summary>

**Arquitectura y regla de aislamiento.** Todo el código LucX vive en paquetes aislados (`internal/awg/`, `internal/lucx/`); las modificaciones a archivos upstream de 3x-ui se hacen solo dentro de los marcadores `// LUCX-HOOK` / `// END LUCX-HOOK`, por lo que cada release de upstream se reduce a un porte casi trivial. Véase [AGENTS.md](../../AGENTS.md) — allí está el mapa completo de la arquitectura, las reglas del proyecto, los problemas conocidos y los patrones de depuración.

**Compilación desde fuentes** (requiere Go 1.27+, Node.js 24+, gcc con CGO para SQLite — solo compila de verdad en Linux; en Windows sin gcc cae el paquete CGO sqlite):

```bash
cd frontend && npm run build && cd ..
go build -o /tmp/x-ui .
# comprobación pre-push: bin/check-lucx.sh  (LUCX-HOOK + internal/awg|lucx)
```

**Procedimiento de sync con upstream** (base actual — upstream **v3.12.0**; mergear tags/main de upstream, no los viejos v3.5→v3.6):

```bash
git fetch origin --tags
git merge --no-commit --no-ff origin/main
# resolver conflictos bloque por bloque (ver regla 8 de AGENTS.md) — nunca entero --ours/--theirs
git grep -c "LUCX-HOOK"  # comparar el número de marcadores antes/después — así se ven los bloques perdidos
go build ./... && go vet ./... && go test ./internal/awg/... ./internal/lucx/...
```

</details>

<!-- END LUCX-HOOK -->
