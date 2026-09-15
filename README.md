# CellHarbor

[![License: PolyForm Noncommercial 1.0.0](https://img.shields.io/badge/License-PolyForm--Noncommercial--1.0.0-blue.svg)](https://polyformproject.org/licenses/noncommercial/1.0.0)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go)](go.mod)
[![Vue 3](https://img.shields.io/badge/Vue-3-42b883?logo=vue.js)](web/package.json)

> 携帯回線、SMS、WebRTC を一元管理するセルラーゲートウェイ。
> A cellular gateway for unified modem, SMS, and WebRTC management.

CellHarbor provides a responsive web console for Qualcomm-based LTE and 5G modems, including Quectel EC20, EC21, EC25, EG25, and EM20 series devices.
CellHarbor は Quectel EC20、EC21、EC25、EG25、EM20 など、Qualcomm ベースの LTE/5G モデム向けにレスポンシブな Web 管理画面を提供します。

## Features / 主な機能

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
