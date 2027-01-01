<!-- LUCX-HOOK: LucX-UI fork README — Streamlined FA README. Keep in sync with LICENSING.md and AGENTS.md. -->
# LucX-UI

> **پنل پیشرفته Xray** — AmneziaWG (کرنل + بومی، تا 3.1)، وارد کردن AWG موجود، سایدی‌کارهای تونل و sidecar outbounds (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy)، سایت استتار Cover + Gateway، Scanner Guard، اشتراک‌های Clash / Amnezia `vpn://` / Happ، geo بسته‌های RoscomVPN + Geo-Aggregator، مسیریابی Happ.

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
  <b>فارسی</b> |
  <a href="README.ar_EG.md">العربية</a> |
  <a href="README.zh_CN.md">中文</a> |
  <a href="README.es_ES.md">Español</a> |
  <a href="README.tr_TR.md">Türkçe</a>
</p>

> [!WARNING]
> **صرفاً برای استفاده شخصی، غیرتجاری، علمی، پژوهشی و آموزشی.** هرگونه استفاده تجاری — از جمله فروش مجدد VPN یا پنل‌های پولی — نیازمند کسب اجازه کتبی صریح تحت مجوز PolyForm Noncommercial 1.0.0 می‌باشد.

---

## ⚡ راه‌اندازی سریع

نصب تک‌خطی روی **لینوکس (Ubuntu / Debian / CentOS / AlmaLinux / Arch و غیره)**:

```bash
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

اگر GitHub در دسترس نیست — همان فایل‌ها را می‌توان از یاندکس (SourceCraft) گرفت. توکن و git لازم نیست: پنل، فایل‌های geo و اسکریپت‌ها در یک آرشیو دانلود می‌شوند:

```bash
mkdir -p /tmp/lucx-dist && curl -fsSL https://codeload.sourcecraft.tech/alexeylcp/lucx-ui/tarball/refs/heads/dist | tar -xz --strip-components=1 -C /tmp/lucx-dist && sudo bash /tmp/lucx-dist/install.sh --yandex
```

بعد از آن `x-ui update` به‌روزرسانی‌ها را از همان‌جا می‌گیرد (منبع در `/etc/x-ui/install-source` ثبت می‌شود).

<details>
<summary><b>🛠️ گزینه‌های نصب اضافی (Cloud-Init، داکر، PostgreSQL، متغیرهای محیطی)</b></summary>

### نصب خودکار (Cloud-Init)
```bash
XUI_NONINTERACTIVE=1 bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```
اطلاعات ورود در `/etc/x-ui/install-result.env` ذخیره می‌شود.

### داکر
ایمج‌ها روی هر تگ ریلیز بیلد می‌شوند (`ghcr.io/alexeylcp/lucx-ui`):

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

یا `docker compose up -d` — همان ایمج؛ `docker compose build` به‌صورت محلی بیلد می‌کند.

با PostgreSQL: `XUI_DB_*` را در `docker-compose.yml` از کامنت دربیاورید و اجرا کنید:

```bash
docker compose --profile postgres up -d
```

### متغیرهای محیطی اصلی (`/etc/default/x-ui`)
| متغیر | توضیح | مقدار پیش‌فرض |
| --- | --- | --- |
| `XUI_DB_TYPE` | موتور دیتابیس (`sqlite` یا `postgres`) | `sqlite` |
| `XUI_DB_DSN` | DSN برای PostgreSQL | — |
| `XUI_ENABLE_FAIL2BAN` | فعال‌سازی Fail2ban برای محدودیت اجباری IP | `true` |
| `XUI_LOG_LEVEL` | سطح لاگ (`debug`، `info`، `notice`، `warning`، `error`) | `info` |

</details>

---

## 🛡️ چرا LucX-UI؟

[3x-ui](https://github.com/MHSanaei/3x-ui) یک پنل چندپروتکلهٔ عالی با فرانت‌اند مدرن (React 19 + Ant Design 6) است. LucX-UI همهٔ قابلیت‌های 3x-ui را نگه می‌دارد و آنچه upstream کم دارد را اضافه می‌کند: **AmneziaWG کرنل** (در کنار `amneziawg` بومیِ upstream)، **وارد کردن AWG موجود**، **سایدی‌کارهای تونل** (NaiveProxy · olcRTC · qWDTT · CSQTT · MRTT · mieru · TrustTunnel · AnyTLS · AIVPN · MasterDNSVPN · OpenFlux · wgobfs · Telegram WEB proxy)، **سایت استتار Cover + Gateway** و **Scanner Guard**، **اشتراک‌های گسترش‌یافته** (Clash Meta AWG، Amnezia `vpn://`، Happ) و **بسته‌های RoscomVPN / Geo-Aggregator geo + پروفایل‌های Happ** (geodata browser از قبل در upstream هست — [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165)، v3.7.0):

<details>
<summary><b>مقایسه با 3x-ui</b></summary>

