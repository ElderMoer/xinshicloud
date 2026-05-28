import { apiClient } from './client'

export interface SMSActivation {
  id: number
  activation_id: string
  service: string
  country: string
  phone_number: string
  sms_code?: string
  status: 'waiting' | 'received' | 'expired' | 'canceled' | 'error' | string
  credit_cost: number
  credit_refunded: boolean
  expires_at: string
  created_at: string
  updated_at: string
}

export interface RequestSMSNumberPayload {
  service: string
  country?: string
  max_price?: number
}

export const smsActivationAPI = {
  async list(limit = 25): Promise<SMSActivation[]> {
    const { data } = await apiClient.get<SMSActivation[]>('/sms-activations', { params: { limit } })
    return data
  },

  async requestNumber(payload: RequestSMSNumberPayload): Promise<SMSActivation> {
    const { data } = await apiClient.post<SMSActivation>('/sms-activations', payload)
    return data
  },

  async refreshStatus(id: number): Promise<SMSActivation> {
    const { data } = await apiClient.get<SMSActivation>(`/sms-activations/${id}/status`)
    return data
  }
}
