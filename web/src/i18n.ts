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
    browserNotifications: '浏览器提醒', enabled: '已启用', enableNotifications: '启用提醒',
    apiDocs: 'API 文档', apiDocsDescription: '打开后端直出的 OpenAPI 页面', openApiDocs: '打开 API 文档'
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
    browserNotifications: 'Browser notifications', enabled: 'Enabled', enableNotifications: 'Enable notifications',
    apiDocs: 'API documentation', apiDocsDescription: 'Open the backend OpenAPI page', openApiDocs: 'Open API documentation'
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
    browserNotifications: 'ブラウザ通知', enabled: '有効', enableNotifications: '通知を有効化',
    apiDocs: 'API ドキュメント', apiDocsDescription: 'バックエンドの OpenAPI ページを開く', openApiDocs: 'API ドキュメントを開く'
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
