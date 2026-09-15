# CellHarbor — English

[Language selection](../README.md)

> A cellular gateway for unified modem, SMS, and WebRTC management.

## Pages and functions

| Page | What it does |
| --- | --- |
| Dashboard | Real-time device health, registration, signal, traffic, public IP, and call records. |
| Devices | Modem management, SIM identity, network status, AT terminal, USSD, eSIM, traffic, and per-SIM policies. |
| SMS Center | Conversation view, sending, contacts, read state, and Groundwire synchronization. |
| Browser Phone | WebRTC SIP registration, browser audio calls, call state, and DTMF. HTTPS, a valid certificate, and microphone permission are required. |
| Asterisk | SIP users, browser WebRTC, control port, configuration preview, and pending-change application. |
| Proxy | Interface-bound SOCKS5/HTTP proxies, upstream proxies, and country-based VoWiFi routing. |
| Live Logs | Stream, filter, search, pause, download, and clear runtime logs. |
| Network & Certificates | Web listener, HTTPS, DDNS-go, ACME issuance/renewal, and certificate status. |
| Settings | Credentials, display language, notifications, releases, and API documentation. |

## Groundwire SMS Web Service setup

1. Prepare a dedicated domain, for example `sms.example.com`, and point its DNS A/AAAA record to the CellHarbor server.
2. Obtain a publicly trusted TLS certificate for that exact hostname. Use Let’s Encrypt from **Network & Certificates** and keep renewal enabled.
3. Configure a dedicated SIP user, a strong random SMS token, the target device, and its bound SIM. Keep this configuration private.
4. Open the authenticated Groundwire setup page and copy the generated **Custom SMS Sender** and **SMS Fetcher** URLs and POST templates.
5. On iPhone: **Advanced Settings** → enable **SIMPLE** and delivery notifications → **Web Services**. Paste the generated values, set content type to `application/x-www-form-urlencoded`, and leave `%...%` substitutions unchanged.
6. Open Groundwire for the first fetch and test SMS in both directions. Enable local deletion support if needed; keep remote deletion disabled.

Never publish production domains, tokens, administrator passwords, phone numbers, SIM identifiers, certificate private keys, or screenshots containing them.

## Architecture

Go/Gin/GORM backend, Vue 3/Vite frontend, SQLite database, and GitHub Actions releases for Linux amd64, arm64, and armv7.

## License

[PolyForm Noncommercial License 1.0.0](../LICENSE). Commercial use is not permitted.
