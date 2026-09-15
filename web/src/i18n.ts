import { ref } from 'vue'

export type Locale = 'zh-CN' | 'en' | 'ja'

const storageKey = 'cellharbor_locale'

const messages = {
  'zh-CN': {
    dashboard: '仪表盘', devices: '设备管理', browserPhone: '浏览器电话', asterisk: 'Asterisk 用户',
    proxy: '代理管理', sms: '短信中心', logs: '实时日志', settings: '系统设置',
    logoutConfirm: '确认退出登录？', prompt: '提示', logout: '退出', cancel: '取消',
    pageError: '页面渲染失败', pageLoading: '正在加载页面…', pageLoadingSubtitle: '正在准备页面组件与资源',
    settingsSubtitle: '管理网关参数与运行信息', general: '常规', language: '语言',
    languageDescription: '选择此浏览器使用的界面语言。设置会保存在本机浏览器中。',
    chinese: '简体中文', english: 'English', japanese: '日本語', languageSaved: '界面语言已切换',
    security: '安全', securityDescription: '更新访问凭证', currentPassword: '当前密码', newPassword: '新密码',
    confirmPassword: '确认新密码', updateCredentials: '更新凭证', systemInfo: '系统信息', runtime: '运行环境',
    version: '版本', checkUpdate: '检查更新', buildTime: '构建时间', configPath: '配置路径',
    browserNotifications: '浏览器提醒', enabled: '已启用', enableNotifications: '启用提醒', loginSubtitle: '4G 模组管理后台', username: '用户名', password: '密码', signIn: '登录', loginRequired: '请输入用户名和密码', welcomeBack: '欢迎回来', loginFailed: '登录失败，请检查凭证',
    apiDocs: 'API 文档', apiDocsDescription: '打开后端直出的 OpenAPI 页面', openApiDocs: '打开 API 文档',
    dashboardTitle: '设备监控', dashboardSubtitle: '实时查看设备状态与出口 IP', devicesTitle: '设备管理', devicesSubtitle: '查看设备信息、编辑配置、执行 AT 指令',
    smsTitle: '短信中心', smsSubtitle: '按联系人聚合，点击进入会话明细', logsTitle: '实时日志', logsSubtitle: '查看系统运行日志，支持过滤和搜索',
    proxyTitle: '代理管理', proxySubtitle: '管理本地出站代理和 VoWiFi 漫游前置代理', infrastructureTitle: '网络与证书', infrastructureSubtitle: '管理 DDNS-go、ACME 证书续期及相关系统日志',
    asteriskTitle: 'Asterisk 通话管理', asteriskSubtitle: '管理 Groundwire 等软电话使用的 SIP 分机账号。', webPhoneTitle: '浏览器电话', webPhoneSubtitle: '通过 WebRTC 使用浏览器麦克风和扬声器；运营商外呼仍由 Asterisk 关联的 modem 完成。', atTerminal: 'AT 终端', atTerminalDescription: '发送 AT 指令并查看回显（多行响应会完整返回）', atUnavailable: 'AT 终端暂不可用', atHistoryEmpty: '暂无 AT 会话记录', atWaiting: '等待模组响应…', command: '命令', timeout: '超时 (ms)', clear: '清空', send: '发送', network: '网络', certificates: '证书', webListener: 'Web 界面监听', restartRequired: '重启后生效', httpsEnabled: '启用 HTTPS（SSL）', httpsDescription: '开启后以 https:// 访问此 Web 界面；关闭时即使证书存在也使用 http://。', noCertificate: '当前没有可用 SSL 证书；开启后保存会被拒绝，Web 界面将继续使用 HTTP。', webPhoneRequirements: '需要 HTTPS、有效证书和麦克风权限。请使用单独启用“浏览器 WebRTC”的分机，勿与 Groundwire 共用。'
  },
  en: {
    dashboard: 'Dashboard', devices: 'Devices', browserPhone: 'Browser Phone', asterisk: 'Asterisk Users',
    proxy: 'Proxy', sms: 'SMS', logs: 'Live Logs', settings: 'Settings',
    logoutConfirm: 'Sign out?', prompt: 'Confirm', logout: 'Sign out', cancel: 'Cancel',
    pageError: 'Page rendering failed', pageLoading: 'Loading page…', pageLoadingSubtitle: 'Preparing page components and resources',
    settingsSubtitle: 'Manage gateway parameters and runtime information', general: 'General', language: 'Language',
    languageDescription: 'Choose the interface language for this browser. The preference is stored locally.',
    chinese: 'Simplified Chinese', english: 'English', japanese: 'Japanese', languageSaved: 'Interface language changed',
    security: 'Security', securityDescription: 'Update access credentials', currentPassword: 'Current password', newPassword: 'New password',
    confirmPassword: 'Confirm password', updateCredentials: 'Update credentials', systemInfo: 'System information', runtime: 'Runtime environment',
    version: 'Version', checkUpdate: 'Check for updates', buildTime: 'Build time', configPath: 'Configuration path',
    browserNotifications: 'Browser notifications', enabled: 'Enabled', enableNotifications: 'Enable notifications', loginSubtitle: '4G modem management console', username: 'Username', password: 'Password', signIn: 'Sign in', loginRequired: 'Enter your username and password', welcomeBack: 'Welcome back', loginFailed: 'Sign-in failed. Check your credentials.',
    apiDocs: 'API documentation', apiDocsDescription: 'Open the backend OpenAPI page', openApiDocs: 'Open API documentation',
    dashboardTitle: 'Device monitor', dashboardSubtitle: 'View device status and egress IP addresses in real time', devicesTitle: 'Device management', devicesSubtitle: 'View device information, edit configuration, and run AT commands',
    smsTitle: 'SMS center', smsSubtitle: 'Messages are grouped by contact; select one to open the conversation', logsTitle: 'Live logs', logsSubtitle: 'View, filter, and search system logs',
    proxyTitle: 'Proxy management', proxySubtitle: 'Manage local outbound proxies and VoWiFi roaming upstream proxies', infrastructureTitle: 'Network and certificates', infrastructureSubtitle: 'Manage DDNS-go, ACME certificate renewal, and related system logs',
    asteriskTitle: 'Asterisk call management', asteriskSubtitle: 'Manage SIP extension accounts for Groundwire and other softphones.', webPhoneTitle: 'Browser phone', webPhoneSubtitle: 'Use your browser microphone and speakers through WebRTC; carrier calls are still placed by the Asterisk-linked modem.', atTerminal: 'AT terminal', atTerminalDescription: 'Send AT commands and view responses, including complete multi-line replies', atUnavailable: 'AT terminal unavailable', atHistoryEmpty: 'No AT session history', atWaiting: 'Waiting for modem response…', command: 'Command', timeout: 'Timeout (ms)', clear: 'Clear', send: 'Send', network: 'Network', certificates: 'Certificates', webListener: 'Web interface listener', restartRequired: 'Takes effect after restart', httpsEnabled: 'Enable HTTPS (SSL)', httpsDescription: 'When enabled, use https:// to access this web interface. When disabled, http:// is used even if a certificate exists.', noCertificate: 'No usable SSL certificate is available. Saving HTTPS will be rejected and the web interface will continue to use HTTP.', webPhoneRequirements: 'HTTPS, a valid certificate, and microphone permission are required. Use a dedicated browser WebRTC extension; do not share it with Groundwire.'
  },
  ja: {
    dashboard: 'ダッシュボード', devices: 'デバイス管理', browserPhone: 'ブラウザ電話', asterisk: 'Asterisk ユーザー',
    proxy: 'プロキシ管理', sms: 'SMS センター', logs: 'リアルタイムログ', settings: 'システム設定',
    logoutConfirm: 'ログアウトしますか？', prompt: '確認', logout: 'ログアウト', cancel: 'キャンセル',
    pageError: 'ページの描画に失敗しました', pageLoading: 'ページを読み込み中…', pageLoadingSubtitle: 'ページのコンポーネントとリソースを準備中です',
    settingsSubtitle: 'ゲートウェイの設定と実行情報を管理します', general: '一般', language: '言語',
    languageDescription: 'このブラウザで使用する表示言語を選択します。設定はブラウザ内に保存されます。',
    chinese: '簡体字中国語', english: '英語', japanese: '日本語', languageSaved: '表示言語を変更しました',
    security: 'セキュリティ', securityDescription: 'アクセス認証情報を更新', currentPassword: '現在のパスワード', newPassword: '新しいパスワード',
    confirmPassword: 'パスワードの確認', updateCredentials: '認証情報を更新', systemInfo: 'システム情報', runtime: '実行環境',
    version: 'バージョン', checkUpdate: '更新を確認', buildTime: 'ビルド時刻', configPath: '設定ファイルのパス',
    browserNotifications: 'ブラウザ通知', enabled: '有効', enableNotifications: '通知を有効化', loginSubtitle: '4G モデム管理コンソール', username: 'ユーザー名', password: 'パスワード', signIn: 'ログイン', loginRequired: 'ユーザー名とパスワードを入力してください', welcomeBack: 'おかえりなさい', loginFailed: 'ログインに失敗しました。認証情報を確認してください。',
    apiDocs: 'API ドキュメント', apiDocsDescription: 'バックエンドの OpenAPI ページを開く', openApiDocs: 'API ドキュメントを開く',
    dashboardTitle: 'デバイス監視', dashboardSubtitle: 'デバイス状態と出口 IP をリアルタイムで確認します', devicesTitle: 'デバイス管理', devicesSubtitle: 'デバイス情報の確認、設定編集、AT コマンド実行',
    smsTitle: 'SMS センター', smsSubtitle: '連絡先ごとに表示し、選択すると会話の詳細を開きます', logsTitle: 'リアルタイムログ', logsSubtitle: 'システムログの表示、絞り込み、検索',
    proxyTitle: 'プロキシ管理', proxySubtitle: 'ローカル送信プロキシと VoWiFi ローミング上流プロキシを管理します', infrastructureTitle: 'ネットワークと証明書', infrastructureSubtitle: 'DDNS-go、ACME 証明書更新、関連するシステムログを管理します',
    asteriskTitle: 'Asterisk 通話管理', asteriskSubtitle: 'Groundwire などのソフトフォン用 SIP 内線アカウントを管理します。', webPhoneTitle: 'ブラウザ電話', webPhoneSubtitle: 'WebRTC でブラウザのマイクとスピーカーを使用します。キャリア発信は引き続き Asterisk に接続されたモデムが行います。', atTerminal: 'AT ターミナル', atTerminalDescription: 'AT コマンドを送信し、複数行を含む応答を確認します', atUnavailable: 'AT ターミナルは利用できません', atHistoryEmpty: 'AT セッション履歴はありません', atWaiting: 'モデムの応答を待機中…', command: 'コマンド', timeout: 'タイムアウト (ms)', clear: 'クリア', send: '送信', network: 'ネットワーク', certificates: '証明書', webListener: 'Web インターフェースの待受', restartRequired: '再起動後に有効', httpsEnabled: 'HTTPS（SSL）を有効化', httpsDescription: '有効時は https:// で Web インターフェースにアクセスします。無効時は証明書が存在しても http:// を使用します。', noCertificate: '利用可能な SSL 証明書がありません。HTTPS の保存は拒否され、Web インターフェースは HTTP を継続します。', webPhoneRequirements: 'HTTPS、有効な証明書、マイクの権限が必要です。ブラウザ WebRTC 専用の内線を使用し、Groundwire と共有しないでください。'
  }
} as const

function initialLocale(): Locale {
  const saved = localStorage.getItem(storageKey)
  if (saved === 'en' || saved === 'ja' || saved === 'zh-CN') return saved
  return 'zh-CN'
}

export const locale = ref<Locale>(initialLocale())

function applyDocumentLanguage(value: Locale) {
  document.documentElement.lang = value
}

applyDocumentLanguage(locale.value)

export function setLocale(value: Locale) {
  locale.value = value
  localStorage.setItem(storageKey, value)
  applyDocumentLanguage(value)
}

export function t(key: keyof (typeof messages)['zh-CN']) {
  return messages[locale.value][key]
}

export function useLocale() {
  return { locale, setLocale, t }
}