| ویژگی | 3x-ui | LucX-UI |
|---|:---:|:---:|
| ورودی AmneziaWG (سایدی‌کار کرنل از طریق `awg-quick`) | ✗ | ✓ |
| ورودی AmneziaWG بومی (`amneziawg`، فضای کاربری) | ✓ | ✓ |
| وارد کردن AWG موجود (awg-multi / toolza3 / Docker) | ✗ | ✓ |
| Kernel AWG بدون ماژول → amneziawg-go توکار | ✗ | ✓ |
| سرعت زنده کلاینت‌ها و ورودی‌های AWG در پنل | ✗ | ✓ |
| پنهان‌سازی AWG CPS (TLS / DNS / SIP / QUIC + اثرانگشت مرورگرها) | ✗ | ✓ |
| خروجی AWG — زنجیرهٔ VPN به سرورهای AWG بالادستی (`awgo-N`) | ✗ | ✓ |
| AWG3 / HeaderProtectionKey | ✗ | ✓ |
| AWG 3.1 (`RandomTrailers` / `DisableCookies`، ضد DPI) | ✗ | ✓ |
| پیش‌تنظیم‌های نسخه کانفیگ کلاینت (1.5 / 2 / 3 / 3.1) | ✗ | ✓ |
| عیب‌یابی AWG از پنل (مسیریابی / NAT / همتاها / دست‌دادن‌ها) | ✗ | ✓ |
| AWG در Clash Meta + اشتراک Amnezia `/awg/` (`.conf` / `vpn://`) | ✗ | ✓ |
| سایدی‌کار تونل NaiveProxy (Caddy + forward_proxy، تحت نظارت پنل) | ✗ | ✓ |
| اعتبارنامه‌های per-client NaiveProxy + `naive+https://` در اشتراک‌ها | ✗ | ✓ |
| NaiveProxy → مسیریابی Xray (پل SOCKS loopback، اختیاری) | ✗ | ✓ |
| سایدی‌کار تونل olcRTC (WebRTC از طریق اتاق‌های meet، تحت نظارت) | ✗ | ✓ |
| سایدی‌کار تونل qWDTT (WireGuard روی VK TURN، تحت نظارت) | ✗ | ✓ |
| سایدی‌کار تونل CSQTT (TURN/RTP، تحت نظارت؛ نه qWDTT) | ✗ | ✓ |
| سایدی‌کار تونل MRTT (TCP-over-WebRTC از طریق VK Teams/MAX، تحت نظارت) | ✗ | ✓ |
| سایدی‌کار تونل MasterDNSVPN (تونل DNS از طریق دامنهٔ delegation-شده) | ✗ | ✓ |
| سایدی‌کار تونل OpenFlux (l4-exit، URL-کانال‌های یاندکس / Mail.ru / Cups) | ✗ | ✓ |
| wgosocks — خروجی SOCKS5 روی موتور wgobfs (`phobos://`، ورود/رمز) | ✗ | ✓ |
| پنهان‌سازی WireGuard کرنل (wgobfs: MEDIA / TLS / AUTO / NONE) | ✗ | ✓ |
| سایت استتار Cover (:80/:443، Behind cover، صفحهٔ ورود) + Gateway SNI-mux | ✗ | ✓ |
| Scanner Guard — مسدودسازی ساب‌نت‌های اسکنر RKN (ipset / nftables، به‌روزرسانی خودکار) | ✗ | ✓ |
| سایدی‌کار تونل AIVPN (VPN ضد-DPI روی UDP، ماسک‌های QUIC/STUN، کلیدهای `aivpn://`) | ✗ | ✓ |
| سایدی‌کار تونل mieru (`mita`، ترافیک per-client، تحت نظارت) | ✗ | ✓ |
| سایدی‌کار تونل AnyTLS (anytls-go، پروکسی TLS) | ✗ | ✓ |
| سایدی‌کار TrustTunnel (پروتکل AdGuard VPN، شبیه HTTPS، تحت نظارت) | ✗ | ✓ |
| Sidecar outbounds (کلاینت Naive / mieru / TrustTunnel → SOCKS، مسیریابی و استخرها) | ✗ | ✓ |
| Geodata browser — انتخاب دسته‌های geosite/geoip از پنل | ✓ | ✓ |
| بستهٔ geo RoscomVPN (`geoip/geosite_ROSCOM.dat`، لیست‌های RKN) | ✗ | ✓ |
| بستهٔ geo Geo-Aggregator (`geoip/geosite_GA.dat`، تلفیق بلاک‌لیست‌های RU) | ✗ | ✓ |
| پروفایل‌های مسیریابی Happ (RoscomVPN deeplink + سفارشی) | ✗ | ✓ |
| لینک‌های خروجی Smart Cluster (تولیدکنندهٔ کانفیگ outbound از inbound) | ✗ | ✓ |
| فرانت‌اند React 19 + AntD 6 + Vite 8 + Zod 4 | ✓ | ✓ (به ارث رسیده) |
| تمام پروتکل‌های Xray (VLESS / VMess / Trojan / Shadowsocks / ...) | ✓ | ✓ |
| ورودی پروکسی وب تلگرام (`tproxy`، t.me/webproxy) | ✗ | ✓ |
| همگام‌سازی بدون اصطکاک upstream (ایزوله‌سازی LUCX-HOOK) | — | ✓ |

</details>

یک سایدی‌کار کرنل (مانند `mtg` در MTProto ِ 3x-ui) به این معناست که AWG به‌عنوان یک رابط کرنل واقعی اجرا می‌شود — نه یک shim فضای کاربری — در نتیجه Xray ترافیک رمزگشاشده را از طریق TUN ورودیِ خود عبور می‌دهد و قدرت کامل مسیریابی، شنود و قوانین دامنهٔ Xray را روی ترافیک AWG در اختیار شما قرار می‌دهد. اگر بیلد ماژول ممکن نشد، همان inboundِ LucXیِ `awg` روی amneziawg-go توکار بالا می‌آید. پروتکل بومیِ upstream یعنی `amneziawg` هم در پنل کنار آن می‌ماند.

---

## 🌟 درباره LucX-UI

