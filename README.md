# Cell-Harbor

<p align="center">
  <img src="docs/images/cell-harbor-hero.png" alt="Cell-Harbor cellular communication gateway" width="100%">
</p>

## English

> A cellular gateway for unified modem, SMS, SIP, and WebRTC management.

CellHarbor provides a web console for Qualcomm-based LTE and 5G modems, including Quectel EC20, EC21, EC25, EG25, and EM20 series devices.

### Latest release: v0.0.8

- Restores a modem to its persisted AT port after a USB re-enumeration, so a reset no longer sends CellHarbor to Asterisk's voice port.
- Locks modem-port ownership: **Asterisk uses `/dev/ttyUSB2`** for cellular voice, while **CellHarbor uses `/dev/ttyUSB3`** for device management. The Device page shows the fixed port and no longer permits selecting it.
- Adds a reusable [telephony deployment bundle](deploy/telephony/README.zh-CN.md) for Asterisk, ACME and ddns-go. It includes safe templates, systemd port isolation and a ddns-go update service; it deliberately excludes production credentials and certificates.
- The bundle includes a GPL-2.0 `chan_quectel.so` for the verified Linux amd64 / Asterisk 22.5.2 combination, plus its complete corresponding source. Other architectures or Asterisk versions must rebuild the driver.

The recovery improvement prevents a modem reset from leaving device management unable to start. A modem hardware/firmware reset can still interrupt an active call and should be investigated separately if it recurs.

### Pages and functions

| Page | What it does |
| --- | --- |
| Dashboard | Real-time device health, registration, signal, traffic, public IP, and call records. |
| Devices | Modem management, SIM identity, network status, AT terminal, USSD, eSIM, traffic, and per-SIM policies. |
| SMS Center | Conversation view, SMS sending, contacts, read state, Groundwire synchronization, and portable history import/export. |
| Browser Phone | WebRTC SIP registration, browser audio calls, call state, and DTMF. |
| Asterisk | SIP users, browser WebRTC, configuration preview, and pending-change application. |
| Proxy | Interface-bound SOCKS5/HTTP proxies, upstream proxies, and country-based VoWiFi routing. |
| Live Logs | Stream, filter, search, pause, download, and clear runtime logs. |
| Network & Certificates | Web listener, HTTPS, DDNS-go, ACME issuance/renewal, and certificate status. |
| Settings | Credentials, display language, notifications, releases, and API documentation. |

### History migration

The SMS Center provides **Export history** and **Import history** actions. Export
downloads an unencrypted, versioned JSON archive containing SMS and cellular call
history. Import is idempotent: existing records are skipped, imported SMS never
send notifications or create Groundwire sync events, and imported calls are stored
separately from Asterisk's CDR file. Archives do not contain configuration,
passwords, notification tokens, certificates, or delivery credentials.

### Asterisk setup

1. Install and start Asterisk on the CellHarbor host. CellHarbor must be able to write its managed Asterisk configuration directory and restart Asterisk when configuration is applied.
2. Asterisk's cellular voice AT port is fixed to `/dev/ttyUSB2`; CellHarbor management is fixed to `/dev/ttyUSB3`. Do not share or change these ports in the UI. Then create a dedicated SIP user with a strong password.
3. For Groundwire or another softphone, leave **Browser WebRTC** disabled for that extension. Configure the same SIP username, password, server hostname, and transport in the client.
4. Save the user and choose **Apply configuration**. The Asterisk page must show that its managed include is ready and that no pending configuration remains.
5. Refresh the page after the phone registers. The real-time registration state should show registered before placing a test call.
6. Use a different extension for each client. Do not register Groundwire and Browser Phone with the same extension.

### Browser Phone (WebRTC) setup

