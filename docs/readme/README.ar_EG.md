<!-- LUCX-HOOK: LucX-UI fork README — Streamlined AR README. Keep in sync with LICENSING.md and AGENTS.md. -->
# LucX-UI

> **لوحة Xray متقدمة** — AmneziaWG (نواة + أصلي، حتى 3.1)، استيراد AWG الموجود، sidecar-ات الأنفاق و sidecar outbounds (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy)، موقع التمويه Cover + Gateway، Scanner Guard، اشتراكات Clash / Amnezia `vpn://` / Happ، حزم RoscomVPN + Geo-Aggregator geo، توجيه Happ.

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
  <b>العربية</b> |
  <a href="README.zh_CN.md">中文</a> |
  <a href="README.es_ES.md">Español</a> |
  <a href="README.tr_TR.md">Türkçe</a>
</p>

> [!WARNING]
> **مخصص للاستخدام الشخصي، غير التجاري، العلمي، البحثي والتعليمي فقط.** الاستخدام التجاري — بما فيه إعادة بيع VPN أو اللوحات المدفوعة — يتطلب إذناً كتابياً صريحاً بموجب ترخيص PolyForm Noncommercial 1.0.0.

---

## ⚡ البدء السريع

تثبيت بأمر واحد على **Linux (Ubuntu / Debian / CentOS / AlmaLinux / Arch وغيرها)**:

```bash
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

إذا كان GitHub غير متاح — يمكن أخذ الملفات نفسها من Yandex (SourceCraft). لا حاجة إلى توكنات ولا git: تُنزَّل اللوحة وملفات geo والسكربتات في أرشيف واحد:

```bash
mkdir -p /tmp/lucx-dist && curl -fsSL https://codeload.sourcecraft.tech/alexeylcp/lucx-ui/tarball/refs/heads/dist | tar -xz --strip-components=1 -C /tmp/lucx-dist && sudo bash /tmp/lucx-dist/install.sh --yandex
```

لاحقاً يجلب `x-ui update` التحديثات من المصدر نفسه (يُسجَّل المصدر في `/etc/x-ui/install-source`).

<details>
<summary><b>🛠️ خيارات التثبيت الإضافية (Cloud-Init، Docker، PostgreSQL، متغيرات البيئة)</b></summary>

### التثبيت التلقائي (Cloud-Init)
```bash
XUI_NONINTERACTIVE=1 bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```
تُحفظ بيانات الدخول في `/etc/x-ui/install-result.env`.

### Docker
تُبنى الصور عند كل وسم إصدار (`ghcr.io/alexeylcp/lucx-ui`):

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

أو `docker compose up -d` — الصورة نفسها؛ و`docker compose build` يبني محلياً.

مع PostgreSQL: ألغِ التعليق عن `XUI_DB_*` في `docker-compose.yml` وشغّل:

```bash
docker compose --profile postgres up -d
```

### متغيرات البيئة الرئيسية (`/etc/default/x-ui`)
| المتغير | الوصف | الافتراضي |
| --- | --- | --- |
| `XUI_DB_TYPE` | محرك قاعدة البيانات (`sqlite` أو `postgres`) | `sqlite` |
| `XUI_DB_DSN` | DSN لـ PostgreSQL | — |
| `XUI_ENABLE_FAIL2BAN` | تفعيل Fail2ban لفرض حد الـ IP | `true` |
| `XUI_LOG_LEVEL` | مستوى السجلات (`debug`, `info`, `notice`, `warning`, `error`) | `info` |

</details>

---

## 🛡️ لماذا LucX-UI؟

[3x-ui](https://github.com/MHSanaei/3x-ui) — لوحة متعددة البروتوكولات ممتازة بواجهة أمامية حديثة (React 19 + Ant Design 6). يحافظ LucX-UI على كل ما في 3x-ui ويضيف ما ينقصه upstream: **AmneziaWG للنواة** (إلى جانب `amneziawg` الأصلي من upstream)، **استيراد AWG الموجود**، **sidecar-ات الأنفاق** (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy)، **موقع التمويه Cover + Gateway** و**Scanner Guard**، **اشتراكات موسّعة** (Clash Meta AWG، Amnezia `vpn://`، Happ) و**حزم RoscomVPN / Geo-Aggregator geo + ملفات Happ** (متصفح geodata موجود أصلاً في upstream — [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165)، v3.7.0):

<details>
<summary><b>المقارنة مع 3x-ui</b></summary>

