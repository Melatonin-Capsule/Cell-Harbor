# CellHarbor — 日本語

[言語選択へ戻る](../README.md)

> 携帯回線、SMS、WebRTC を一元管理するセルラーゲートウェイ。

## 画面と機能

| 画面 | 機能 |
| --- | --- |
| ダッシュボード | デバイスの正常性、登録状態、信号、通信量、グローバル IP、通話履歴をリアルタイム表示します。 |
| デバイス管理 | モデム、SIM 識別情報、ネットワーク、AT ターミナル、USSD、eSIM、通信量、SIM ごとのポリシーを管理します。 |
| SMS センター | 会話表示、SMS 送信、連絡先、既読状態、Groundwire 同期を扱います。 |
| ブラウザ電話 | WebRTC SIP 登録、ブラウザ音声通話、通話状態、DTMF を提供します。HTTPS、有効な証明書、マイク権限が必要です。 |
| Asterisk | SIP ユーザー、ブラウザ WebRTC、制御ポート、設定プレビュー、変更適用を管理します。 |
| プロキシ管理 | インターフェース固定 SOCKS5/HTTP、上流プロキシ、国別 VoWiFi ルーティングを管理します。 |
| リアルタイムログ | 実行ログの表示、絞り込み、検索、一時停止、ダウンロード、消去を行います。 |
| ネットワークと証明書 | Web 待受、HTTPS、DDNS-go、ACME、証明書状態を管理します。 |
| システム設定 | 認証情報、表示言語、通知、更新、API ドキュメントを設定します。 |

## Groundwire SMS Web Service の設定

1. `sms.example.com` のような専用ドメインを準備し、DNS の A/AAAA レコードを CellHarbor サーバーへ向けます。
2. そのホスト名に対する公開信頼済み TLS 証明書を取得します。**ネットワークと証明書**から Let’s Encrypt を利用し、自動更新を有効にします。
3. 専用 SIP ユーザー、強力なランダム SMS トークン、対象デバイス、紐付く SIM を設定し、設定を非公開にします。
4. 認証済みの Groundwire 設定ページで **Custom SMS Sender** と **SMS Fetcher** の URL、POST テンプレートをコピーします。
5. iPhone の **Advanced Settings** で **SIMPLE** と配信通知を有効にし、**Web Services** に生成値を貼り付けます。Content-Type は `application/x-www-form-urlencoded`、`%...%` 置換文字列は変更しません。
6. Groundwire を開いて最初の取得を実行し、双方向の SMS を試します。必要ならローカル削除を有効にし、リモート削除は無効のままにします。

本番ドメイン、トークン、管理者パスワード、電話番号、SIM 識別子、証明書秘密鍵、それらを含むスクリーンショットを公開しないでください。

## アーキテクチャ

Go/Gin/GORM バックエンド、Vue 3/Vite フロントエンド、SQLite、Linux amd64・arm64・armv7 向け GitHub Actions リリース。

## ライセンス

[PolyForm Noncommercial License 1.0.0](../LICENSE)。商用利用は許可されません。