1. Configure a public hostname for CellHarbor and obtain a valid, publicly trusted TLS certificate from **Network & Certificates**. Browser WebRTC requires HTTPS/WSS; an IP address or self-signed certificate is not suitable for normal browser use.
2. In **Asterisk**, enable browser WebRTC. CellHarbor writes the WSS configuration for Asterisk port 8089; restart Asterisk only when no call is active.
3. Create a new SIP user and enable **Browser WebRTC** for it. Do not use an extension already assigned to Groundwire.
4. Open **Browser Phone** through the HTTPS hostname, select the dedicated extension, and grant microphone permission when prompted.
5. Confirm that the status becomes connected, place a test call, verify two-way audio, and use the keypad for DTMF when required.
6. If signaling connects but there is no audio, verify RTP/UDP reachability between browser and Asterisk. Networks that block UDP require a separately designed TURN/TLS deployment.

### Groundwire SMS Web Service setup

1. Prepare a dedicated domain, such as `sms.example.com`, and point its DNS A/AAAA record to the server.
2. Obtain a publicly trusted TLS certificate for that exact hostname and keep automatic renewal enabled.
3. Configure a dedicated SIP user, a strong random SMS token, the target device, and its bound SIM. Keep this configuration private.
4. Open the authenticated Groundwire setup page and copy the generated **Custom SMS Sender** and **SMS Fetcher** URLs and POST templates.
5. On iPhone: **Advanced Settings** → enable **SIMPLE** and delivery notifications → **Web Services**. Paste the generated values, set content type to `application/x-www-form-urlencoded`, and leave `%...%` substitutions unchanged.
6. Open Groundwire for the first fetch and test SMS in both directions. Enable local deletion support if needed; keep remote deletion disabled.

Never publish production domains, tokens, administrator passwords, phone numbers, SIM identifiers, certificate private keys, or screenshots containing them.

### Architecture and license

Go/Gin/GORM backend, Vue 3/Vite frontend, SQLite database, and GitHub Actions releases for Linux amd64, arm64, and armv7. Licensed under PolyForm Noncommercial License 1.0.0; commercial use is not permitted.

---

## 日本語

> 携帯回線、SMS、SIP、WebRTC を一元管理するセルラーゲートウェイ。

CellHarbor は Quectel EC20、EC21、EC25、EG25、EM20 など、Qualcomm ベースの LTE/5G モデム向け Web 管理画面を提供します。

### 最新リリース: v0.0.8

- USB 再認識後に保存済みの AT ポートを復元し、モデムのリセット後に CellHarbor が Asterisk の音声ポートを使用しないようにしました。
- ポートの所有権を固定しました。**Asterisk は携帯音声用に `/dev/ttyUSB2`**、**CellHarbor は端末管理用に `/dev/ttyUSB3`** を使用します。デバイス画面では固定ポートを表示し、選択変更はできません。
- Asterisk、ACME、ddns-go 用の再利用可能な[電話サービス配置パッケージ](deploy/telephony/README.zh-CN.md)を追加しました。安全なテンプレート、systemd のポート分離、ddns-go 更新サービスを含み、実運用の認証情報や証明書は含みません。

この改善により、モデムのリセット後に端末管理が起動できない状態を防ぎます。リセット自体は進行中の通話を切断するため、再発する場合はハードウェアまたはファームウェアを別途調査してください。

### 画面と機能

| 画面 | 機能 |
| --- | --- |
| ダッシュボード | デバイスの正常性、登録状態、信号、通信量、グローバル IP、通話履歴をリアルタイム表示します。 |
| デバイス管理 | モデム、SIM 識別情報、ネットワーク、AT ターミナル、USSD、eSIM、通信量、SIM ごとのポリシーを管理します。 |
| SMS センター | 会話表示、SMS 送信、連絡先、既読状態、Groundwire 同期を扱います。 |
| ブラウザ電話 | WebRTC SIP 登録、ブラウザ音声通話、通話状態、DTMF を提供します。 |
| Asterisk | SIP ユーザー、ブラウザ WebRTC、設定プレビュー、変更適用を管理します。 |
| プロキシ管理 | インターフェース固定 SOCKS5/HTTP、上流プロキシ、国別 VoWiFi ルーティングを管理します。 |
| リアルタイムログ | 実行ログの表示、絞り込み、検索、一時停止、ダウンロード、消去を行います。 |
| ネットワークと証明書 | Web 待受、HTTPS、DDNS-go、ACME、証明書状態を管理します。 |
| システム設定 | 認証情報、表示言語、通知、更新、API ドキュメントを設定します。 |

