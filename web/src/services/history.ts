import { api } from '../stores/auth'
import { callService } from './http'

export type HistoryImportResult = {
  sms_imported: number
  sms_skipped: number
  calls_imported: number
  calls_skipped: number
}

export const historyService = {
  export() {
    return callService(async () => {
      const res = await api.get('/history/export', { responseType: 'blob' })
      return res.data as Blob
    })
  },
  import(file: File) {
    return callService(async () => {
      const form = new FormData()
      form.append('file', file)
      const res = await api.post<HistoryImportResult>('/history/import', form)
      return res.data
    })
  }
}