| الميزة | 3x-ui | LucX-UI |
|---|:---:|:---:|
| AmneziaWG inbound (sidecar نواة عبر `awg-quick`) | ✗ | ✓ |
| AmneziaWG inbound أصلي (`amneziawg`، مساحة المستخدم) | ✓ | ✓ |
| استيراد AWG الموجود (awg-multi / toolza3 / Docker) | ✗ | ✓ |
| Kernel AWG بلا وحدة → amneziawg-go المدمج | ✗ | ✓ |
| سرعة حية لعملاء AWG وinboundات في اللوحة | ✗ | ✓ |
| تعتيم AWG CPS (TLS / DNS / SIP / QUIC + بصمات المتصفح) | ✗ | ✓ |
| AWG outbound — ربط VPN بسيرفرات AWG upstream (`awgo-N`) | ✗ | ✓ |
| AWG3 / HeaderProtectionKey | ✗ | ✓ |
| AWG 3.1 (`RandomTrailers` / `DisableCookies`، ضد DPI) | ✗ | ✓ |
| بروفايلات إصدارات إعدادات العملاء (1.5 / 2 / 3 / 3.1) | ✗ | ✓ |
| تشخيص AWG من اللوحة (routing / NAT / peers / handshakes) | ✗ | ✓ |
| AWG في Clash Meta + اشتراك Amnezia `/awg/` (`.conf` / `vpn://`) | ✗ | ✓ |
| sidecar نفق NaiveProxy (Caddy + forward_proxy، تحت إشراف اللوحة) | ✗ | ✓ |
| بيانات اعتماد NaiveProxy لكل عميل + `naive+https://` في الاشتراكات | ✗ | ✓ |
| NaiveProxy → توجيه Xray (جسر SOCKS loopback، اختياري) | ✗ | ✓ |
| sidecar نفق olcRTC (WebRTC عبر غرف meet، تحت الإشراف) | ✗ | ✓ |
| sidecar نفق qWDTT (WireGuard عبر VK TURN، تحت الإشراف) | ✗ | ✓ |
| sidecar نفق CSQTT (TURN/RTP، تحت الإشراف؛ ليس qWDTT) | ✗ | ✓ |
| sidecar نفق MRTT (TCP-over-WebRTC عبر VK Teams/MAX، تحت الإشراف) | ✗ | ✓ |
| sidecar نفق MasterDNSVPN (نفق DNS عبر نطاق مُفوَّض) | ✗ | ✓ |
| sidecar نفق OpenFlux (l4-exit، قنوات URL لـ Yandex / Mail.ru / Cups) | ✗ | ✓ |
| wgosocks — خروج SOCKS5 على محرك wgobfs (`phobos://`، login/password) | ✗ | ✓ |
| تعتيم kernel-WireGuard (wgobfs: MEDIA / TLS / AUTO / NONE) | ✗ | ✓ |
| موقع التمويه Cover (:80/:443، Behind cover، صفحة دخول) + Gateway SNI-mux | ✗ | ✓ |
| Scanner Guard — حجب شبكات scanners الـ RKN (ipset / nftables، تحديث تلقائي) | ✗ | ✓ |
| sidecar نفق AIVPN (VPN UDP مضاد لـ DPI، أقنعة QUIC/STUN، مفاتيح `aivpn://`) | ✗ | ✓ |
| sidecar نفق mieru (`mita`، ترافيك لكل عميل، تحت الإشراف) | ✗ | ✓ |
| sidecar نفق AnyTLS (anytls-go، بروكسي TLS) | ✗ | ✓ |
| sidecar TrustTunnel (بروتوكول AdGuard VPN، يشبه HTTPS، تحت الإشراف) | ✗ | ✓ |
| sidecar outbounds (عميل Naive / mieru / TrustTunnel → SOCKS، routing والمجمّعات) | ✗ | ✓ |
| Geodata browser — اختيار فئات geosite/geoip من اللوحة | ✓ | ✓ |
| حزمة RoscomVPN geo (`geoip/geosite_ROSCOM.dat`، قوائم RKN) | ✗ | ✓ |
| حزمة Geo-Aggregator geo (`geoip/geosite_GA.dat`، تجميع قوائم الحجب الروسية) | ✗ | ✓ |
| بروفايلات توجيه Happ (RoscomVPN deeplink + مخصصة) | ✗ | ✓ |
| روابط outbound لـ Smart Cluster (مولّد إعدادات outbound من inbound) | ✗ | ✓ |
| واجهة أمامية React 19 + AntD 6 + Vite 8 + Zod 4 | ✓ | ✓ (موروث) |
| جميع بروتوكولات Xray (VLESS / VMess / Trojan / Shadowsocks / ...) | ✓ | ✓ |
| inbound وكيل ويب تلغرام (`tproxy`، t.me/webproxy) | ✗ | ✓ |
| مزامنة upstream سلسة (عزل LUCX-HOOK) | — | ✓ |

</details>

sidecar النواة (تماماً مثل MTProto `mtg` في 3x-ui) يعني أن AWG يعمل كواجهة نواة حقيقية، لا كغلاف لمساحة المستخدم: يوجّه Xray الترافيك المفكوك عبر inbound الـ TUN الخاص به، لذا تعمل على ترافيك AWG كل ميزات Xray — التوجيه، الشمّ (sniffing)، قواعد النطاقات. إذا تعذّر بناء الوحدة، يُرفع نفس inbound LucX `awg` على amneziawg-go المدمج. بروتوكول upstream الأصلي `amneziawg` يبقى في اللوحة بجانبه.

---

## 🌟 حول مشروع LucX-UI