### Asterisk の設定

1. CellHarbor ホストに Asterisk をインストールして起動します。CellHarbor が管理対象の Asterisk 設定ディレクトリへ書き込み、設定適用時に Asterisk を再起動できる必要があります。
2. 携帯音声用 Asterisk AT ポートは `/dev/ttyUSB2`、CellHarbor 管理用ポートは `/dev/ttyUSB3` に固定されています。UI で共有・変更せず、強力なパスワードで専用 SIP ユーザーを作成します。
3. Groundwire などのソフトフォン用内線では **ブラウザ WebRTC** を無効にします。クライアントには SIP ユーザー名、パスワード、サーバーホスト名、トランスポートを設定します。
4. 保存後に **設定を適用** します。管理対象 include が準備済みで、保留中の設定がないことを Asterisk 画面で確認します。
5. 端末登録後に画面を更新し、リアルタイム登録状態が「登録済み」になってからテスト通話します。
6. クライアントごとに別の内線を使います。Groundwire とブラウザ電話で同じ内線を共用しません。

### ブラウザ電話（WebRTC）の設定

1. CellHarbor 用の公開ホスト名を設定し、**ネットワークと証明書**から有効な公開信頼済み TLS 証明書を取得します。通常のブラウザ WebRTC には HTTPS/WSS が必要で、IP アドレスや自己署名証明書は適しません。
2. **Asterisk** でブラウザ WebRTC を有効化します。CellHarbor は Asterisk の 8089 番ポート用 WSS 設定を書き込みます。通話がない時にだけ Asterisk を再起動します。
3. 新しい SIP ユーザーを作成し、**ブラウザ WebRTC** を有効にします。Groundwire に割り当てた内線は使いません。
4. HTTPS ホスト名から **ブラウザ電話** を開き、専用内線を選択して、求められたらマイク権限を許可します。
5. 接続済み状態を確認し、テスト通話、双方向音声、必要に応じてキーパッドによる DTMF を確認します。
6. シグナリングは接続するのに音声が出ない場合、ブラウザと Asterisk 間の RTP/UDP 到達性を確認します。UDP を遮断するネットワークでは、別途設計した TURN/TLS が必要です。

### Groundwire SMS Web Service の設定

1. `sms.example.com` のような専用ドメインを準備し、DNS の A/AAAA レコードをサーバーへ向けます。
2. そのホスト名に対する公開信頼済み TLS 証明書を取得し、自動更新を有効にします。
3. 専用 SIP ユーザー、強力なランダム SMS トークン、対象デバイス、紐付く SIM を設定し、設定を非公開にします。
4. 認証済みの Groundwire 設定ページで **Custom SMS Sender** と **SMS Fetcher** の URL、POST テンプレートをコピーします。
5. iPhone の **Advanced Settings** で **SIMPLE** と配信通知を有効にし、**Web Services** に生成値を貼り付けます。Content-Type は `application/x-www-form-urlencoded`、`%...%` 置換文字列は変更しません。
6. Groundwire を開いて最初の取得を実行し、双方向の SMS を試します。必要ならローカル削除を有効にし、リモート削除は無効のままにします。

本番ドメイン、トークン、管理者パスワード、電話番号、SIM 識別子、証明書秘密鍵、それらを含むスクリーンショットを公開しないでください。

### アーキテクチャとライセンス

Go/Gin/GORM バックエンド、Vue 3/Vite フロントエンド、SQLite、Linux amd64・arm64・armv7 向け GitHub Actions リリース。PolyForm Noncommercial License 1.0.0 に基づき、商用利用は許可されません。
