<!-- LUCX-HOOK: LucX-UI fork README — Streamlined TR README. Keep in sync with LICENSING.md and AGENTS.md. -->
# LucX-UI

> **Gelişmiş Xray paneli** — AmneziaWG (çekirdek + yerel, 3.1'e kadar), mevcut AWG içe aktarma, tünel sidecar'ları ve sidecar outbound'lar (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy), maskeleme sitesi Cover + Gateway, Scanner Guard, Clash / Amnezia `vpn://` / Happ abonelikleri, RoscomVPN + Geo-Aggregator geo, Happ yönlendirme.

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
  <a href="README.es_ES.md">Español</a> |
  <b>Türkçe</b>
</p>

> [!WARNING]
> **Yalnızca kişisel, ticari olmayan, bilimsel, araştırma ve eğitim amaçlı kullanım içindir.** Ticari kullanım — VPN satışı veya ücretli paneller dahil — PolyForm Noncommercial 1.0.0 kapsamında açık yazılı izin gerektirir.

---

## ⚡ Hızlı Başlangıç

**Linux (Ubuntu / Debian / CentOS / AlmaLinux / Arch vb.)** üzerinde tek satırla kurulum:

```bash
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

GitHub erişilemezse aynı dosyalar Yandex (SourceCraft) üzerinden alınabilir. Token veya git gerekmez: panel, geo dosyaları ve betikler tek arşivle indirilir:

```bash
mkdir -p /tmp/lucx-dist && curl -fsSL https://codeload.sourcecraft.tech/alexeylcp/lucx-ui/tarball/refs/heads/dist | tar -xz --strip-components=1 -C /tmp/lucx-dist && sudo bash /tmp/lucx-dist/install.sh --yandex
```

Sonraki `x-ui update` güncellemeleri yine aynı kaynaktan çeker (kaynak `/etc/x-ui/install-source` dosyasına yazılır).

<details>
<summary><b>🛠️ Ek kurulum seçenekleri (Cloud-Init, Docker, PostgreSQL, Ortam Değişkenleri)</b></summary>

### Otomatik Kurulum (Cloud-Init)
```bash
XUI_NONINTERACTIVE=1 bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```
Giriş bilgileri `/etc/x-ui/install-result.env` dosyasına kaydedilir.

### Docker
İmajlar her sürüm etiketinde derlenir (`ghcr.io/alexeylcp/lucx-ui`):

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

Ya da `docker compose up -d` — imaj aynı; `docker compose build` ile yerelde derlenir.

PostgreSQL ile: `docker-compose.yml` içindeki `XUI_DB_*` satırlarının başındaki yorumu kaldırın ve çalıştırın:

```bash
docker compose --profile postgres up -d
```

### Önemli Ortam Değişkenleri (`/etc/default/x-ui`)
| Değişken | Açıklama | Varsayılan |
| --- | --- | --- |
| `XUI_DB_TYPE` | Veritabanı motoru (`sqlite` veya `postgres`) | `sqlite` |
| `XUI_DB_DSN` | PostgreSQL DSN | — |
| `XUI_ENABLE_FAIL2BAN` | Fail2ban IP kısıtlamasını etkinleştir | `true` |
| `XUI_LOG_LEVEL` | Log seviyesi (`debug`, `info`, `notice`, `warning`, `error`) | `info` |

</details>

---

## 🛡️ Neden LucX-UI?

[3x-ui](https://github.com/MHSanaei/3x-ui), modern React 19 + Ant Design 6 ön yüzüne sahip mükemmel bir çoklu protokol panelidir. LucX-UI, 3x-ui'nin sunduğu her şeyi korur ve upstream'de eksik olanları ekler: **çekirdek AmneziaWG** (upstream'in yerel `amneziawg`'siyle yan yana), **mevcut AWG içe aktarma**, **tünel sidecar'ları** (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy), **maskeleme sitesi Cover + Gateway** ve **Scanner Guard**, **gelişmiş abonelikler** (Clash Meta AWG, Amnezia `vpn://`, Happ) ve **RoscomVPN / Geo-Aggregator geo paketleri + Happ profilleri** (geodata browser zaten upstream'de mevcut — [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165), v3.7.0):

<details>
<summary><b>3x-ui ile karşılaştırma</b></summary>

| Özellik | 3x-ui | LucX-UI |
|---|:---:|:---:|
| AmneziaWG inbound (çekirdek sidecar'ı `awg-quick` ile) | ✗ | ✓ |
| Yerel AmneziaWG inbound (`amneziawg`, kullanıcı alanı) | ✓ | ✓ |
| Mevcut AWG içe aktarma (awg-multi / toolza3 / Docker) | ✗ | ✓ |
| Modülsüz kernel AWG → gömülü amneziawg-go | ✗ | ✓ |
| Panelde canlı AWG istemci/inbound hızı | ✗ | ✓ |
| AWG CPS gizleme (TLS / DNS / SIP / QUIC + tarayıcı parmak izleri) | ✗ | ✓ |
| AWG outbound — upstream AWG sunucularına VPN zincirleme (`awgo-N`) | ✗ | ✓ |
| AWG3 / HeaderProtectionKey | ✗ | ✓ |
| AWG 3.1 (`RandomTrailers` / `DisableCookies`, anti-DPI) | ✗ | ✓ |
| İstemci yapılandırma sürüm ön ayarları (1.5 / 2 / 3 / 3.1) | ✗ | ✓ |
| Panel içi AWG teşhisi (routing / NAT / eşler / el sıkışmalar) | ✗ | ✓ |
| Clash Meta'da AWG + Amnezia aboneliği `/awg/` (`.conf` / `vpn://`) | ✗ | ✓ |
| NaiveProxy tünel sidecar'ı (Caddy + forward_proxy, panel denetimli) | ✗ | ✓ |
| İstemci başına NaiveProxy kimlik bilgileri + aboneliklerde `naive+https://` | ✗ | ✓ |
| NaiveProxy → Xray yönlendirme (SOCKS loopback köprüsü, isteğe bağlı) | ✗ | ✓ |
| olcRTC tünel sidecar'ı (meet odaları üzerinden WebRTC, denetimli) | ✗ | ✓ |
| qWDTT tünel sidecar'ı (VK TURN üzerinden WireGuard, denetimli) | ✗ | ✓ |
| CSQTT tünel sidecar'ı (TURN/RTP, denetimli; qWDTT değildir) | ✗ | ✓ |
| MRTT tünel sidecar'ı (VK Teams/MAX üzerinden TCP-over-WebRTC, denetimli) | ✗ | ✓ |
| MasterDNSVPN tünel sidecar'ı (delege edilmiş alan adı üzerinden DNS tüneli) | ✗ | ✓ |
| OpenFlux tünel sidecar'ı (l4-exit, Yandex / Mail.ru / Cups URL kanalları) | ✗ | ✓ |
| wgosocks — wgobfs motoruyla SOCKS5 çıkışı (`phobos://`, kullanıcı adı/parola) | ✗ | ✓ |
| Kernel-WireGuard gizleme (wgobfs: MEDIA / TLS / AUTO / NONE) | ✗ | ✓ |
| Maskeleme sitesi Cover (:80/:443, Behind cover, giriş sayfası) + Gateway SNI-mux | ✗ | ✓ |
| Scanner Guard — RKN tarayıcı alt ağlarını engelleme (ipset / nftables, otomatik güncelleme) | ✗ | ✓ |
| AIVPN tünel sidecar'ı (anti-DPI UDP VPN, QUIC/STUN maskeleri, `aivpn://` anahtarları) | ✗ | ✓ |
| mieru tünel sidecar'ı (`mita`, istemci başına trafik, denetimli) | ✗ | ✓ |
| AnyTLS tünel sidecar'ı (anytls-go, TLS proxy) | ✗ | ✓ |
| TrustTunnel sidecar'ı (AdGuard VPN protokolü, HTTPS benzeri, denetimli) | ✗ | ✓ |
| Sidecar outbound'lar (Naive / mieru / TrustTunnel istemcisi → SOCKS, routing ve havuzlar) | ✗ | ✓ |
| Geodata browser — panelden geosite/geoip kategori seçimi | ✓ | ✓ |
| RoscomVPN geo paketi (`geoip/geosite_ROSCOM.dat`, RKN listeleri) | ✗ | ✓ |
| Geo-Aggregator geo paketi (`geoip/geosite_GA.dat`, RU engel listelerinin bileşimi) | ✗ | ✓ |
| Happ yönlendirme profilleri (RoscomVPN deeplink + özel) | ✗ | ✓ |
| Smart Cluster outbound bağlantıları (inbound'dan outbound yapılandırması üreteci) | ✗ | ✓ |
| React 19 + AntD 6 + Vite 8 + Zod 4 ön yüz | ✓ | ✓ (devralınan) |
| Tüm Xray protokolleri (VLESS / VMess / Trojan / Shadowsocks / ...) | ✓ | ✓ |
| Telegram WEB proxy inbound (`tproxy`, t.me/webproxy) | ✗ | ✓ |
| Sorunsuz upstream senkronizasyonu (LUCX-HOOK izolasyonu) | — | ✓ |

</details>

Çekirdek sidecar (3x-ui'deki MTProto `mtg` gibi), AWG'nin kullanıcı alanı sarmalayıcısı değil gerçek bir çekirdek arabirimi olarak çalıştığı anlamına gelir: Xray çözülmüş trafiği kendi TUN inbound'u üzerinden yönlendirir, böylece AWG trafiğinde Xray'ın tüm yetenekleri çalışır — routing, sniffing, alan adı kuralları. Modül derlenemezse aynı LucX inbound'u `awg` gömülü amneziawg-go üzerinde ayağa kalkar. Upstream'in yerel `amneziawg` protokolü panelde yanında durur.

---

## 🌟 LucX-UI Hakkında

**LucX-UI**, [3x-ui](https://github.com/MHSanaei/3x-ui)'nun geliştirilmiş bir fork'udur (şu an upstream **v3.12.0** ile senkron). Stok Xray protokollerine ek olarak: iki modda **AmneziaWG** — çekirdek sidecar `awg` (MTProto/`mtg` gibi) ve upstream'in yerel `amneziawg`'si — **AWG 3.1**'e kadar; **içe aktarma**: awg-multi / toolza3 / Docker / AmneziaVPN; panel denetimli **tünel sidecar'ları** (NaiveProxy, olcRTC, qWDTT, CSQTT, MRTT, mieru, TrustTunnel, AnyTLS, AIVPN, MasterDNSVPN, OpenFlux, wgobfs/wgosocks); **maskeleme sitesi Cover + Gateway SNI-mux** ve **Scanner Guard**; gelişmiş **abonelikler** (Clash Meta AWG, Amnezia `/awg/` + `vpn://`, Happ routing); **Telegram WEB proxy** (`tproxy`) ve **RoscomVPN / Geo-Aggregator geo paketleri** (kategori tarayıcısı v3.7.0'dan beri upstream ile ortak). %100 upstream uyumluluğunu katı `LUCX-HOOK` izolasyonu sağlar.

<details>
<summary><b>🛡️ AmneziaWG (AWG) Özellikleri</b></summary>

- **AWG Inbound & Outbound** — Çekirdek sidecar'ı (`awg-quick`), üst AWG sunucularına istemci modunda bağlanma (`awgo-{id}`), 10 saniyelik otomatik uzlaştırma döngüsü ve gömülü DKMS çekirdek modülü derleyicisi.
- **İki motor** — Panelde hem `AmneziaWG (çekirdek)` modu (`awg-quick`, modül kuruluysa) hem de upstream'in yerel `amneziawg`'si mevcuttur. Modül yoksa LucX `awg` inbound'u gömülü amneziawg-go üzerinden çalışır (Xray'de SOCKS); modül varsa çekirdek üzerinden, ayarlar değişmeden çalışır.
- **Mevcut AWG içe aktarma** — Inbounds'ta bir içe aktarma banner'ı görünür: awg-multi / toolza3 / Docker Amnezia / AmneziaVPN. Anahtarlar, IP'ler, port ve gizleme olduğu gibi taşınır; çekirdek arabirimi yerinde yeniden adlandırılır, el sıkışma kopmaz.
- **Canlı hız** — Clients / Inbounds sayfalarında AWG istemci ve inbound hız sütunları (Xray istatistiği AWG'yi görmez).
- **Gelişmiş gizleme** — Lite / Standard / Pro / Premium / Minecraft ön ayarları (Jc/Jmin/Jmax/S1–S4/H1–H4; Premium'da ayrıca TLS 1.3 handshake boyutları + HPK, Minecraft'ta RakNet boyutları + tam I1–I5), CPS paket taklidi (TLS, DNS, SIP, QUIC) ve tarayıcı TLS parmak izleri (Chrome, Firefox, Safari).
- **AWG3 / HeaderProtectionKey** — Otomatik üretilen 32 baytlık anahtarlarla AmneziaWG 3 başlık koruması; sunucuda tanımlanan maksimum protokol sürümü, istemci yapılandırmalarına hangi özelliklerin yazılacağını belirler.
- **AWG 3.1** — `RandomTrailers` (rastgele paket kuyruğu, boyut temelli DPI sınıflandırmasını kırar) ve `DisableCookies`; çekirdek modülü ve araçlar panel güncellemesiyle otomatik olarak v3.1'e yükselir.
- **İstemci Sürüm Ön Ayarları** — Tek bir inbound'dan AWG 1.5 / 2 / 3 / 3.1 istemci yapılandırmaları üretin: istemci uygulamanızın anladığı biçimi seçin.
- **Canlı İmza Yakalama** — I1–I5 gizleme parametreleri, ön alan adlarından gerçek QUIC el sıkışmalarından toplanır.
- **Yönlendirme & Teşhis** — İki yönlendirme modu (Kernel NAT ve policy routing + sniffing içeren Route through Xray) ve panelden tek tıkla AWG teşhisi.

</details>

<details>
<summary><b>🚇 Tünel Sidecar'ları (NaiveProxy, olcRTC, qWDTT, CSQTT, MRTT, mieru, TrustTunnel, AnyTLS, AIVPN, MasterDNSVPN, OpenFlux, wgobfs, Telegram WEB proxy)</b></summary>

- **NaiveProxy** — `forward_proxy` eklentili Caddy ([klzgrad](https://github.com/klzgrad/forwardproxy) fork'u, HTTP/2 ve HTTP/3 padding), panelin gözetimi altında bir sidecar olarak çalışır: panel Caddyfile'ı kendisi üretir, otomatik yeniden başlatmalı start/stop/restart yönetimi ve üç seviyeli sağlık denetimi (süreç → TCP → TLS) yapar.
- **İstemci başına kimlik bilgileri** — paneldeki her etkin istemci otomatik olarak kişisel bir `basic_auth` çifti alır (panel sırrından türetilir, hiçbir yerde saklanmaz); istemci devre dışı bırakılırsa kimlik bilgileri bir sonraki uzlaştırmada iptal edilir.
- **Abonelikler** — her istemcinin aboneliğinde Xray/AWG'nin yanında kişisel `naive+https://` bağlantısı görünür (NekoBox / husi / Exclave standardı); panelde QR kod ve güçlü parola üreteci vardır.
- **Panel UX** — Auto TLS (Let's Encrypt) veya kendi cert/key'iniz, `caddy adapt` ile doğrulanan raw-Caddyfile modu, Caddyfile önizlemesi, süreç logları, ikili dosya yükleme/indirme.
- **Xray üzerinden rota (isteğe bağlı)** — Caddy, gizli bir loopback SOCKS köprüsü üzerinden hedeflere bağlanabilir (yerleşik `forward_proxy` içinde `upstream socks5://127.0.0.1:…`, ikili dosyaya yama yok), etiket `lucx-tunnel-naive`: NaiveProxy trafiği tam Xray routing / sniffing / alan adı kurallarını alır (MTProto gibi). Varsayılan çıkış doğrudandır.
- **olcRTC** — yasal görüntülü arama odası üzerinden TCP-over-WebRTC tüneli ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — arşivlenmiş [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc)'nin desteklenen fork'u, Apache-2.0): Jitsi / Yandex Telemost / WB Stream. VPS'te herkese açık porta gerek yoktur — ikili dosya odaya sıradan sessiz bir katılımcı gibi girer. Panel sunucu YAML'ını üretir, süreci izler ve [Ghostlane](https://github.com/ghostlane-project/ghostlane) / owenclave / olcbox istemcileri için kopyalanabilir bir `olcrtc://` URI'si verir.
- **qWDTT** — VK Calls TURN aktarımları üzerinden WireGuard ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android), GPL-3.0 sunucu). Root gerekir (TUN + NAT). Panel süreci izler ve Android istemcisi için `qwdtt://` / `wdtt://` ve JSON aboneliği verir. Canlı VK call hash'lerini operatörün kendisi sağlar.
- **CSQTT** — TURN/RTP tüneli ([amurcanov/csqtt](https://github.com/amurcanov/csqtt), PolyForm NC). qWDTT ile uyumlu değildir (aynı hostta birlikte yaşayamazlar). Bir parola = bir cihaz. `csqtt://…` paylaşım bağlantısı, core 2.5.0'dan itibaren AES-256-GCM ile şifrelenir (parola içeridedir, düz metin olarak iletilmez). CSQTT web paneli (katılımcılar, istatistikler) sitenin arkasına taşınabilir: kendi yolu, kullanıcı adı ve parolası vardır (`webUser` / `webPass` / `webPath`); dış port 46002 bu sırada güvenlik duvarıyla kapatılır. İstemciler: Android CSQTT APK, CSQTT modundaki iOS [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios). LucX ticari lisansı CSQTT'yi kapsamaz.
- **mieru** — TLS yerine kendi protokolü üzerinden sansüre dayanıklı proxy ([enfein/mieru](https://github.com/enfein/mieru) `mita`, GPL-3.0). Çok istemcili: paneldeki her istemcinin kendi HMAC kimlik bilgileri, ayrı trafik sayacı ve çevrimiçi durumu, `mierus://` paylaşım bağlantısı vardır. İstemciler: mieru CLI, mihomo, Clash Verge Rev, husi, Exclave.
- **TrustTunnel** — AdGuard VPN protokolü ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel), Apache-2.0): trafik sıradan HTTPS'den ayırt edilemez (HTTP/1.1 + HTTP/2 + QUIC). Panelin ACME sertifikasını kullanır (sertifikası verilmiş bir alan adı gerekir), Flutter / CLI istemcileri için `tt://?` deep-link üretir.
- **AnyTLS sidecar'ı** — [anytls/anytls-go](https://github.com/anytls/anytls-go) `anytls-server` + LucX sertifika katmanı: dış TLS el sıkışmasını bölerek TLS-in-TLS parmak izini gizleyen TLS proxy. Sertifikalar: panelin ACME'si (`webCertFile`/`webKeyFile`) veya kendi certFile/keyFile'ınız (sertifika yoksa veya SNI SAN'da yoksa inbound kaydedilmez). Inbound başına tek ortak parola; paylaşım `anytls://pass@host:port/?sni=…`. İstemciler: sing-box, mihomo, Shadowrocket, Stash, Loon.
- **Telegram WEB proxy (`tproxy`)** — `tproxy-server` sidecar'ı + resmi MTProxy + `hostname:443` üzerinde Caddy TLS reverse_proxy; istemciye `t.me/webproxy` verilir. Arka uç seçimli: klasik `tproxy-server` + MTProxy ya da yeni **MTProto Zig** (HTTPS/WebSocket aktarıcısı). «Xray üzerinden» rotası şu an **park edilmiş** durumda (MTProxy doğrudan çıkar; bkz. lucx.211).
- **MRTT** — VK Teams / MAX çağrı aktarımları üzerinden TCP-over-WebRTC tüneli ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT), GPL-3.0). Çok istemcili: paneldeki her etkin istemci, kendi türetilmiş parolasını ve `mrtt://` bağlantısını alır. Root gerekir (TUN + panelin yönettiği güvenlik duvarı).
- **MasterDNSVPN** — DNS tüneli ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)): delege edilmiş alan adının NS kaydı bu host'u gösterir, DNS sorguları trafiği taşır. QR/abonelik, istemci TOML'unu (base64) verir — MasterDnsVPN istemci kılavuzuna göre açılır.
- **OpenFlux** — l4-exit ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux), GPL-3.0): bir bağlantı = tek etkin istemci; yeni kullanıcı = kendi portu ve URL kanalı olan yeni bir inbound. Doğrudan modda inbound portu kullanılır; istenirse ek Yandex / Mail.ru / Cups URL kanalları eklenebilir.
- **wgosocks (wgobfs motoru)** — gizleyici motoru üzerinde SOCKS5 çıkışı ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`, GPL-3.0, [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) fork'u): uygulamalar yerel gizleyici istemcisiyle SOCKS5 konuşur, trafik bu sunucudan çıkar. İstemci, kullanıcı adı/parola içeren bir `phobos://` bağlantısı alır; maskeleme MEDIA (RTP) / TLS / AUTO / NONE (yalnızca XOR). Aynı motor, kernel-WireGuard inbound'una (`wgo`) gizleme ön ayarları ekler.
- **AIVPN** — anti-DPI UDP VPN ([infosave2007/aivpn](https://github.com/infosave2007/aivpn), MIT): paketler STUN / QUIC v1 (HTTP/3 CONNECT-UDP) / Zoom, Telemost, Telegram çağrıları ve WhatsApp ICE medyası olarak maskelenir; içinde PFS ratchet'i bulunur. Root gerekir — TUN ve NAT'i çekirdek kendisi kurar. Panel `server.json` üretir, süreci izler ve `aivpn://` anahtarlarını management API üzerinden dağıtır (anahtarları çekirdek basar, panel hiçbir şey üretmez). İstemciler: resmi AIVPN uygulamaları (Android / Windows / iOS). Host başına tek inbound.
- **Sidecar outbound'lar** — Naive / mieru / TrustTunnel istemci modu: paylaşım bağlantısını yapıştırın (`naive+https://` / `mierus://` / `tt://`), etiket routing kurallarında ve dengeleyici havuzlarında görünür (AWG outbound gibi). Devre dışı bırakıldığında trafik `direct` yerine blackhole'a gider — hiçbir şey sızmaz. İstemci ikili dosyaları tar.gz içinde gelir.

</details>

<details>
<summary><b>🛡️ Maskeleme ve koruma (Cover, Gateway, Scanner Guard)</b></summary>

- **Cover (maskeleme sitesi)** — panelin TLS sertifikası altında :80/:443 üzerinde kamufle eden bir site. NaiveProxy ve Telegram WEB proxy «cover arkasına» (Behind cover) gizlenir; path rotaları loopback Xray inbound'larına yönlendirir (WS/HTTPUpgrade — HTTP/1.1, XHTTP/gRPC — HTTP/2); «giriş sayfası» modunda her adreste hatalı bir form döner — giriş yapılamaz, site canlı görünür.
- **Gateway (SNI-mux)** — TCP 443 üzerinde isteğe bağlı SNI çoğullayıcı (nginx `ssl_preread`): tek portta ad çatışması olmadan birden çok HTTPS servisi. Maskeleme sayfasındaki düğmeyle açılır; kurulum/güncelleme sırasında mevcut inbound'lara dokunmaz.
- **Scanner Guard** — RKN/devlet tarayıcılarının bilinen alt ağlarından gelen bağlantıları engeller: ipset + iptables veya yerleşik nftables ile (adres ailesi başına tek DROP kuralı). Listeler otomatik güncellenir, panel istemcileri asla etkilenmez; panelde durum, düşen bağlantı sayacı ve kuralların otomatik yeniden uygulanması vardır.

</details>

<details>
<summary><b>📦 Abonelikler, geodata ve istemci yönlendirme</b></summary>

- **Amnezia aboneliği** — ayrı bir `/awg/{subId}` uç noktası, AmneziaVPN / Happ için saf AmneziaWG `.conf` dosyasını (veya `?format=vpn` → `vpn://…` gövdesini) döndürür; bağlantılar panelde ve Telegram botunda Clash / JSON / base64'ün yanında görünür.
- **Clash Meta'da AWG** — abonelik, AmneziaWG peer'lerini `amnezia-wg-option` ile verir; böylece Clash Meta, AWG'yi VLESS/Trojan ile birlikte kabul eder.
- **Geodata browser** — routing arayüzünden herhangi bir `geoip*.dat` / `geosite*.dat` dosyasını açın: kategori arama, kurala çoklu seçim (upstream'de [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165) / v3.7.0'dan beri, yazar [STRENCH0](https://github.com/STRENCH0)).
- **RoscomVPN geo paketi** — güncel `geoip_ROSCOM.dat` / `geosite_ROSCOM.dat` ([hydraponique/roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip), [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)): RKN listeleri (`category-geoblock-ru`, `category-ru`, ads, YouTube / Telegram / Steam, …). Güncelleme: panelde Version → Geofiles veya `x-ui` menüsü.
- **Geo-Aggregator geo paketi** — `geoip_GA.dat` / `geosite_GA.dat` ([Ground-Zerro/Geo-Aggregator](https://github.com/Ground-Zerro/Geo-Aggregator)): RU engel listelerinin bileşimi, 19 kategori (youtube/telegram/steam dahil + `itDog-russia-inside`), kategori dizini `db/catalog.json`. Ayrı dosya adları; başkalarına ait özel dosyaların üzerine yazılmaz.
- **Happ profilleri** — Settings → Happ: yönlendirme kaynağı seçimi — gömülü RoscomVPN deeplink'leri (Default / JsonSub / Whitelist) veya kendi serbest metniniz ([hydraponique/roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing) temelinde).

</details>

<details>
<summary><b>🚀 Temel 3x-ui Özellikleri</b></summary>

- **Protokoller:** VLESS, VMess, Trojan, Shadowsocks, WireGuard, Hysteria2, TUIC, MTProto, HTTP, SOCKS, TUN.
- **Taşımalar & Güvenlik:** REALITY, TLS, XTLS, gRPC, WebSocket, XHTTP, Fallbacks.
- **Yönetim:** Trafik kotaları, IP limitleri (Fail2ban), canlı çevrimiçi durum, abonelikler, Telegram botu, REST API, Çoklu Düğüm, SQLite / PostgreSQL.

</details>

<details>
<summary><b>📸 Ekran Görüntüleri</b></summary>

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

## 🔄 3x-ui ve mevcut AWG'den geçiş

LucX-UI, 3x-ui ile aynı Xray-core / SQLite (veya PostgreSQL) veritabanı şemasını paylaşır; AWG tabloları ilk çalıştırmada otomatik olarak oluşturulur. Çalışan bir 3x-ui kurulumunun üzerine kurmak için önce veritabanını yedekleyin, sonra standart kurulum komutunu çalıştırın:

```bash
cp /etc/x-ui/x-ui.db /etc/x-ui/x-ui.db.bak
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

Yükleyici, AWG çekirdek modülünü otomatik olarak derler (`bin/install-awg-module.sh`, DKMS). Kurulumdan sonra modül sürümünü görmek için konsolda `x-ui` komutunu çalıştırın ve AWG inbound'larını panelden eklemeye başlayın.

**Kurulumdan sonra:** abonelik uç noktaları (`/sub/`, `/json/`, `/clash/`, `/awg/`) panel portu yerine **ayrı bir portta** dinler (varsayılan **2096**) — reverse proxy onu da iletmelidir. Özel geo dosyalarını **ayrı bir adla** tutun — stok adlar (`geoip.dat` / `geosite.dat` ve `_IR` / `_RU` / `_ROSCOM`) geofile güncellemesinde üzerine yazılır.

<details>
<summary><b>Panelde AWG anahtarları</b></summary>

Panelde ayrı bir «anahtarlar» ekranı yoktur — anahtar, bir AmneziaWG inbound istemcisidir:

1. **Inbounds → Add inbound**, protokol **AmneziaWG (çekirdek)** (veya yerel `amneziawg`).
2. **Clients → Add client**, bu inbound'a bağlayın.
3. QR / `.conf` indir / `/awg/{subId}` aboneliği.

Varsayılan olarak inbound `/24` alt ağı alır — ~253 istemciye kadar.

</details>

<details>
<summary><b>Host'taki mevcut AWG'den</b></summary>

Sunucuda zaten **awg-multi**, **toolza3** veya **Docker Amnezia** çalışıyorsa panel, yabancı `awg0`/`awg1` arabirimlerine **dokunmaz**. Inbounds sayfasında **«Mevcut AWG'yi içe aktar»** banner'ı çıkar: peer önizlemesi → arabirim başına tek inbound. Anahtarlar / IP'ler / port / gizleme olduğu gibi kopyalanır. Çekirdek arabirimi yerinde yeniden adlandırılır (`awg{id}`), el sıkışma kopmaz. Userspace/Docker: eski yöneticiyi durdurun — istemciler bir kez yeniden bağlanır.

Çekirdek modülü yokken LucX `awg` inbound'ları yine gömülü amneziawg-go üzerinde ayağa kalkar. Upstream'in yerel `amneziawg` protokolü panelde yanında durur.

</details>

---

## 🧿 Keenetic (Entware) Üzerine Kurulum

Panel **Keenetic / Netcraze** üzerine Entware ile doğrudan kurulabilir — Xray, tünel sidecar'ları, abonelikler ve AWG çalışır. Ancak AWG çekirdeği **derlenmez** (Keenetic donanım yazılımı kapalıdır, çekirdek başlıkları yoktur): LucX `awg` inbound'ları gömülü amneziawg-go üzerinde ayağa kalkar. Phobos/wgobfs ön ayarları, donanım yazılımının stok kernel-WireGuard'ı üzerinde çalışır (KeeneticOS 4.1+); `wgosocks` ise tamamen çekirdeksiz çalışır. Yalnızca **aarch64 / 64 bit modeller** (mips ve armv7 desteklenmez — LucX sürümleri amd64/arm64 için derlenir).

```bash
opkg update && opkg install curl bash
curl -O https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/bin/lucx-keenetic.sh
bash lucx-keenetic.sh install
```

Sarmalayıcı, [x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) betiğinden uyarlanmıştır (yazar [tommilevs](https://gitlab.com/tommilevs), GPL-3.0) — kendisine teşekkürler. Yönetim: `/opt/bin/x-ui` (arşivdeki Linux betiği değil). Ayrıntılar [kılavuzda](../../docs/content/docs/en/guide/install-keenetic.mdx). Router üzerinde `install-awg` çalıştırmayın ve sarmalayıcıyı upstream `x-ui.sh` ile değiştirmeyin; güncellemeleri `bash lucx-keenetic.sh update` ile yapın.

---

## 📜 Lisans ve Şartlar

Proje, kendi kodu için **çift lisansla** yayımlanır; üçüncü taraf ikili dosyalar/veriler ise upstream koşullarına göre dağıtılır (tam matris: [LICENSING.md](../LICENSING.md)):

<details>
<summary><b>Lisans matrisi</b></summary>

| Bileşen | Lisans |
|---|---|
| Orijinal 3x-ui kaynak kodu | **GPL-3.0** |
| LucX-UI bileşenleri (`internal/awg/`, `internal/lucx/`, LucX ön yüz sayfaları) | **PolyForm Noncommercial 1.0.0** |
| `bin/caddy-naive-*` (Caddy) | **Apache-2.0** |
| `forward_proxy` eklentisi ([klzgrad](https://github.com/klzgrad/forwardproxy)) | **MIT** |
| NaiveProxy / `bin/naive-client-*` ([klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)) | **BSD-3-Clause** |
| `bin/olcrtc-*` ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — openlibrecommunity fork'u) | **Apache-2.0** |
| `bin/qwdtt-*` ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)) | **GPL-3.0** |
| `bin/csqtt-*` ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)) | **PolyForm Noncommercial 1.0.0** (amurcanov; LucX izni bunu kapsamaz) |
| `bin/mrtt-*` ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)) | **GPL-3.0** |
| `bin/openflux-*` ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)) | **GPL-3.0** |
| `bin/masterdns-*` ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)) | MIT ailesi (bkz. depo) |
| `bin/wgobfs-*` ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`) | **GPL-3.0** (harici ikili dosya) |
| `bin/nginx-*` (Gateway, `ssl_preread`) | **BSD-2-Clause** |
| `bin/mieru-*` (`mita`, [enfein/mieru](https://github.com/enfein/mieru)) | **GPL-3.0** |
| `bin/trusttunnel-*` ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)) | **Apache-2.0** |
| `bin/anytls-*` ([anytls/anytls-go](https://github.com/anytls/anytls-go)) | Upstream'de açık bir lisans yok (bkz. LICENSING.md) |
| `bin/aivpn-*` ([infosave2007/aivpn](https://github.com/infosave2007/aivpn)) | **MIT** |
| AmneziaWG kernel module & tools ([amnezia-vpn](https://github.com/amnezia-vpn)) | **GPL-2.0** (modül; host'a kurulur) |
| Hazır geo `.dat` (Loyalsoldier / IR / RU / ROSCOM) | Her veri kümesinin koşulları (bkz. LICENSING.md) |

Tünel ikili dosyaları **alt süreçlerdir** — panel onları statik olarak bağlamaz. qWDTT'nin GPL'si o ikiliye ve kaynaklarına ilişkindir, LucX'in PolyForm koduna değil. CSQTT başkasının PolyForm NC'sidir: kendi LICENSE'ı ile dağıtılır; LucX'in ticari izni onu kapsamaz.

</details>

---

## 🤝 Teşekkürler ve kaynaklar

LucX-UI birçok açık kaynak projesi ve birçok insanın emeği üzerine kuruludur. Hepinize teşekkürler.

<details>
<summary><b>Test edenler & katkıda bulunanlar</b></summary>

- **VladufQa**, **Kirill Rudenko** ([PR #13](https://github.com/AlexeyLCP/lucx-ui/pull/13) — AWG `routeThroughXray`), **302ba (Alex)** ([PR #24](https://github.com/AlexeyLCP/lucx-ui/pull/24)), **Aleksandr SacredX**, **alireza0**, **[3x-ui](https://github.com/MHSanaei/3x-ui)** ekibi ([MHSanaei](https://github.com/MHSanaei) ve katkıda bulunanlar).

</details>

<details>
<summary><b>Mali destekleyenler</b> (Boosty, seviyelere göre)</summary>

Aynı liste panelin «Sponsorlar» sayfasında da gösterilir (`/panel/sponsors`).

- **Handshake**: **VladufQa**, **пётр смолин**
- **Pong**: **Сила Растений**, **Mr. Zaic**
- **Ping**: **Камслат Глорихо**, **Михаил Ляшенко**
- Aboneler: **Игорь**, **Aleksandr S.**

</details>

<details>
<summary><b>Taşınan upstream PR'lar</b></summary>

- **[STRENCH0](https://github.com/STRENCH0)** — [MHSanaei/3x-ui#6165](https://github.com/MHSanaei/3x-ui/pull/6165) *feat(xray): browse geosite/geoip categories from routing rules* (geodata browser).

</details>

<details>
<summary><b>Projeler & ilham</b></summary>

| Proje | Kullandığımız | Lisans |
|---|---|---|
| [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) | Temel panel | GPL-3.0 |
| [amnezia-vpn](https://github.com/amnezia-vpn) — kernel module & tools | AmneziaWG / AWG3 protokolü | GPL-2.0 (modül) |
| [klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) | NaiveProxy protokolü / istemci referansı | BSD-3-Clause |
| [klzgrad/forwardproxy](https://github.com/klzgrad/forwardproxy) + Caddy | NaiveProxy sidecar ikili dosyası | MIT + Apache-2.0 |
| [ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) ([openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc) fork'u) | olcRTC çekirdeği | Apache-2.0 |
| [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) | WireGuard gizleme çekirdeği (STUN/AUTO/NONE) | GPL-3.0 |
| [Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) — `src/phobos-obfuscator` | wgobfs motoru: kernel-WireGuard (`wgo`) gizleme ön ayarları ve wgosocks (mode=socks5, MEDIA/TLS maskeleme, socks5-users), `phobos://` biçimi | GPL-3.0 (çekirdek), AGPL-3.0 (onların paneli — kullanılmıyor) |
| [ttrroyy/MRTT](https://github.com/ttrroyy/MRTT) | MRTT sunucusu | GPL-3.0 |
| [p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux) | OpenFlux sunucusu (l4-exit) | GPL-3.0 |
| [masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN) | MasterDNSVPN sunucusu (DNS tüneli) | MIT ailesi |
| [nginx](https://nginx.org/) | Gateway SNI-mux (`ssl_preread`) | BSD-2-Clause |
| [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android) | qWDTT sunucusu | GPL-3.0 |
| [amurcanov/csqtt](https://github.com/amurcanov/csqtt) | CSQTT sunucusu | PolyForm NC |
| [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) | CSQTT iOS istemcisi | GPL-3.0 |
| [enfein/mieru](https://github.com/enfein/mieru) | mieru `mita` sunucusu | GPL-3.0 |
| [TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel) | TrustTunnel uç noktası | Apache-2.0 |
| [anytls/anytls-go](https://github.com/anytls/anytls-go) | AnyTLS sunucusu | Açık lisans yok |
| [elector1337/3x-ui-naive](https://github.com/elector1337/3x-ui-naive) | Caddyfile entegrasyon referansı | — |
| [Bebrik2283555/Ex3-ui](https://github.com/Bebrik2283555/Ex3-ui) | Panelde tünel sidecar kavramı (qWDTT / olcRTC) | — |
| [hydraponique/3x-ui](https://github.com/hydraponique/3x-ui), [roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip), [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite), [roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing) | RoscomVPN geo paketi + Happ profilleri | Upstream |
| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat), [chocolate4u/Iran-v2ray-rules](https://github.com/chocolate4u/Iran-v2ray-rules), [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | Hazır geoip/geosite | Upstream |
| [pumbaX/awg-multi-script](https://github.com/pumbaX/awg-multi-script), [hoaxisr/awg-manager](https://github.com/hoaxisr/awg-manager) | AWG operasyonlarında ilham | — |
| [own-open-source/x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) ([tommilevs](https://gitlab.com/tommilevs)) | Entware sarmalayıcısı — `bin/lucx-keenetic.sh` (Keenetic) temeli | GPL-3.0 |
| [phenomenonRT](https://github.com/phenomenonRT), [phenomenonrt.github.io/generatorM üreteci](https://phenomenonrt.github.io/generatorM/) | Minecraft Bedrock (RakNet) için AWG ön ayarı: `minecraft` cps profilleri | — |
| [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client), [refraction-networking/utls](https://github.com/refraction-networking/utls) | CPS için TLS parmak izi referansları | — |

</details>

---

## ☕ Projeyi Destekleyin

LucX-UI kişisel kullanım için ücretsizdir. **Beğendiyseniz depoya ⭐ verin**: bu, başkalarının projeyi bulmasına ve geliştirmenin desteklenmesine yardımcı olur. Bağışlar isteğe bağlıdır, ama her zaman sevinilir:

<details>
<summary><b>Bağışlar</b></summary>

| Yöntem | Bilgiler |
|---|---|
| ⭐ **GitHub Star** | [Star AlexeyLCP/lucx-ui](https://github.com/AlexeyLCP/lucx-ui) |
| 🟠 **Boosty** (abonelik) | [boosty.to/alexeylcp](https://boosty.to/alexeylcp) |
| 🟠 **Boosty** (tek seferlik) | [boosty.to/alexeylcp/donate](https://boosty.to/alexeylcp/donate) |
| 🇷🇺 **YooMoney** (RUB, Rusya) | [yoomoney.ru/to/41001989176429](https://yoomoney.ru/to/41001989176429) |
| 💎 **USDT (TON)** | `UQC48dE4i35bjEU4jljx0h1CGeXMu77eKZwN5W4gbcibmqDs` |
| 💠 **USDT (ERC-20)** | `0xA49aBc042c5BB3d682788D3DEB2eAC833343a873` |

</details>

---

## 🛠️ Geliştiriciler İçin

<details>
<summary><b>Mimari, derleme ve upstream senkronizasyonu (genişletmek için tıklayın)</b></summary>

**Mimari ve izolasyon kuralı.** Tüm LucX kodu izole paketlerde yaşar (`internal/awg/`, `internal/lucx/`); upstream 3x-ui dosyalarındaki değişiklikler yalnızca `// LUCX-HOOK` / `// END LUCX-HOOK` işaretçileri içinde yapılır, böylece her upstream sürümü neredeyse rutin bir porting'e indirgenir. [AGENTS.md](../../AGENTS.md) dosyasına bakın — orada tam mimari haritası, proje kuralları, bilinen sorunlar ve hata ayıklama desenleri vardır.

**Kaynaktan derleme** (Go 1.27+, Node.js 24+, SQLite için CGO'lu gcc gerekir — yalnızca Linux'ta tam olarak derlenir; gcc olmayan Windows'ta CGO sqlite paketi düşer):

```bash
cd frontend && npm run build && cd ..
go build -o /tmp/x-ui .
# проверка перед push: bin/check-lucx.sh  (LUCX-HOOK + internal/awg|lucx)
```

**Upstream senkronizasyon prosedürü** (güncel taban — upstream **v3.12.0**; upstream'in tag'lerini/main'ini birleştirin, eski v3.5→v3.6'yı değil):

```bash
git fetch origin --tags
git merge --no-commit --no-ff origin/main
# разрешение конфликтов блок за блоком (см. AGENTS.md правило 8) — никогда целиком --ours/--theirs
git grep -c "LUCX-HOOK"  # сравнить количество маркеров до/после — так видно потерянные блоки
go build ./... && go vet ./... && go test ./internal/awg/... ./internal/lucx/...
```

</details>

<!-- END LUCX-HOOK -->
