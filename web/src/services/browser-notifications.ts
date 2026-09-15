import { useEventStream } from '../composables/useEventStream'

type BrowserNotificationEvent = {
  event: string
  text: string
  device_id: string
  device_name: string
  timestamp: string
}

let started = false

function notificationTitle(event: BrowserNotificationEvent) {
  const device = event.device_name || event.device_id || '设备'
  return event.event === 'incoming_call' ? `来电提醒 · ${device}` : `新短信 · ${device}`
}

function notificationBody(event: BrowserNotificationEvent) {
  return String(event.text || '').replace(/\n+/g, ' · ').slice(0, 220)
}

function showBrowserNotification(event: BrowserNotificationEvent) {
  if (!('Notification' in window) || Notification.permission !== 'granted') return
  const notification = new Notification(notificationTitle(event), {
    body: notificationBody(event),
    tag: `${event.event}:${event.device_id}:${event.timestamp}`
  })
  notification.onclick = () => {
    window.focus()
    window.location.hash = event.event === 'sms_received' ? '#/sms' : '#/dashboard'
    notification.close()
  }
}

export async function requestBrowserNotificationPermission() {
  if (!('Notification' in window)) return 'unsupported' as const
  return Notification.requestPermission()
}

export function browserNotificationPermission() {
  return 'Notification' in window ? Notification.permission : 'unsupported'
}

export function startBrowserNotifications() {
  if (started || !('Notification' in window)) return
  started = true
  const stream = useEventStream<BrowserNotificationEvent>({
    path: '/notifications/stream',
    eventName: 'notification',
    reconnectDelayMs: 5000,
    parse: (payload) => JSON.parse(payload) as BrowserNotificationEvent,
    onEvent: showBrowserNotification
  })
  void stream.connect()
}
