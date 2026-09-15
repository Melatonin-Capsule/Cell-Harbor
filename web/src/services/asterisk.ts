import { api } from '../stores/auth'

export interface SIPUser {
  id: string
  name: string
  enabled: boolean
  max_contacts: number
  password?: string
  webrtc?: boolean
}
export interface WebRTCUser { id: string; name: string; password: string }
export interface WebRTCSettings { ready: boolean; port: number; users: WebRTCUser[] }
export interface Endpoint {
  id: string
  state: string
  registered: boolean
}
export interface AccountPreview {
  id: string
  name: string
  builtin: boolean
  config: string
}
export interface DevicePortAssignment {
  endpoint_id: string
  device_id: string
  at_port: string
}
export interface AsteriskState {
  users: SIPUser[]
  endpoints: Endpoint[]
  previews: AccountPreview[]
  device_ports: DevicePortAssignment[]
  running: boolean
  error?: string
  pending: boolean
  include_ready: boolean
  preview: string
}
export const getAsterisk = async () => (await api.get<AsteriskState>('/asterisk')).data
export const saveSIPUser = async (user: SIPUser, create: boolean) => {
  if (create) await api.post('/asterisk/users', user)
  else await api.put(`/asterisk/users/${encodeURIComponent(user.id)}`, user)
}
export const deleteSIPUser = async (id: string) => api.delete(`/asterisk/users/${encodeURIComponent(id)}`)
export const resetBuiltinSIPPassword = async (id: string, password: string) => api.put(`/asterisk/builtin-users/${encodeURIComponent(id)}/password`, { password })
export const saveAsteriskDevicePort = async (id: string, payload: { device_id: string; at_port: string }) => api.put(`/asterisk/users/${encodeURIComponent(id)}/device-port`, payload)
export const applyAsterisk = async () => api.post('/asterisk/apply')
export const dialAsteriskDevice = async (deviceID: string, number: string) => api.post('/asterisk/dial', { device_id: deviceID, number })
export const hangupAsteriskDevice = async (deviceID: string) => api.post('/asterisk/hangup', { device_id: deviceID })
export const getWebRTCSettings = async () => (await api.get<WebRTCSettings>('/asterisk/webrtc')).data
export const enableWebRTC = async () => api.post('/asterisk/webrtc/enable')
