import { api } from '../stores/auth'
import { callService } from './http'

export type CallRecord = {
  device_id: string
  extension: string
  number: string
  direction: 'inbound' | 'outbound'
  started_at: string
}

export const callRecordsService = {
  list(signal?: AbortSignal) {
    return callService(async () => {
      const res = await api.get('/asterisk/call-records', { signal })
      return (res?.data?.records || []) as CallRecord[]
    })
  },
  clear() {
    return callService(async () => {
      await api.delete('/asterisk/call-records')
    })
  }
}