**LucX-UI** — نسخة مطوَّرة من [3x-ui](https://github.com/MHSanaei/3x-ui) (متزامنة الآن مع upstream **v3.12.0**). إلى بروتوكولات Xray الافتراضية تُضاف: **AmneziaWG** بوضعين — sidecar النواة `awg` (مثل MTProto/`mtg`) و`amneziawg` الأصلي من upstream — حتى **AWG 3.1**؛ **استيراد** awg-multi / toolza3 / Docker / AmneziaVPN؛ **sidecar-ات أنفاق** تحت إشراف اللوحة (NaiveProxy، olcRTC، qWDTT، CSQTT، MRTT، mieru، TrustTunnel، AnyTLS، AIVPN، MasterDNSVPN، OpenFlux، wgobfs/wgosocks)؛ **موقع التمويه Cover + Gateway SNI-mux** و**Scanner Guard**؛ **اشتراكات** موسّعة (Clash Meta AWG، Amnezia `/awg/` + `vpn://`، Happ routing)؛ **وكيل ويب تلغرام** (`tproxy`) و**حزم RoscomVPN / Geo-Aggregator geo** (متصفح الفئات مشترك مع upstream منذ v3.7.0). توافق 100% مع upstream يضمنه عزل `LUCX-HOOK` الصارم.

<details>
<summary><b>🛡️ ميزات AmneziaWG (AWG)</b></summary>

- **AWG Inbounds & Outbounds** — sidecar النواة (`awg-quick`)، وضع عميل dial-out إلى سيرفرات AWG upstream (`awgo-{id}`)، reconcile تلقائي كل 10 ثوانٍ، ومجمّع مدمج لوحدة النواة عبر DKMS.
- **محرّكان** — في اللوحة كلا الوضعين: `AmneziaWG (نواة)` عبر `awg-quick` عند وجود الوحدة، و`amneziawg` الأصلي من upstream. بلا وحدة يعمل inbound LucX `awg` عبر amneziawg-go المدمج (SOCKS داخل Xray)؛ ومع الوحدة — عبر النواة، دون تغيير الإعدادات.
- **استيراد AWG الموجود** — تظهر لافتة استيراد في Inbounds: awg-multi / toolza3 / Docker Amnezia / AmneziaVPN. تُنقل المفاتيح وIP والمنفذ والتعتيم كما هي؛ وتُعاد تسمية واجهة النواة في مكانها دون انقطاع المصافحة.
- **سرعة حية** — أعمدة سرعة لعملاء AWG وinboundات في صفحتي Clients / Inbounds (إحصاءات Xray لا ترى AWG).
- **تعتيم متقدم** — بروفايلات Lite / Standard / Pro / Premium / Minecraft (Jc/Jmin/Jmax/S1–S4/H1–H4، وPremium يضيف أيضاً أحجام TLS 1.3 handshake + HPK، وMinecraft — أحجام RakNet + كامل I1–I5)، محاكاة حزم CPS (TLS، DNS، SIP، QUIC) وبصمات TLS للمتصفحات (Chrome، Firefox، Safari).
- **AWG3 / HeaderProtectionKey** — حماية العناوين في AmneziaWG 3 بمفاتيح 32-بايت تُولَّد تلقائياً؛ إصدار البروتوكول الأقصى المحدد على السيرفر يحدد الميزات التي تُكتب في إعدادات العملاء.
- **AWG 3.1** — `RandomTrailers` (ذيل حزمة عشوائي يكسر تصنيف DPI حسب الأحجام) و`DisableCookies`؛ تُرقّى وحدة النواة والأدوات تلقائياً إلى v3.1 مع اللوحة.
- **بروفايلات إصدارات العملاء** — توليد إعدادات عملاء AWG 1.5 / 2 / 3 / 3.1 من inbound واحد: اختر الصيغة التي يفهمها تطبيق عميلك.
- **التقاط التوقيع الحي** — تُجمع معاملات التعتيم I1–I5 من مصافحات QUIC حقيقية مع النطاقات الأمامية (front).
- **التوجيه والتشخيص** — وضعا توجيه (Kernel NAT و Route through Xray مع policy routing وsniffing) بالإضافة إلى تشخيص AWG بنقرة واحدة من اللوحة.

</details>

<details>
<summary><b>🚇 Sidecar-ات الأنفاق (NaiveProxy، olcRTC، qWDTT، CSQTT، MRTT، mieru، TrustTunnel، AnyTLS، AIVPN، MasterDNSVPN، OpenFlux، wgobfs، Telegram WEB proxy)</b></summary>

- **NaiveProxy** — Caddy مع إضافة `forward_proxy` (فرع [klzgrad](https://github.com/klzgrad/forwardproxy)، حشو HTTP/2 وHTTP/3) يعمل كـ sidecar تحت إشراف اللوحة: اللوحة هي من يولّد Caddyfile وتدير start/stop/restart مع إعادة تشغيل تلقائية عند الأعطال، وفحص صحة ثلاثي المستويات (process → TCP → TLS).
- **بيانات اعتماد لكل عميل** — كل عميل مفعّل في اللوحة يحصل تلقائياً على زوج `basic_auth` شخصي (يُشتق من سر اللوحة ولا يُخزَّن في أي مكان)؛ عند تعطيل العميل تُلغى بيانات الاعتماد في reconcile التالي.
- **الاشتراكات** — في اشتراك كل عميل، بجانب Xray/AWG، يظهر رابطه الشخصي `naive+https://` (الصيغة القياسية لـ NekoBox / husi / Exclave)؛ وفي اللوحة رمز QR ومولّد كلمات مرور قوية.
- **تجربة اللوحة** — Auto TLS (Let's Encrypt) أو cert/key الخاص بك، وضع raw-Caddyfile مع تحقق `caddy adapt`، معاينة Caddyfile، سجلات العملية، رفع/تنزيل الثنائي.
- **التوجيه عبر Xray (اختياري)** — يمكن لـ Caddy الاتصال بالوجهات عبر جسر SOCKS loopback مخفي (`upstream socks5://127.0.0.1:…` في forward_proxy الأصلي، بلا تصحيح للثنائي) بالوسم `lucx-tunnel-naive`: فيحصل ترافيك NaiveProxy على التوجيه / الشمّ / قواعد النطاقات الكاملة لدى Xray (مثل MTProto). الخروج الافتراضي مباشر.
- **olcRTC** — نفق TCP-over-WebRTC عبر غرفة فيديو قانونية ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — فرع مُعتنى لـ [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc) المؤرشفة، Apache-2.0): Jitsi / Yandex Telemost / WB Stream. لا حاجة لمنافذ عامة على الـ VPS — الثنائي يدخل الغرفة كمشارك صامت عادي. اللوحة تولّد server YAML، تراقب العملية وتصدر URI `olcrtc://` قابلاً للنسخ لعملاء [Ghostlane](https://github.com/ghostlane-project/ghostlane) / owenclave / olcbox.
- **qWDTT** — WireGuard عبر ريليات TURN لمكالمات VK ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)، سيرفر GPL-3.0). يتطلب root (TUN + NAT). اللوحة تراقب العملية وتصدر `qwdtt://` / `wdtt://` واشتراك JSON لعميل Android. يمرّر المشغّل قيم VK call hash الحية بنفسه.
- **CSQTT** — نفق TURN/RTP ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)، PolyForm NC). غير متوافق مع qWDTT (لا يعيشان على مضيف واحد). كلمة مرور واحدة = جهاز واحد. رابط المشاركة `csqtt://…` — من core 2.5.0 يُشفَّر AES-256-GCM (كلمة المرور في داخله، ولا تُمرَّر نصاً صريحاً). يمكن إخراج لوحة ويب CSQTT (الأعضاء، الإحصاءات) خلف الموقع: مسارها وlogin وpassword الخاصان بها (`webUser` / `webPass` / `webPath`)، ويُغلق المنفذ الخارجي 46002 بالجدار الناري. العملاء: تطبيق Android CSQTT APK، وiOS [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) بوضع CSQTT. الترخيص التجاري LucX لا يشمل CSQTT.
- **mieru** — بروكسي مقاوم للرقابة عبر بروتوكول خاص بدلاً من TLS ([enfein/mieru](https://github.com/enfein/mieru) `mita`، GPL-3.0). متعدد العملاء: لكل عميل لوحة بيانات HMAC الخاصة، عدّاد ترافيك منفصل وحالة اتصال، ورابط مشاركة `mierus://`. العملاء: mieru CLI، mihomo، Clash Verge Rev، husi، Exclave.
- **TrustTunnel** — بروتوكول AdGuard VPN ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)، Apache-2.0): الترافيك لا يمكن تمييزه عن HTTPS العادي (HTTP/1.1 + HTTP/2 + QUIC). يستخدم شهادة ACME الخاصة باللوحة (يتطلب نطاقاً بشهادة صادرة)، ويصدر deep-link `tt://?` لعملاء Flutter / CLI.
- **Sidecar أي TLS (AnyTLS)** — [anytls/anytls-go](https://github.com/anytls/anytls-go) `anytls-server` مع طبقة LucX للشهادات: بروكسي TLS يفكّ مصافحة TLS الخارجية لإخفاء بصمة TLS-in-TLS. الشهادات: ACME اللوحة (`webCertFile`/`webKeyFile`) أو certFile/keyFile الخاصتان (بلا شهادة أو إن لم يكن SNI في SAN لن يُحفَظ الـ inbound). كلمة مرور واحدة مشتركة لكل inbound؛ المشاركة `anytls://pass@host:port/?sni=…`. العملاء: sing-box، mihomo، Shadowrocket، Stash، Loon.
- **وكيل ويب تلغرام (`tproxy`)** — sidecar `tproxy-server` + MTProxy الرسمي + Caddy TLS reverse_proxy على `hostname:443`، ويحصل العميل على `t.me/webproxy`. الباك-إند على اختيارك: `tproxy-server` + MTProxy الكلاسيكي أو **MTProto Zig** الجديد (ريليّ HTTPS/WebSocket). مسار «عبر Xray» **موقوف** حتى الآن (MTProxy يخرج مباشرة؛ انظر lucx.211).
- **MRTT** — نفق TCP-over-WebRTC عبر ريليات مكالمات VK Teams / MAX ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)، GPL-3.0). متعدد العملاء: لكل عميل مفعّل في اللوحة كلمة مرور مشتقة خاصة ورابط `mrtt://`. يتطلب root (TUN + جدار ناري تديره اللوحة).
- **MasterDNSVPN** — نفق DNS ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)): سجل NS لنطاق مُفوَّض يشير إلى هذا المضيف، واستعلامات DNS تحمل الترافيك. QR/الاشتراك يعطيان TOML الخاص بالعميل (base64) — فكّه وفق تعليمات عميل MasterDnsVPN.
- **OpenFlux** — l4-exit ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)، GPL-3.0): رابط واحد = عميل نشط واحد؛ مستخدم جديد = inbound جديد بمنفذه وقناة URL الخاصة به. الوضع المباشر يستخدم منفذ الـ inbound؛ ويمكن إضافة قنوات URL إضافية لـ Yandex / Mail.ru / Cups.
- **wgosocks (محرك wgobfs)** — خروج SOCKS5 على محرك المُعتم ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`، GPL-3.0، فرع من [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator)): التطبيقات تتحدث SOCKS5 مع عميل مُعتم محلي، والترافيك يخرج من هذا السيرفر. يحصل العميل على رابط `phobos://` مع login/password؛ التمويه MEDIA (RTP) / TLS / AUTO / NONE (XOR فقط). المحرك نفسه يضيف بروفايلات تعتيم إلى inbound الـ kernel-WireGuard (`wgo`).
- **AIVPN** — VPN UDP مضاد لـ DPI ([infosave2007/aivpn](https://github.com/infosave2007/aivpn)، MIT): تُقنَّع الحزم كـ STUN / QUIC v1 (HTTP/3 CONNECT-UDP) / ICE-ميديا لمكالمات Zoom وTelemost وTelegram وWhatsApp؛ مع ratchet للـ PFS مدمج. يتطلب root — النواة تُنشئ TUN وNAT بنفسها. اللوحة تولّد `server.json`، تراقب العملية وتوزع مفاتيح `aivpn://` عبر management API (النواة هي من ينتج المفاتيح، اللوحة لا تولّد شيئاً). العملاء: تطبيقات AIVPN الرسمية (Android / Windows / iOS). inbound واحد لكل مضيف.
- **Sidecar outbounds** — وضع عميل Naive / mieru / TrustTunnel: الصق رابط المشاركة (`naive+https://` / `mierus://` / `tt://`) — يظهر الوسم في routing ومجمّعات الموازنة (مثل AWG outbound). عند التعطيل يذهب الترافيك إلى blackhole لا إلى `direct` — لا يتسرّب شيء. ثنائيات العميل في tar.gz.

</details>

<details>
<summary><b>🛡️ التمويه والحماية (Cover، Gateway، Scanner Guard)</b></summary>

- **Cover (موقع التمويه)** — موقع كاموفلاج على :80/:443 بشهادة TLS الخاصة باللوحة. NaiveProxy ووكيل ويب تلغرام يختبئان «خلف الكوفر» (Behind cover)؛ مسارات الـ path تؤدي إلى inboundات loopback لدى Xray (WS/HTTPUpgrade — HTTP/1.1، XHTTP/gRPC — HTTP/2)؛ وضع «صفحة الدخول» يرد بنموذج به خطأ على أي عنوان — لا دخول ممكن، والموقع يبدو حياً.
- **Gateway (SNI-mux)** — مُضاعِف SNI اختياري على TCP 443 (nginx `ssl_preread`): عدة خدمات HTTPS على منفذ واحد دون تعارض أسماء. يُفعَّل بزر في صفحة Masking، ولا يمسّ inboundات الموجودة عند التثبيت/التحديث.
- **Scanner Guard** — يحجب الاتصالات الواردة من شبكات scanners المعروفة للـ RKN/الهيئات الحكومية عبر ipset + iptables أو nftables الأصلي (قاعدة DROP واحدة لكل عائلة عناوين). تُحدَّث القوائم تلقائياً، وعملاء اللوحة لا يتأثرون أبداً؛ في اللوحة: الحالة، عدّاد الاتصالات المُسقَطة، وإعادة تطبيق تلقائية للقواعد.

</details>

<details>
<summary><b>📦 الاشتراكات وgeodata وتوجيه العملاء</b></summary>

- **اشتراك Amnezia** — endpoint منفصل `/awg/{subId}` يعيد `.conf` لـ AmneziaWG صافياً (أو `?format=vpn` → جسم `vpn://…`) لـ AmneziaVPN / Happ؛ تظهر الروابط بجانب Clash / JSON / base64 في اللوحة وبوت تلغرام.
- **AWG في Clash Meta** — الاشتراك يعطي peers لـ AmneziaWG عبر `amnezia-wg-option`، فيقبل Clash Meta الـ AWG مع VLESS/Trojan.
- **Geodata browser** — افتح أي `geoip*.dat` / `geosite*.dat` مباشرة من واجهة routing: بحث الفئات، multi-select إلى القاعدة (في upstream منذ [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165) / v3.7.0، المؤلف [STRENCH0](https://github.com/STRENCH0)).
- **حزمة RoscomVPN geo** — أحدث `geoip_ROSCOM.dat` / `geosite_ROSCOM.dat` ([hydraponique/roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip)، [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)): قوائم RKN (`category-geoblock-ru`، `category-ru`، ads، YouTube / Telegram / Steam، …). التحديث: اللوحة Version → Geofiles أو قائمة `x-ui`.
- **حزمة Geo-Aggregator geo** — `geoip_GA.dat` / `geosite_GA.dat` ([Ground-Zerro/Geo-Aggregator](https://github.com/Ground-Zerro/Geo-Aggregator)): تجميع قوائم الحجب الروسية، 19 فئة (منها youtube/telegram/steam + `itDog-russia-inside`)، وفهرس الفئات في `db/catalog.json`. أسماء منفصلة، فلا تُستبدل ملفات geo المخصصة للآخرين.
- **بروفايلات Happ** — Settings → Happ: اختيار مصدر التوجيه — deeplink RoscomVPN المدمجة (Default / JsonSub / Whitelist) أو نص حر خاص بك (بالاستناد إلى [hydraponique/roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing)).

</details>

<details>
<summary><b>🚀 الميزات الأساسية لـ 3x-ui</b></summary>

- **البروتوكولات:** VLESS، VMess، Trojan، Shadowsocks، WireGuard، Hysteria2، TUIC، MTProto، HTTP، SOCKS، TUN.
- **النقل والأمان:** REALITY، TLS، XTLS، gRPC، WebSocket، XHTTP، Fallbacks.
- **الإدارة:** حصص الترافيك، حدود IP (Fail2ban)، حالة الاتصال، الاشتراكات، بوت تلغرام، REST API، Multi-node، SQLite / PostgreSQL.

</details>

<details>
<summary><b>📸 لقطات الشاشة</b></summary>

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

## 🔄 الانتقال من 3x-ui ومن AWG الموجود

يستخدم LucX-UI نفس مخطط قاعدة بيانات Xray-core / SQLite (أو PostgreSQL) الخاص بـ 3x-ui؛ وتُنشأ جداول AWG تلقائياً عند أول تشغيل. للتثبيت فوق 3x-ui عامل، خذ نسخة احتياطية من القاعدة أولاً ثم شغّل أمر التثبيت القياسي:

```bash
cp /etc/x-ui/x-ui.db /etc/x-ui/x-ui.db.bak
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

يبني المثبّت وحدة نواة AWG تلقائياً (`bin/install-awg-module.sh`، DKMS). بعد التثبيت شغّل `x-ui` في الطرفية لرؤية إصدار الوحدة، وأضف AWG inbounds من اللوحة.

**بعد التثبيت:** الاشتراكات (`/sub/`، `/json/`، `/clash/`، `/awg/`) تستمع على **منفذ منفصل** (الافتراضي **2096**)، لا منفذ اللوحة — يجب أن يمرّر الـ reverse proxy المنفذ أيضاً. ضع ملفات geo المخصصة تحت **اسم منفصل** — الأسماء الافتراضية (`geoip.dat` / `geosite.dat` و`_IR` / `_RU` / `_ROSCOM`) تُستبدل عند تحديث geofile.

<details>
<summary><b>مفاتيح AWG في اللوحة</b></summary>

لا توجد شاشة «مفاتيح» مستقلة في اللوحة — المفتاح هو عميل inbound AmneziaWG:

1. **Inbounds → Add inbound**، البروتوكول **AmneziaWG (نواة)** (أو `amneziawg` الأصلي).
2. **Clients → Add client**، اربطه بهذا الـ inbound.
3. QR / تنزيل `.conf` / اشتراك `/awg/{subId}`.

افتراضياً يحصل الـ inbound على شبكة `/24` — حتى ~253 عميلاً.

</details>

<details>
<summary><b>من AWG الموجود على المضيف</b></summary>

إذا كان السيرفر يشغّل مسبقاً **awg-multi** أو **toolza3** أو **Docker Amnezia**، فاللوحة **لا تمسّ** واجهات `awg0`/`awg1` الأجنبية. تظهر في Inbounds لافتة **«استيراد AWG الموجود»**: معاينة الأقران → inbound واحد لكل واجهة. تُنسَخ المفاتيح / IP / المنفذ / التعتيم كما هي. تُعاد تسمية واجهة النواة في مكانها (`awg{id}`) — والمصافحات لا تنقطع. Userspace/Docker: أوقف المدير القديم — يعيد العملاء الاتصال مرة واحدة.

بلا وحدة نواة، تُرفع inboundات LucX `awg` على amneziawg-go المدمج. بروتوكول upstream الأصلي `amneziawg` متاح في اللوحة بجانبه.

</details>

---

## 🧿 التثبيت على Keenetic (Entware)

يمكن تثبيت اللوحة مباشرة على **Keenetic / Netcraze** مع Entware — يعمل Xray وsidecar-ات الأنفاق والاشتراكات وAWG. نواة AWG **لا تُبنى** هنا (firmware الـ Keenetic مغلق، ولا توجد headers للنواة): تُرفع inboundات LucX `awg` على amneziawg-go المدمج. بروفايلات Phobos/wgobfs تعمل فوق kernel-WireGuard الافتراضي للـ firmware (KeeneticOS 4.1+)، و`wgosocks` يعمل بلا نواة إطلاقاً. **موديلات aarch64 / 64-بت فقط** (mips وarmv7 غير مدعومين — إصدارات LucX تُبنى لـ amd64/arm64).

```bash
opkg update && opkg install curl bash
curl -O https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/bin/lucx-keenetic.sh
bash lucx-keenetic.sh install
```

الغلاف مُكيَّف من سكربت [x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) (المؤلف [tommilevs](https://gitlab.com/tommilevs)، GPL-3.0) — شكراً له. الإدارة: `/opt/bin/x-ui` (وليس سكربت Linux من الأرشيف). التفاصيل في [الدليل](../content/docs/en/guide/install-keenetic.mdx). لا تشغّل `install-awg` على الراوتر ولا تستبدل الغلاف بـ `x-ui.sh` الافتراضي؛ وحدّث عبر `bash lucx-keenetic.sh update`.

---

## 📜 الترخيص والشروط

يُنشر المشروع تحت **ترخيصين** لكوده الخاص، أما ثنائيات/بيانات الأطراف الأخرى فتُوزَّع وفق شروط upstream الخاصة بها (المصفوفة الكاملة في [LICENSING.md](../LICENSING.md)):

<details>
<summary><b>مصفوفة التراخيص</b></summary>

| المكون | الترخيص |
|---|---|
| كود 3x-ui الأصلي | **GPL-3.0** |
| مكونات LucX-UI (`internal/awg/`، `internal/lucx/`، صفحات LucX في الواجهة) | **PolyForm Noncommercial 1.0.0** |
| `bin/caddy-naive-*` (Caddy) | **Apache-2.0** |
| إضافة `forward_proxy` ([klzgrad](https://github.com/klzgrad/forwardproxy)) | **MIT** |
| NaiveProxy / `bin/naive-client-*` ([klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)) | **BSD-3-Clause** |
| `bin/olcrtc-*` ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — فرع من openlibrecommunity) | **Apache-2.0** |
| `bin/qwdtt-*` ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)) | **GPL-3.0** |
| `bin/csqtt-*` ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)) | **PolyForm Noncommercial 1.0.0** (amurcanov؛ منح LucX لا يغطيه) |
| `bin/mrtt-*` ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)) | **GPL-3.0** |
| `bin/openflux-*` ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)) | **GPL-3.0** |
| `bin/masterdns-*` ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)) | عائلة MIT (انظر المستودع) |
| `bin/wgobfs-*` ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`) | **GPL-3.0** (ثنائي خارجي) |
| `bin/nginx-*` (Gateway، `ssl_preread`) | **BSD-2-Clause** |
| `bin/mieru-*` (`mita`، [enfein/mieru](https://github.com/enfein/mieru)) | **GPL-3.0** |
| `bin/trusttunnel-*` ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)) | **Apache-2.0** |
| `bin/anytls-*` ([anytls/anytls-go](https://github.com/anytls/anytls-go)) | لا ترخيص صريح في upstream (انظر LICENSING.md) |
| `bin/aivpn-*` ([infosave2007/aivpn](https://github.com/infosave2007/aivpn)) | **MIT** |
| وحدة AmneziaWG والأدوات ([amnezia-vpn](https://github.com/amnezia-vpn)) | **GPL-2.0** (الوحدة؛ تُثبَّت على المضيف) |
| ملفات geo `.dat` الجاهزة (Loyalsoldier / IR / RU / ROSCOM) | شروط كل مجموعة بيانات (انظر LICENSING.md) |

ثنائيات الأنفاق **عمليات فرعية** — اللوحة لا تربطها سكونياً. GPL الخاص بـ qWDTT ينطبق على ذلك الثنائي ومصادره، لا على كود LucX تحت PolyForm. CSQTT — PolyForm NC لطرف آخر: تُعاد توزيعته مع LICENSE الخاص به، والإذن التجاري LucX لا يغطيه.

</details>

---

## 🤝 الشكر والتقدير

بُني LucX-UI على العديد من مشاريع المصدر المفتوح وجهد أشخاص كثر. شكراً للجميع.

<details>
<summary><b>المختبرون والمساهمون</b></summary>

- **VladufQa**، **Kirill Rudenko** ([PR #13](https://github.com/AlexeyLCP/lucx-ui/pull/13) — AWG `routeThroughXray`)، **302ba (Alex)** ([PR #24](https://github.com/AlexeyLCP/lucx-ui/pull/24))، **Aleksandr SacredX**، **alireza0**، فريق **[3x-ui](https://github.com/MHSanaei/3x-ui)** ([MHSanaei](https://github.com/MHSanaei) والمساهمون).

</details>

<details>
<summary><b>الدعم المالي (Boosty، حسب المستوى)</b></summary>

تُعرض القائمة نفسها في صفحة «الرعاة» داخل اللوحة (`/panel/sponsors`).

- **Handshake**: **VladufQa**، **пётр смолин**
- **Pong**: **Сила Растений**، **Mr. Zaic**
- **Ping**: **Камслат Глорихو**، **Михаил Ляшенко**
- **المشتركون**: **Игорь**، **Aleksandr S.**

</details>

<details>
<summary><b>PR-ات upstream المُرحَّلة</b></summary>

- **[STRENCH0](https://github.com/STRENCH0)** — [MHSanaei/3x-ui#6165](https://github.com/MHSanaei/3x-ui/pull/6165) *feat(xray): browse geosite/geoip categories from routing rules* (geodata browser).

</details>

<details>
<summary><b>المشاريع والإلهام</b></summary>

| المشروع | ما نستخدمه | الترخيص |
|---|---|---|
| [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) | اللوحة الأساسية | GPL-3.0 |
| [amnezia-vpn](https://github.com/amnezia-vpn) — kernel module & tools | بروتوكول AmneziaWG / AWG3 | GPL-2.0 (الوحدة) |
| [klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) | بروتوكول / مرجع عميل NaiveProxy | BSD-3-Clause |
| [klzgrad/forwardproxy](https://github.com/klzgrad/forwardproxy) + Caddy | ثنائي sidecar الـ NaiveProxy | MIT + Apache-2.0 |
| [ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) (فرع من [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc)) | نواة olcRTC | Apache-2.0 |
| [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) | نواة تعتيم WireGuard (STUN/AUTO/NONE) | GPL-3.0 |
| [Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) — `src/phobos-obfuscator` | محرك wgobfs: بروفايلات تعتيم kernel-WireGuard (`wgo`) وwgosocks (mode=socks5، تمويه MEDIA/TLS، socks5-users)، صيغة `phobos://` | GPL-3.0 (النواة)، AGPL-3.0 (لوحتهم — غير مستخدمة) |
| [ttrroyy/MRTT](https://github.com/ttrroyy/MRTT) | سيرفر MRTT | GPL-3.0 |
| [p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux) | سيرفر OpenFlux (l4-exit) | GPL-3.0 |
| [masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN) | سيرفر MasterDNSVPN (نفق DNS) | عائلة MIT |
| [nginx](https://nginx.org/) | Gateway SNI-mux (`ssl_preread`) | BSD-2-Clause |
| [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android) | سيرفر qWDTT | GPL-3.0 |
| [amurcanov/csqtt](https://github.com/amurcanov/csqtt) | سيرفر CSQTT | PolyForm NC |
| [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) | عميل CSQTT لـ iOS | GPL-3.0 |
| [enfein/mieru](https://github.com/enfein/mieru) | سيرفر mieru `mita` | GPL-3.0 |
| [TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel) | نقطة نهاية TrustTunnel | Apache-2.0 |
| [anytls/anytls-go](https://github.com/anytls/anytls-go) | سيرفر AnyTLS | لا ترخيص صريح |
| [elector1337/3x-ui-naive](https://github.com/elector1337/3x-ui-naive) | مرجع تكامل Caddyfile | — |
| [Bebrik2283555/Ex3-ui](https://github.com/Bebrik2283555/Ex3-ui) | فكرة sidecar-ات الأنفاق في اللوحة (qWDTT / olcRTC) | — |
| [hydraponique/3x-ui](https://github.com/hydraponique/3x-ui)، [roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip)، [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)، [roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing) | حزمة RoscomVPN geo + بروفايلات Happ | Upstream |
| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat)، [chocolate4u/Iran-v2ray-rules](https://github.com/chocolate4u/Iran-v2ray-rules)، [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | ملفات geoip/geosite جاهزة | Upstream |
| [pumbaX/awg-multi-script](https://github.com/pumbaX/awg-multi-script)، [hoaxisr/awg-manager](https://github.com/hoaxisr/awg-manager) | إلهام عمليات AWG | — |
| [own-open-source/x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) ([tommilevs](https://gitlab.com/tommilevs)) | غلاف Entware — أساس `bin/lucx-keenetic.sh` (Keenetic) | GPL-3.0 |
| [phenomenonRT](https://github.com/phenomenonRT)، [مولّد المحاكاة phenomenonrt.github.io/generatorM](https://phenomenonrt.github.io/generatorM/) | بروفايل AWG لمود Minecraft Bedrock (RakNet): بروفايلات `minecraft` cps | — |
| [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client)، [refraction-networking/utls](https://github.com/refraction-networking/utls) | مراجع بصمات TLS للـ CPS | — |

</details>

---

## ☕ دعم المشروع

LucX-UI مجاني للاستخدام الشخصي. **أعجبك المشروع؟ ضع ⭐ للمستودع**: هذا يساعد غيرك على إيجاد المشروع ويدعم التطوير. التبرعات اختيارية لكنها تسعد دائماً:

<details>
<summary><b>التبرعات</b></summary>

| الطريقة | التفاصيل |
|---|---|
| ⭐ **GitHub Star** | [Star AlexeyLCP/lucx-ui](https://github.com/AlexeyLCP/lucx-ui) |
| 🟠 **Boosty** (اشتراك) | [boosty.to/alexeylcp](https://boosty.to/alexeylcp) |
| 🟠 **Boosty** (مرة واحدة) | [boosty.to/alexeylcp/donate](https://boosty.to/alexeylcp/donate) |
| 🇷🇺 **YooMoney** (RUB، روسيا) | [yoomoney.ru/to/41001989176429](https://yoomoney.ru/to/41001989176429) |
| 💎 **USDT (TON)** | `UQC48dE4i35bjEU4jljx0h1CGeXMu77eKZwN5W4gbcibmqDs` |
| 💠 **USDT (ERC-20)** | `0xA49aBc042c5BB3d682788D3DEB2eAC833343a873` |

</details>

---

## 🛠️ للمطورين

<details>
<summary><b>المعمارية والبناء والمزامنة مع upstream (انقر للتوسعة)</b></summary>

**المعمارية وقاعدة العزل.** يعيش كود LucX بالكامل في حزم معزولة (`internal/awg/`، `internal/lucx/`)؛ وتُجرى التعديلات على ملفات upstream 3x-ui داخل علامات `// LUCX-HOOK` / `// END LUCX-HOOK` فقط، لذا يتحول كل إصدار upstream إلى نقل شبه تافه. راجع [AGENTS.md](../../AGENTS.md) — فيه خريطة المعمارية الكاملة وقواعد المشروع والمشكلات المعروفة وأنماط التنقيح.

**البناء من المصادر** (يتطلب Go 1.27+ وNode.js 24+ وgcc مع CGO لـ SQLite — يُبنى بالكامل على Linux فقط؛ على Windows يفشل حزمة CGO sqlite بلا gcc):

```bash
cd frontend && npm run build && cd ..
go build -o /tmp/x-ui .
# проверка перед push: bin/check-lucx.sh  (LUCX-HOOK + internal/awg|lucx)
```

**إجراء المزامنة مع upstream** (الأساس الحالي — upstream **v3.12.0**؛ ادمج tags/main من upstream، لا الإصدارات القديمة v3.5→v3.6):

```bash
git fetch origin --tags
git merge --no-commit --no-ff origin/main
# разрешение конфликтов блок за блоком (см. AGENTS.md правило 8) — никогда целиком --ours/--theirs
git grep -c "LUCX-HOOK"  # сравнить количество маркеров до/после — так видно потерянные блоки
go build ./... && go vet ./... && go test ./internal/awg/... ./internal/lucx/...
```

</details>

<!-- END LUCX-HOOK -->
