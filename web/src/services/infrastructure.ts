import { api } from '../stores/auth'
import { callService } from './http'

export type InfrastructureStatus = {
  ddns: { container: string; update_unit: string; url: string; domain: string; ipv6: boolean }
  acme: { certificate: string; renewal: string; configured: boolean; domain: string; email: string }
}

export type GroundwireAccount = {
  username: string
  device_id: string
  send_url: string
  send_post: string
  fetch_url: string
  fetch_post: string
  content_type: string
}

export const infrastructureService = {
  status() {
    return callService(async () => (await api.get<InfrastructureStatus>('/infrastructure/status')).data)
  },
  updateDDNS() {
    return callService(async () => (await api.post<{ message: string }>('/infrastructure/ddns/update')).data)
  },
  configureACME(payload: { domain: string; email: string }) {
    return callService(async () => (await api.post<{ message: string }>('/infrastructure/acme/configure', payload)).data)
  },
  issueACME() {
    return callService(async () => (await api.post<{ message: string }>('/infrastructure/acme/issue')).data)
  },
  groundwireSetup() {
    return callService(async () => (await api.get<{ accounts: GroundwireAccount[] }>('/groundwire/setup')).data)
  },
  renewACME() {
    return callService(async () => (await api.post<{ message: string }>('/infrastructure/acme/renew')).data)
  },
  logs() {
    return callService(async () => (await api.get<{ logs: string[] }>('/infrastructure/logs')).data.logs || [])
  }
}