**LucX-UI** فورک ارتقایافتهٔ [3x-ui](https://github.com/MHSanaei/3x-ui) است (الان با upstream **v3.12.0** همگام است). فراتر از پروتکل‌های استوک Xray: **AmneziaWG** در دو حالت — سایدی‌کار کرنل `awg` (همان ایدهٔ MTProto/`mtg`) و `amneziawg` بومیِ upstream — تا **AWG 3.1**؛ **وارد کردن** awg-multi / toolza3 / Docker / AmneziaVPN؛ **سایدی‌کارهای تونل تحت نظارت پنل** (NaiveProxy، olcRTC، qWDTT، CSQTT، MRTT، mieru، TrustTunnel، AnyTLS، AIVPN، MasterDNSVPN، OpenFlux، wgobfs/wgosocks)؛ **سایت استتار Cover + Gateway SNI-mux** و **Scanner Guard**؛ **اشتراک‌های گسترش‌یافته** (Clash Meta AWG، Amnezia `/awg/` + `vpn://`، مسیریابی Happ)؛ **پروکسی وب تلگرام** (`tproxy`) و **بسته‌های RoscomVPN / Geo-Aggregator geo** (مرورگر دسته‌ها از v3.7.0 مشترک با upstream است). سازگاری ۱۰۰٪ با upstream از طریق ایزوله‌سازی سخت‌گیرانهٔ `LUCX-HOOK` تضمین می‌شود.

<details>
<summary><b>🛡️ ویژگی‌های AmneziaWG (AWG)</b></summary>

- **ورودی‌ها و خروجی‌های AWG** — سایدی‌کار کرنل (`awg-quick`)، شماره‌گیری حالت کلاینت به سرورهای AWG بالادستی (`awgo-{id}`)، حلقه همگام‌سازی اتوماتیک ۱۰ ثانیه‌ای، و سازنده ماژول کرنل DKMS.
- **دو موتور** — هم `AmneziaWG (کرنل)` (`awg-quick`، اگر ماژول نصب باشد) و هم `amneziawg` بومیِ upstream در پنل در دسترس‌اند. بدون ماژول، inboundهای LucXیِ `awg` روی amneziawg-go توکار (SOCKS به Xray) اجرا می‌شوند؛ با ماژول از طریق کرنل می‌روند، بدون تغییر تنظیمات.
- **وارد کردن AWG موجود** — در Inbounds بنر ایمپورت ظاهر می‌شود: awg-multi / toolza3 / Docker Amnezia / AmneziaVPN. کلیدها، IP، پورت و پنهان‌سازی همان‌طور منتقل می‌شوند؛ اینترفیس کرنل درجا عوض‌نام می‌شود و دست‌دادن قطع نمی‌شود.
- **سرعت زنده** — ستون‌های سرعت کلاینت‌ها و ورودی‌های AWG در صفحات Clients / Inbounds (آمار Xray ترافیک AWG را نمی‌بیند).
- **پنهان‌سازی پیشرفته** — پریست‌های Lite / Standard / Pro / Premium / Minecraft (Jc/Jmin/Jmax/S1–S4/H1–H4؛ در Premium اندازه‌های TLS 1.3 handshake + HPK هم هست؛ در Minecraft اندازه‌های RakNet + کامل I1–I5)، شبیه‌سازی پکت‌های CPS (TLS، DNS، SIP، QUIC) و اثرانگشت TLS مرورگرها (Chrome، Firefox، Safari).
- **AWG3 / HeaderProtectionKey** — حفاظت هدر AmneziaWG 3 با کلیدهای ۳۲ بایتیِ اتوماتیک؛ سقف نسخهٔ پروتکل تعیین‌شده روی سرور مشخص می‌کند کدام ویژگی‌ها در کانفیگ‌های کلاینت نوشته می‌شوند.
- **AWG 3.1** — `RandomTrailers` (دم بستهٔ تصادفی، دسته‌بندی DPI بر اساس اندازه را می‌شکند) و `DisableCookies`؛ ماژول کرنل و ابزارها هنگام به‌روزرسانی پنل به‌طور خودکار به v3.1 ارتقا می‌یابند.
- **پیش‌تنظیم‌های نسخه کلاینت** — تولید کانفیگ‌های کلاینت AWG 1.5 / 2 / 3 / 3.1 از یک inbound واحد: فرمتی که اپ کلاینت شما می‌فهمد را انتخاب کنید.
- **استخراج امضای زنده** — پارامترهای پنهان‌سازی I1–I5 از دست‌دادن‌های واقعی QUIC با دامنه‌های فرانت جمع می‌شوند.
- **مسیریابی و عیب‌یابی** — دو حالت مسیریابی (Kernel NAT و Route through Xray با مسیریابی سیاستی و شنود) به‌علاوهٔ عیب‌یابی AWG با یک کلیک از پنل.

</details>

<details>
<summary><b>🚇 سایدی‌کارهای تونل (NaiveProxy، olcRTC، qWDTT، CSQTT، MRTT، mieru، TrustTunnel، AnyTLS، AIVPN، MasterDNSVPN، OpenFlux، wgobfs، پروکسی وب تلگرام)</b></summary>

- **NaiveProxy** — Caddy با افزونهٔ `forward_proxy` (فورک [klzgrad](https://github.com/klzgrad/forwardproxy)، padding مربوط به HTTP/2 و HTTP/3) به‌عنوان سایدی‌کار تحت نظارت پنل اجرا می‌شود: پنل خودش Caddyfile را رندر می‌کند، start/stop/restart با ری‌استارت اتوماتیک بعد از کرش و پروب سلامت سه‌سطحی (process → TCP → TLS) را مدیریت می‌کند.
- **اعتبارنامه‌های per-client** — هر کلاینت فعال پنل به‌طور اتوماتیک یک جفت شخصی `basic_auth` می‌گیرد (از راز پنل مشتق می‌شود و هیچ‌جا ذخیره نمی‌شود)؛ اگر کلاینت غیرفعال شود، در reconcile بعدی اعتبارنامه ابطال می‌شود.
- **اشتراک‌ها** — در اشتراک هر کلاینت، کنار Xray/AWG، لینک شخصی `naive+https://` او هم هست (فرمت استاندارد NekoBox / husi / Exclave)؛ در پنل کد QR و تولیدکنندهٔ رمز قوی وجود دارد.
- **UX پنل** — Auto TLS (Let's Encrypt) یا cert/key خودتان، حالت raw Caddyfile با اعتبارسنجی `caddy adapt`، پیش‌نمایش Caddyfile، لاگ‌های فرایند، آپلود/دانلود باینری.
- **مسیر از طریق Xray (اختیاری)** — Caddy می‌تواند مقاصد را از طریق پل SOCKS loopback پنهان شماره‌گیری کند (`upstream socks5://127.0.0.1:…` در forward_proxy بومی، بدون پچ باینری) با برچسب `lucx-tunnel-naive`: ترافیک NaiveProxy مسیریابی / شنود / قوانین دامنهٔ کامل Xray را می‌گیرد (مانند MTProto). پیش‌فرض egress مستقیم است.
- **olcRTC** — تونل TCP-over-WebRTC از طریق اتاق ویدئوکال قانونی ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — فورک پشتیبانی‌شدهٔ [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc) آرشیوشده، Apache-2.0): Jitsi / یاندکس تلوموست / WB Stream. پورت عمومی روی VPS لازم نیست — باینری مثل یک شرکت‌کنندهٔ خاموش معمولی وارد اتاق می‌شود. پنل server YAML را رندر می‌کند، فرایند را زیر نظر دارد و URI قابل‌کپی `olcrtc://` برای کلاینت‌های [Ghostlane](https://github.com/ghostlane-project/ghostlane) / owenclave / olcbox می‌دهد.
- **qWDTT** — WireGuard از طریق TURN-ریلی‌های VK Calls ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)، سرور GPL-3.0). روت لازم است (TUN + NAT). پنل فرایند را زیر نظر دارد و `qwdtt://` / `wdtt://` و اشتراک JSON برای کلاینت اندروید می‌دهد. اپراتور خودش VK call hashهای زنده را منتقل می‌کند.
- **CSQTT** — تونل TURN/RTP ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)، PolyForm NC). با qWDTT سازگار نیست (روی یک هوزت با هم بالا نمی‌آیند). یک رمز = یک دستگاه. لینک اشتراک `csqtt://…` — از core 2.5.0 با AES-256-GCM رمز می‌شود (رمز داخلش است، به‌صورت متن باز منتقل نمی‌شود). پنل وب CSQTT (اعضا، آمار) را می‌توان پشت سایت برد: مسیر، ورود و رمز خودش (`webUser` / `webPass` / `webPath`)؛ پورت بیرونی 46002 در این حالت با فایروال بسته می‌شود. کلاینت‌ها: APK اندروید CSQTT، iOS [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) در حالت CSQTT. مجوز تجاری LucX شامل CSQTT نمی‌شود.
- **mieru** — پروکسی مقاوم در برابر سانسور روی پروتکلی اختصاصی به‌جای TLS ([enfein/mieru](https://github.com/enfein/mieru) `mita`، GPL-3.0). چندکاربره: هر کلاینت پنل اعتبارنامه‌های HMAC خودش، شمارندهٔ ترافیک جدا و وضعیت آنلاین مستقل دارد، لینک اشتراک `mierus://`. کلاینت‌ها: mieru CLI، mihomo، Clash Verge Rev، husi، Exclave.
- **TrustTunnel** — پروتکل AdGuard VPN ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)، Apache-2.0): ترافیک از HTTPS معمولی قابل تشخیص نیست (HTTP/1.1 + HTTP/2 + QUIC). از گواهی ACME پنل استفاده می‌کند (نیاز به دامنه با گواهی صادرشده) و برای کلاینت‌های Flutter / CLI لینک `tt://?` می‌دهد.
- **سایدی‌کار AnyTLS** — [anytls/anytls-go](https://github.com/anytls/anytls-go) `anytls-server` با اورلی گواهی LucX: پروکسی TLS که TLS-handshake بیرونی را می‌شکند تا فینگرپرینت TLS-in-TLS پنهان شود. گواهی‌ها: ACME پنل (`webCertFile`/`webKeyFile`) یا certFile/keyFile خودتان (بدون گواهی یا اگر SNI در SAN نباشد، inbound ذخیره نمی‌شود). یک رمز مشترک برای کل inbound؛ اشتراک `anytls://pass@host:port/?sni=…`. کلاینت‌ها: sing-box، mihomo، Shadowrocket، Stash، Loon.
- **پروکسی وب تلگرام (`tproxy`)** — سایدی‌کار `tproxy-server` + MTProxy رسمی + Caddy TLS reverse_proxy روی `hostname:443`؛ به کلاینت `t.me/webproxy` داده می‌شود. بک‌اند به انتخاب: `tproxy-server` کلاسیک + MTProxy یا **MTProto Zig** جدید (ریلی HTTPS/WebSocket). مسیر «از طریق Xray» فعلاً **پارک** شده (MTProxy مستقیم می‌رود؛ ن.ک. lucx.211).
- **MRTT** — تونل TCP-over-WebRTC از طریق ریلی‌های تماس VK Teams / MAX ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)، GPL-3.0). چندکاربره: هر کلاینت فعال پنل رمز مشتق‌شده و لینک `mrtt://` خودش را دارد. روت لازم است (TUN + فایروال تحت مدیریت پنل).
- **MasterDNSVPN** — تونل DNS ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)): رکورد NS دامنهٔ delegation-شده به همین هوزت اشاره می‌کند و کوئری‌های DNS ترافیک را حمل می‌کنند. QR/اشتراک TOML کلاینت را به‌صورت base64 می‌دهد — طبق راهنمای کلاینت MasterDnsVPN بازش کنید.
- **OpenFlux** — l4-exit ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)، GPL-3.0): یک لینک = یک کلاینت فعال؛ هر کاربر جدید = inbound جدید با پورت و URL-کانال خودش. حالت مستقیم از پورت inbound استفاده می‌کند؛ به‌اختیار می‌توان URL-کانال‌های یاندکس / Mail.ru / Cups را هم اضافه کرد.
- **wgosocks (موتور wgobfs)** — خروجی SOCKS5 روی موتور پنهان‌ساز ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`، GPL-3.0، فورک [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator)): اپ‌ها با کلاینت-پنهان‌سازِ محلی به زبان SOCKS5 حرف می‌زنند و ترافیک از همین سرور بیرون می‌رود. کلاینت لینک `phobos://` با ورود/رمز می‌گیرد؛ ماسک MEDIA (RTP) / TLS / AUTO / NONE (فقط XOR). همان موتور پریست‌های پنهان‌سازی را به inbound «kernel-WireGuard» (`wgo`) هم اضافه می‌کند.
- **AIVPN** — VPN ضد-DPI روی UDP ([infosave2007/aivpn](https://github.com/infosave2007/aivpn)، MIT): پکت‌ها به شکل STUN / QUIC v1 (HTTP/3 CONNECT-UDP) / ICE-مدیای Zoom، تلوموست، تماس‌های تلگرام و WhatsApp ماسک می‌شوند؛ رتشت PFS توکار است. روت لازم است — TUN و NAT را کرنل خودش می‌گذارد. پنل `server.json` را رندر می‌کند، فرایند را زیر نظر دارد و کلیدهای `aivpn://` را از طریق management API می‌دهد (کلیدها را کرنل مینت می‌کند، پنل چیزی تولید نمی‌کند). کلاینت‌ها: اپ‌های رسمی AIVPN (اندروید / ویندوز / iOS). یک inbound روی هر هوزت.
- **Sidecar outbounds** — حالت کلاینت Naive / mieru / TrustTunnel: لینک اشتراک را وارد کنید (`naive+https://` / `mierus://` / `tt://`)، تگ در قوانین مسیریابی و استخرهای balancer ظاهر می‌شود (مثل AWG outbound). غیرفعال‌کردن یعنی ترافیک به blackhole می‌رود نه `direct` — چیزی نشت نمی‌کند. باینری‌های کلاینت در tar.gz هستند.

</details>

<details>
<summary><b>🛡️ ماسک‌سازی و حفاظت (Cover، Gateway، Scanner Guard)</b></summary>

- **Cover (سایت استتار)** — سایت استتار روی :80/:443 زیر گواهی TLS پنل. NaiveProxy و پروکسی وب تلگرام «پشت کاور» پنهان می‌شوند (Behind cover)؛ مسیرهای path به inboundهای loopback Xray ختم می‌شوند (WS/HTTPUpgrade — HTTP/1.1، XHTTP/gRPC — HTTP/2)؛ حالت «صفحهٔ ورود» به هر آدرسی فرمی با خطا جواب می‌دهد — ورود ممکن نیست و سایت زنده به نظر می‌رسد.
- **Gateway (SNI-mux)** — مالتی‌پلکسر اختیاری SNI روی TCP 443 (nginx `ssl_preread`): چند سرویس HTTPS روی یک پورت بدون تداخل نام. با دکمه‌ای در صفحهٔ Masking فعال می‌شود و هنگام نصب/به‌روزرسانی به inboundهای موجود دست نمی‌زند.
- **Scanner Guard** — اتصالات ورودی از ساب‌نت‌های شناخته‌شدهٔ اسکنرهای RKN/دولتی را از طریق ipset + iptables یا nftables بومی مسدود می‌کند (یک قاعدهٔ DROP برای هر خانوادهٔ آدرس). لیست‌ها خودکار به‌روز می‌شوند و کلاینت‌های پنل دست‌نخورده می‌مانند؛ در پنل: وضعیت، شمارندهٔ دراپ‌ها و بازنصب خودکار قواعد.

</details>

<details>
<summary><b>📦 اشتراک‌ها، geodata و مسیریابی کلاینت</b></summary>

- **اشتراک Amnezia** — endpoint جداگانهٔ `/awg/{subId}` فایل خالص AmneziaWG `.conf` (یا `?format=vpn` → بدنهٔ `vpn://…`) را برای AmneziaVPN / Happ می‌دهد؛ لینک‌ها کنار Clash / JSON / base64 در پنل و ربات تلگرام ظاهر می‌شوند.
- **AWG در Clash Meta** — اشتراک پیرهای AmneziaWG را از طریق `amnezia-wg-option` می‌دهد، به‌طوری که Clash Meta همراه VLESS/Trojan آن‌ها را هم می‌پذیرد.
- **Geodata browser** — هر `geoip*.dat` / `geosite*.dat` را مستقیم از UI مسیریابی باز کنید: جستجوی دسته‌ها، multi-select به قاعده (در upstream از [PR #6165](https://github.com/MHSanaei/3x-ui/pull/6165) / v3.7.0، اثر [STRENCH0](https://github.com/STRENCH0)).
- **بستهٔ geo RoscomVPN** — `geoip_ROSCOM.dat` / `geosite_ROSCOM.dat` تازه ([hydraponique/roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip)، [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)): لیست‌های RKN (`category-geoblock-ru`، `category-ru`، ads، YouTube / Telegram / Steam و …). به‌روزرسانی: پنل Version → Geofiles یا منوی `x-ui`.
- **بستهٔ geo Geo-Aggregator** — `geoip_GA.dat` / `geosite_GA.dat` ([Ground-Zerro/Geo-Aggregator](https://github.com/Ground-Zerro/Geo-Aggregator)): تلفیق بلاک‌لیست‌های RU، ۱۹ دسته (شامل youtube/telegram/steam + `itDog-russia-inside`)، ایندکس دسته‌ها در `db/catalog.json`. نام‌های جدا هستند و کاستوم‌های بقیه را بازنویسی نمی‌کنند.
- **پروفایل‌های Happ** — Settings → Happ: انتخاب منبع مسیریابی — deeplinkهای توکار RoscomVPN (Default / JsonSub / Whitelist) یا free-text خودتان (بر پایهٔ [hydraponique/roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing)).

</details>

<details>
<summary><b>🚀 ویژگی‌های اصلی 3x-ui</b></summary>

- **پروتکل‌ها:** VLESS، VMess، Trojan، Shadowsocks، WireGuard، Hysteria2، TUIC، MTProto، HTTP، SOCKS، TUN.
- **انتقال و امنیت:** REALITY، TLS، XTLS، gRPC، WebSocket، XHTTP، Fallbacks.
- **مدیریت:** سهمیه ترافیک، محدودیت IP (Fail2ban)، وضعیت آنلاین، اشتراک‌ها، ربات تلگرام، REST API، چند نود، SQLite / PostgreSQL.

</details>

<details>
<summary><b>📸 تصاویر محیط پنل</b></summary>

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

## 🔄 مهاجرت از 3x-ui و AWG موجود

LucX-UI همان اسکیمای دیتابیس Xray-core / SQLite (یا PostgreSQL) را با 3x-ui به اشتراک می‌گذارد و جداول AWG در اولین اجرا به‌صورت اتوماتیک ساخته می‌شوند. برای نصب روی یک راه‌اندازی موجود 3x-ui، ابتدا از دیتابیس پشتیبان بگیرید و سپس دستور نصب استاندارد را اجرا کنید:

```bash
cp /etc/x-ui/x-ui.db /etc/x-ui/x-ui.db.bak
bash <(curl -fL https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/install.sh)
```

نصب‌کننده ماژول کرنل AWG را به‌طور اتوماتیک بیلد می‌کند (`bin/install-awg-module.sh`، DKMS). پس از نصب برای دیدن نسخهٔ ماژول `x-ui` را در کنسول اجرا کنید و ورودی‌های AWG را از پنل اضافه کنید.

**پس از نصب:** نقاط پایانی اشتراک (`/sub/`، `/json/`، `/clash/`، `/awg/`) روی **پورتی جداگانه** (پیش‌فرض **2096**) گوش می‌دهند، نه پورت پنل — reverse proxy باید آن را هم پروکسی کند. فایل‌های geo سفارشی را زیر **نام جداگانه** نگه دارید — نام‌های استوک (`geoip.dat` / `geosite.dat` و `_IR` / `_RU` / `_ROSCOM`) هنگام به‌روزرسانی geofile بازنویسی می‌شوند.

<details>
<summary><b>کلیدهای AWG در پنل</b></summary>

صفحهٔ جداگانه‌ای به نام «کلیدها» در پنل نیست — کلید یعنی کلاینتِ یک inbound آمیزیاWG:

1. **Inbounds → Add inbound**، پروتکل **AmneziaWG (کرنل)** (یا `amneziawg` بومی).
2. **Clients → Add client**، متصل به همان inbound.
3. QR / دانلود `.conf` / اشتراک `/awg/{subId}`.

به‌طور پیش‌فرض inbound ساب‌نت `/24` می‌گیرد — تا حدود ۲۵۳ کلاینت.

</details>

<details>
<summary><b>از AWG موجود روی میزبان</b></summary>

اگر روی سرور از قبل **awg-multi**، **toolza3** یا **Docker Amnezia** در حال اجراست، پنل اینترفیس‌های خارجی `awg0`/`awg1` را **دست نمی‌زند**. در صفحهٔ Inbounds بنر **«وارد کردن AWG موجود»** ظاهر می‌شود: پیش‌نمایش همتاها → یک inbound برای هر اینترفیس. کلیدها / IP / پورت / پنهان‌سازی همان‌طور کپی می‌شوند. اینترفیس کرنل درجا عوض‌نام می‌شود (`awg{id}`) و دست‌دادن قطع نمی‌شود. Userspace/Docker: مدیر قدیمی را متوقف کنید — کلاینت‌ها یک‌بار دوباره وصل می‌شوند.

بدون ماژول کرنل، inboundهای LucXیِ `awg` همچنان روی amneziawg-go توکار بالا می‌آیند. پروتکل بومیِ upstream یعنی `amneziawg` در پنل کنار آن در دسترس است.

</details>

---

## 🧿 نصب روی Keenetic (Entware)

پنل را می‌توان مستقیم روی **Keenetic / Netcraze** با Entware نصب کرد — Xray، سایدی‌کارهای تونل، اشتراک‌ها و AWG کار می‌کنند. ماژول کرنل AWG در این حالت **بیلد نمی‌شود** (فرم‌ور Keenetic بسته است و هدرهای کرنل وجود ندارد): inboundهای LucXیِ `awg` روی amneziawg-go توکار بالا می‌آیند. پریست‌های Phobos/wgobfs روی WireGuard کرنلیِ خود فرم‌ور (KeeneticOS 4.1+) کار می‌کنند و `wgosocks` اصلاً بدون کرنل. فقط **مدل‌های aarch64 / ۶۴ بیتی** (mips و armv7 پشتیبانی نمی‌شوند — ریلیزهای LucX برای amd64/arm64 بیلد می‌شوند).

```bash
opkg update && opkg install curl bash
curl -O https://raw.githubusercontent.com/AlexeyLCP/lucx-ui/main/bin/lucx-keenetic.sh
bash lucx-keenetic.sh install
```

این رپر از اسکریپت [x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) (نویسنده [tommilevs](https://gitlab.com/tommilevs)، GPL-3.0) اقتباس شده — از او ممنونیم. مدیریت: `/opt/bin/x-ui` (نه اسکریپت لینوکسی داخل آرشیو). جزئیات در [مانوئل](../../docs/content/docs/en/guide/install-keenetic.mdx). روی روتر `install-awg` اجرا نکنید و رپر را با `x-ui.sh` آپستریم جایگزین نکنید؛ به‌روزرسانی از طریق `bash lucx-keenetic.sh update`.

---

## 📜 مجوز و شرایط

این پروژه برای کد خودش تحت **دو مجوز** منتشر می‌شود و باینری/داده‌های شخص ثالث تحت شرایط upstream خودشان توزیع می‌شوند (جدول کامل در [LICENSING.md](../LICENSING.md)):

<details>
<summary><b>جدول مجوزها</b></summary>

| بخش | مجوز |
|---|---|
| سورس اصلی 3x-ui | **GPL-3.0** |
| مولفه‌های LucX-UI (`internal/awg/`، `internal/lucx/`، صفحات LucX فرانت‌اند) | **PolyForm Noncommercial 1.0.0** |
| `bin/caddy-naive-*` (Caddy) | **Apache-2.0** |
| پلاگین `forward_proxy` ([klzgrad](https://github.com/klzgrad/forwardproxy)) | **MIT** |
| NaiveProxy / `bin/naive-client-*` ([klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy)) | **BSD-3-Clause** |
| `bin/olcrtc-*` ([ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) — فورک openlibrecommunity) | **Apache-2.0** |
| `bin/qwdtt-*` ([SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android)) | **GPL-3.0** |
| `bin/csqtt-*` ([amurcanov/csqtt](https://github.com/amurcanov/csqtt)) | **PolyForm Noncommercial 1.0.0** (amurcanov؛ گرانت LucX آن را پوشش نمی‌دهد) |
| `bin/mrtt-*` ([ttrroyy/MRTT](https://github.com/ttrroyy/MRTT)) | **GPL-3.0** |
| `bin/openflux-*` ([p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux)) | **GPL-3.0** |
| `bin/masterdns-*` ([masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN)) | خانوادهٔ MIT (ن.ک. مخزن) |
| `bin/wgobfs-*` ([Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) `src/phobos-obfuscator`) | **GPL-3.0** (باینری خارجی) |
| `bin/nginx-*` (Gateway، `ssl_preread`) | **BSD-2-Clause** |
| `bin/mieru-*` (`mita`، [enfein/mieru](https://github.com/enfein/mieru)) | **GPL-3.0** |
| `bin/trusttunnel-*` ([TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel)) | **Apache-2.0** |
| `bin/anytls-*` ([anytls/anytls-go](https://github.com/anytls/anytls-go)) | مجوز صریحی در upstream نیست (ن.ک. LICENSING.md) |
| `bin/aivpn-*` ([infosave2007/aivpn](https://github.com/infosave2007/aivpn)) | **MIT** |
| ماژول و ابزارهای AmneziaWG ([amnezia-vpn](https://github.com/amnezia-vpn)) | **GPL-2.0** (ماژول؛ روی میزبان نصب می‌شود) |
| فایل‌های geo `.dat` آماده (Loyalsoldier / IR / RU / ROSCOM) | شرایط هر دیتاست (ن.ک. LICENSING.md) |

باینری‌های تونل **فرایند فرزند** هستند — پنل آن‌ها را استاتیک لینک نمی‌کند. GPL مربوط به qWDTT فقط شامل همان باینری و سورس‌هایش است، نه کد PolyFormِ LucX. CSQTT — PolyForm NC از دیگران: بازتوزیع همراه LICENSE خودشان؛ مجوز تجاری LucX آن را پوشش نمی‌دهد.

</details>

---

## 🤝 قدردانی و اعتبارها

LucX-UI بر بستر پروژه‌های open-source متعدد و زحمت افراد زیادی ساخته شده است. از همه ممنونیم.

<details>
<summary><b>تست‌کنندگان و مشارکت‌کنندگان</b></summary>

- **VladufQa**، **Kirill Rudenko** ([PR #13](https://github.com/AlexeyLCP/lucx-ui/pull/13) — AWG `routeThroughXray`)، **302ba (Alex)** ([PR #24](https://github.com/AlexeyLCP/lucx-ui/pull/24))، **Aleksandr SacredX**، **alireza0**، تیم **[3x-ui](https://github.com/MHSanaei/3x-ui)** ([MHSanaei](https://github.com/MHSanaei) و مشارکت‌کنندگان).

</details>

<details>
<summary><b>حامیان مالی (Boosty، بر اساس سطح)</b></summary>

همین لیست در صفحهٔ «حامیان» خود پنل (`/panel/sponsors`) هم نشان داده می‌شود.

- **Handshake**: **VladufQa**, **пётр смолин**
- **Pong**: **Сила Растений**, **Mr. Zaic**
- **Ping**: **Камслат Глорихо**, **Михаил Ляшенко**
- مشترکان: **Игорь**, **Aleksandr S.**

</details>

<details>
<summary><b>PRهای upstream که پورت کردیم</b></summary>

- **[STRENCH0](https://github.com/STRENCH0)** — [MHSanaei/3x-ui#6165](https://github.com/MHSanaei/3x-ui/pull/6165) *feat(xray): browse geosite/geoip categories from routing rules* (geodata browser).

</details>

<details>
<summary><b>پروژه‌ها و الهام</b></summary>

| پروژه | چه چیزی استفاده می‌کنیم | مجوز |
|---|---|---|
| [MHSanaei/3x-ui](https://github.com/MHSanaei/3x-ui) | پنل پایه | GPL-3.0 |
| [amnezia-vpn](https://github.com/amnezia-vpn) — kernel module & tools | پروتکل AmneziaWG / AWG3 | GPL-2.0 (ماژول) |
| [klzgrad/naiveproxy](https://github.com/klzgrad/naiveproxy) | پروتکل / کلاینت مرجع NaiveProxy | BSD-3-Clause |
| [klzgrad/forwardproxy](https://github.com/klzgrad/forwardproxy) + Caddy | باینری سایدی‌کار NaiveProxy | MIT + Apache-2.0 |
| [ghostlane-project/olcrtc](https://github.com/ghostlane-project/olcrtc) (فورک [openlibrecommunity/olcrtc](https://github.com/openlibrecommunity/olcrtc)) | هستهٔ olcRTC | Apache-2.0 |
| [ClusterM/wg-obfuscator](https://github.com/ClusterM/wg-obfuscator) | هستهٔ پنهان‌سازی WireGuard (STUN/AUTO/NONE) | GPL-3.0 |
| [Ground-Zerro/Phobos](https://github.com/Ground-Zerro/Phobos) — `src/phobos-obfuscator` | موتور wgobfs: پریست‌های پنهان‌سازی kernel-WireGuard (`wgo`) و wgosocks (mode=socks5، ماسک MEDIA/TLS، socks5-users)، فرمت `phobos://` | GPL-3.0 (هسته)، AGPL-3.0 (پنل خودشان — استفاده نمی‌شود) |
| [ttrroyy/MRTT](https://github.com/ttrroyy/MRTT) | سرور MRTT | GPL-3.0 |
| [p1neappleXpress/OpenFlux](https://github.com/p1neappleXpress/OpenFlux) | سرور OpenFlux (l4-exit) | GPL-3.0 |
| [masterking32/MasterDnsVPN](https://github.com/masterking32/MasterDnsVPN) | سرور MasterDNSVPN (تونل DNS) | خانوادهٔ MIT |
| [nginx](https://nginx.org/) | Gateway SNI-mux (`ssl_preread`) | BSD-2-Clause |
| [SpaceNeuroX/proxy-turn-vk-android](https://github.com/SpaceNeuroX/proxy-turn-vk-android) | سرور qWDTT | GPL-3.0 |
| [amurcanov/csqtt](https://github.com/amurcanov/csqtt) | سرور CSQTT | PolyForm NC |
| [anton48/vk-turn-proxy-ios](https://github.com/anton48/vk-turn-proxy-ios) | کلاینت iOS کل CSQTT | GPL-3.0 |
| [enfein/mieru](https://github.com/enfein/mieru) | سرور mieru `mita` | GPL-3.0 |
| [TrustTunnel/TrustTunnel](https://github.com/TrustTunnel/TrustTunnel) | اندپوینت TrustTunnel | Apache-2.0 |
| [anytls/anytls-go](https://github.com/anytls/anytls-go) | سرور AnyTLS | مجوز صریحی نیست |
| [elector1337/3x-ui-naive](https://github.com/elector1337/3x-ui-naive) | مرجع یکپارچه‌سازی Caddyfile | — |
| [Bebrik2283555/Ex3-ui](https://github.com/Bebrik2283555/Ex3-ui) | ایدهٔ سایدی‌کارهای تونل در پنل (qWDTT / olcRTC) | — |
| [hydraponique/3x-ui](https://github.com/hydraponique/3x-ui)، [roscomvpn-geoip](https://github.com/hydraponique/roscomvpn-geoip)، [roscomvpn-geosite](https://github.com/hydraponique/roscomvpn-geosite)، [roscomvpn-routing](https://github.com/hydraponique/roscomvpn-routing) | بستهٔ RoscomVPN geo + پروفایل‌های Happ | Upstream |
| [Loyalsoldier/v2ray-rules-dat](https://github.com/Loyalsoldier/v2ray-rules-dat)، [chocolate4u/Iran-v2ray-rules](https://github.com/chocolate4u/Iran-v2ray-rules)، [runetfreedom/russia-v2ray-rules-dat](https://github.com/runetfreedom/russia-v2ray-rules-dat) | geoip/geosite آماده | Upstream |
| [pumbaX/awg-multi-script](https://github.com/pumbaX/awg-multi-script)، [hoaxisr/awg-manager](https://github.com/hoaxisr/awg-manager) | الهام برای عملیات AWG | — |
| [own-open-source/x-ui-keenetic](https://gitlab.com/own-open-source/x-ui-keenetic) ([tommilevs](https://gitlab.com/tommilevs)) | رپر Entware — اساس `bin/lucx-keenetic.sh` (Keenetic) | GPL-3.0 |
| [phenomenonRT](https://github.com/phenomenonRT)، [تولیدکنندهٔ شبیه‌سازی phenomenonrt.github.io/generatorM](https://phenomenonrt.github.io/generatorM/) | پریست AWG برای Minecraft Bedrock (RakNet): پروفایل‌های `minecraft` CPS | — |
| [bogdanfinn/tls-client](https://github.com/bogdanfinn/tls-client)، [refraction-networking/utls](https://github.com/refraction-networking/utls) | مرجع اثرانگشت‌های TLS برای CPS | — |

</details>

---

## ☕ حمایت از پروژه

LucX-UI برای استفادهٔ شخصی رایگان است. **پسندیدید؟ به مخزن ⭐ بدهید**: این کار به پیدا شدن پروژه توسط دیگران کمک می‌کند و از توسعه پشتیبانی می‌کند. کمک مالی اختیاری است، اما همیشه خوشایند است:

<details>
<summary><b>کمک مالی</b></summary>

| روش | مشخصات |
|---|---|
| ⭐ **GitHub Star** | [Star AlexeyLCP/lucx-ui](https://github.com/AlexeyLCP/lucx-ui) |
| 🟠 **Boosty** (اشتراک) | [boosty.to/alexeylcp](https://boosty.to/alexeylcp) |
| 🟠 **Boosty** (یک‌باره) | [boosty.to/alexeylcp/donate](https://boosty.to/alexeylcp/donate) |
| 🇷🇺 **YooMoney** (RUB، روسیه) | [yoomoney.ru/to/41001989176429](https://yoomoney.ru/to/41001989176429) |
| 💎 **USDT (TON)** | `UQC48dE4i35bjEU4jljx0h1CGeXMu77eKZwN5W4gbcibmqDs` |
| 💠 **USDT (ERC-20)** | `0xA49aBc042c5BB3d682788D3DEB2eAC833343a873` |

</details>

---

## 🛠️ برای توسعه‌دهندگان

<details>
<summary><b>معماری، بیلد و همگام‌سازی upstream (برای باز شدن کلیک کنید)</b></summary>

**معماری و قانون ایزوله‌سازی.** تمام کد LucX در پکیج‌های ایزوله زندگی می‌کند (`internal/awg/`، `internal/lucx/`)؛ تغییرات در فایل‌های upstream 3x-ui فقط داخل نشانگرهای `// LUCX-HOOK` / `// END LUCX-HOOK` اعمال می‌شوند، در نتیجه هر ریلیز upstream به پورتی تقریباً پیش‌پاافتاده خلاصه می‌شود. به [AGENTS.md](../../AGENTS.md) مراجعه کنید — نقشهٔ کامل معماری، قواعد پروژه، مشکلات شناخته‌شده و الگوهای دیباگ آنجاست.

**بیلد از سورس** (نیازمند Go 1.27+، Node.js 24+ و gcc با CGO برای SQLite — بیلد کامل فقط روی لینوکس انجام می‌شود؛ روی ویندوز بدون gcc پکیج CGO sqlite می‌افتد):

```bash
cd frontend && npm run build && cd ..
go build -o /tmp/x-ui .
# pre-push hygiene: bin/check-lucx.sh  (LUCX-HOOK + internal/awg|lucx)
```

**روال همگام‌سازی upstream** (پایهٔ فعلی — آپ‌استریم **v3.12.0**؛ تگ‌ها/main آپ‌استریم را merge کنید، نه v3.5→v3.6 قدیمی):

```bash
git fetch origin --tags
git merge --no-commit --no-ff origin/main
# resolve block by block (see AGENTS.md Rule 8) — never blanket --ours/--theirs
git grep -c "LUCX-HOOK"  # compare marker counts before/after to detect lost blocks
go build ./... && go vet ./... && go test ./internal/awg/... ./internal/lucx/...
```

</details>

<!-- END LUCX-HOOK -->
