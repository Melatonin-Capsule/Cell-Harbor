# CellHarbor

[![License: PolyForm Noncommercial 1.0.0](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-blue.svg)](https://polyformproject.org/licenses/noncommercial/1.0.0)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go)](go.mod)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883?logo=vue.js)](web/package.json)

<p>
  <a href="#english"><img alt="English" src="https://img.shields.io/badge/Language-English-2563EB?style=for-the-badge" /></a>
  <a href="#japanese"><img alt="日本語" src="https://img.shields.io/badge/言語-日本語-DC2626?style=for-the-badge" /></a>
</p>

<a id="english"></a>

## English

> A cellular gateway for unified modem, SMS, and WebRTC management.

CellHarbor provides a responsive web console for Qualcomm-based LTE and 5G modems, including Quectel EC20, EC21, EC25, EG25, and EM20 series devices.

### Pages and functions

| Page | What it does |
| --- | --- |
| Dashboard | Shows managed devices, modem health, registration, signal, traffic, public IP addresses, and recent call records. |
| Devices | Adds and manages modems; shows overview, SIM identity, carrier registration, network status, traffic, AT terminal, USSD, eSIM, and per-SIM policy controls. |
| SMS Center | Groups messages into conversations, sends SMS, manages read state and contacts, and provides Groundwire synchronization settings. |
| Browser Phone | Registers a dedicated WebRTC SIP extension through WSS, makes calls with browser audio, displays call state, and sends DTMF during a call. HTTPS, a valid certificate, and microphone permission are required. |
| Asterisk | Creates and manages SIP users, selects an Asterisk control port, enables browser WebRTC, previews configuration, and applies pending Asterisk changes. |
| Proxy | Creates SOCKS5/HTTP proxy instances bound to modem interfaces, manages upstream proxies, and applies country-based VoWiFi routing rules. |
| Live Logs | Streams runtime logs with filtering, search, pause/resume, download, and clear controls. |
| Network & Certificates | Configures the web listener and HTTPS behavior, DDNS-go, ACME issuance/renewal, and inspects certificate paths and status. |
| Settings | Changes administrator credentials, chooses Chinese/English/Japanese display language, configures browser alerts and external notification channels, checks releases, and opens API documentation. |

### Features

- Multi-modem USB hot-plug discovery, health checks, and real-time status.
- SMS, USSD, eSIM lifecycle operations, and SIM-specific network/VoWiFi/airplane-mode policies.
- Asterisk, SIP, Groundwire, browser WebRTC, call records, and DTMF support.
- Per-device proxy instances with interface binding and upstream routing.
- Browser alerts for incoming calls and SMS, plus optional Telegram, Feishu, QQ, Bark, email, Pushplus, and webhook notifications.
- GitHub Actions releases for Linux amd64, arm64, and armv7.

### Groundwire SMS Web Service setup

Use a dedicated HTTPS endpoint for Groundwire SMS synchronization. Do not expose
the CellHarbor administrator password, SMS token, SIM identifiers, phone
numbers, certificate private key, or a production domain in documentation,
screenshots, or source control.

1. Prepare a domain you control, for example `sms.example.com`, and point its
   DNS A/AAAA record to the CellHarbor server. Use a separate hostname if the
   management console is not intended to be public.
2. Obtain a publicly trusted TLS certificate for that hostname. Let’s Encrypt
   through the **Network & Certificates** page is recommended. Verify that the
   certificate covers the exact hostname used by the iPhone and that its renewal
   remains enabled.
3. In CellHarbor, configure the Groundwire account with a dedicated SIP user,
   a strong random SMS token, the intended device, and its bound SIM. Keep this
   configuration private and restrict its file permissions to the service owner.
4. Open the authenticated Groundwire setup page. Copy the generated **Custom
   SMS Sender** and **SMS Fetcher** URLs and POST templates; they contain the
   SMS token and must be treated as credentials.
5. On the iPhone, open Groundwire account **Advanced Settings**, enable
   **SIMPLE** and preferably delivery notifications, then open **Web Services**.
   Paste the generated Sender and Fetcher values, set content type to
   `application/x-www-form-urlencoded`, and retain the generated `%...%`
   substitutions exactly as shown.
6. Open Groundwire to perform the first fetch and send a controlled test SMS in
   both directions. For deletion synchronization, enable local deletion support
   and receipt notifications; keep remote deletion disabled.

Groundwire synchronization is fetch/history based. It does not provide an HTTP
push registration for reliable locked-screen delivery; use native mobile push
or browser/external notifications separately where required.

### Architecture

- **Backend:** Go, Gin, GORM, Viper, sipgo, euicc-go
- **Frontend:** Vue 3, Vite, Tailwind CSS, Element Plus
- **Database:** SQLite
- **Release:** Push a tag such as `v0.0.5` to publish architecture-specific Linux binaries.

<a id="japanese"></a>

## 日本語

> 携帯回線、SMS、WebRTC を一元管理するセルラーゲートウェイ。

CellHarbor は Quectel EC20、EC21、EC25、EG25、EM20 など、Qualcomm ベースの LTE/5G モデム向けにレスポンシブな Web 管理画面を提供します。

### 画面と機能

| 画面 | 機能 |
| --- | --- |
| ダッシュボード | 管理中デバイス、モデムの正常性、登録状態、信号、通信量、グローバル IP、最近の通話履歴を表示します。 |
| デバイス管理 | モデムの追加・管理、概要、SIM 識別情報、キャリア登録、ネットワーク、通信量、AT ターミナル、USSD、eSIM、SIM ごとのポリシーを扱います。 |
| SMS センター | SMS を会話単位で表示し、送信、既読状態・連絡先の管理、Groundwire 同期設定を行います。 |
| ブラウザ電話 | WSS 経由で専用 WebRTC SIP 内線を登録し、ブラウザ音声で発信、通話状態の確認、通話中の DTMF 送信を行います。HTTPS、有効な証明書、マイク権限が必要です。 |
| Asterisk | SIP ユーザーの作成・管理、Asterisk 制御ポートの選択、ブラウザ WebRTC の有効化、設定プレビュー、保留中の設定適用を行います。 |
| プロキシ管理 | モデムのネットワークインターフェースに固定した SOCKS5/HTTP プロキシ、上流プロキシ、国別 VoWiFi ルーティング規則を管理します。 |
| リアルタイムログ | 実行ログをストリーミング表示し、絞り込み、検索、一時停止・再開、ダウンロード、消去を行います。 |
| ネットワークと証明書 | Web 待受、HTTPS、DDNS-go、ACME 証明書の発行・更新、証明書パスと状態を管理します。 |
| システム設定 | 管理者認証情報、表示言語（中国語・英語・日本語）、ブラウザ通知、外部通知、更新確認、API ドキュメントを設定します。 |

### 主な機能

- 複数モデムの USB ホットプラグ検出、ヘルスチェック、リアルタイム状態表示。
- SMS、USSD、eSIM ライフサイクル、SIM ごとのネットワーク・VoWiFi・機内モードポリシー。
- Asterisk、SIP、Groundwire、ブラウザ WebRTC、通話履歴、DTMF。
- インターフェース固定のデバイス別プロキシと上流ルーティング。
- 着信・SMS のブラウザ通知、および Telegram、Feishu、QQ、Bark、メール、Pushplus、Webhook 通知。
- Linux amd64、arm64、armv7 向け GitHub Actions リリース。

### Groundwire SMS Web Service の設定

Groundwire の SMS 同期には専用 HTTPS エンドポイントを使用します。CellHarbor
管理者パスワード、SMS トークン、SIM 識別子、電話番号、証明書秘密鍵、本番ドメインを
ドキュメント、スクリーンショット、ソース管理に公開しないでください。

1. `sms.example.com` のように管理するドメインを準備し、DNS の A/AAAA レコードを
   CellHarbor サーバーへ向けます。管理画面を公開しない場合は専用ホスト名を使います。
2. このホスト名に対する公開信頼済み TLS 証明書を取得します。**ネットワークと証明書**
   画面からの Let’s Encrypt 利用を推奨します。iPhone で使うホスト名が証明書に含まれ、
   自動更新が有効なことを確認してください。
3. CellHarbor で Groundwire 用の SIP ユーザー、強力なランダム SMS トークン、対象
   デバイス、紐付く SIM を設定します。この設定は非公開にし、設定ファイルの権限を
   サービス所有者だけに制限します。
4. 認証済みの Groundwire 設定ページを開き、生成された **Custom SMS Sender** と
   **SMS Fetcher** の URL と POST テンプレートをコピーします。SMS トークンを含むため
   認証情報として扱ってください。
5. iPhone の Groundwire でアカウントの **Advanced Settings** を開き、**SIMPLE** と
   可能であれば配信通知を有効にしてから **Web Services** を開きます。生成された
   Sender/Fetcher を貼り付け、Content-Type を
   `application/x-www-form-urlencoded` に設定します。生成された `%...%` 置換文字列は
   変更しないでください。
6. Groundwire を開いて最初の取得を実行し、双方向のテスト SMS を送ります。削除同期を
   使う場合はローカル削除サポートと受領通知を有効にし、リモート削除は無効のままにします。

Groundwire の同期は取得・履歴同期方式です。ロック画面への確実な配信を行う HTTP Push
登録は提供しません。必要に応じてネイティブ Push、ブラウザ通知、外部通知を別途利用してください。

## Legacy feature summary

| Feature | English | 日本語 |
| --- | --- | --- |
| Multi-modem management | USB hot-plug discovery, device health, and real-time status monitoring for multiple modems. | USB ホットプラグ検出、デバイスヘルス、複数モデムのリアルタイム監視。 |
| Proxy orchestration | Per-device SOCKS5 and HTTP proxy instances with outbound interface binding. | デバイスごとの SOCKS5/HTTP プロキシと送信インターフェース固定。 |
| SMS center | SMS sending, inbox threads, contacts, read state, and USSD from one console. | SMS 送受信、会話、連絡先、既読状態、USSD を一つのコンソールで管理。 |
| Calls and WebRTC | Asterisk integration, browser phone registration, call records, and DTMF menu input. | Asterisk 連携、ブラウザ電話登録、通話履歴、DTMF メニュー入力。 |
| eSIM lifecycle | Profile download, enable, disable, rename, delete, and eUICC information. | プロファイルのダウンロード、有効化、無効化、名前変更、削除、eUICC 情報。 |
| Notifications | Browser alerts for incoming SMS and calls, plus optional external notification channels. | 受信 SMS・着信のブラウザ通知、および外部通知チャネル。 |
| Multi-architecture releases | Automated Linux builds for amd64, arm64, and armv7. | amd64、arm64、armv7 向け Linux バイナリの自動ビルド。 |

## Screenshots / スクリーンショット

Real screenshots are captured from a configured appliance so that the documentation never exposes credentials, phone numbers, or SIM identifiers.
実機の認証情報、電話番号、SIM 識別子を公開しないため、スクリーンショットは設定済みアプライアンスから取得します。

The console includes the following pages: Dashboard, Devices, SMS, Browser Phone, Asterisk, Infrastructure, and Settings.
管理画面には、ダッシュボード、デバイス、SMS、ブラウザ電話、Asterisk、インフラストラクチャ、設定ページがあります。

## Typical use cases / 利用例

- Private mobile proxy pools with one network interface and proxy instance per SIM.
  SIM ごとにネットワークインターフェースとプロキシを分離したプライベートモバイルプロキシプール。
- Centralized SMS processing for personal testing and device management.
  個人利用のテストおよびデバイス管理向けの集中 SMS 処理。
- Voice and messaging management over cellular and Wi-Fi Calling capable devices.
  セルラー回線および Wi-Fi Calling 対応デバイスの音声・メッセージ管理。

## Architecture / アーキテクチャ

- **Backend / バックエンド:** Go, Gin, GORM, Viper, sipgo, euicc-go
- **Frontend / フロントエンド:** Vue 3, Vite, Tailwind CSS, Element Plus
- **Database / データベース:** SQLite
- **Release / リリース:** GitHub Actions builds Linux binaries for amd64, arm64, and armv7.

## Releases / リリース

Push a version tag such as `v0.0.3` to create a GitHub Release with architecture-specific binaries.
`v0.0.3` のようなバージョンタグを push すると、アーキテクチャ別バイナリを含む GitHub Release が作成されます。

## Disclaimer / 免責事項

- This project is intended for personal learning, research, and testing. Validate suitability before any production or critical use.
  本プロジェクトは個人の学習、研究、テストを目的としています。本番環境または重要用途で使用する前に、適合性を確認してください。
- CellHarbor is an independent third-party project and is not affiliated with, endorsed by, or supported by Quectel, Qualcomm, carriers, or modem vendors.
  CellHarbor は独立した第三者プロジェクトであり、Quectel、Qualcomm、通信事業者、モデムベンダーとの提携、承認、サポート関係はありません。
- You are responsible for complying with applicable laws, regulations, and carrier terms. Do not use this software for unlawful activity.
  適用される法律、規制、通信事業者の利用規約を遵守する責任は利用者にあります。不正または違法な用途には使用しないでください。
- The software is provided “as is”, without warranties of any kind.
  本ソフトウェアは現状有姿で提供され、いかなる保証もありません。

## License / ライセンス

Licensed under the [PolyForm Noncommercial License 1.0.0](LICENSE). Commercial use is not permitted.
[PolyForm Noncommercial License 1.0.0](LICENSE) に基づいて提供されます。商用利用は許可されません。
