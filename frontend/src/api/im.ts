import { del, get, post, put } from '@/utils/request'

export type IMPlatform =
  | 'wecom'
  | 'feishu'
  | 'lark'
  | 'slack'
  | 'telegram'
  | 'dingtalk'
  | 'wechat'
  | 'qqbot'

export type LegacyIMPlatform = 'mattermost' | 'yunzhijia'

export interface IMChannelSummary {
  id: string
  platform: IMPlatform | LegacyIMPlatform
  name: string
  enabled: boolean
  mode: 'webhook' | 'websocket' | 'longpoll'
  output_mode: 'stream' | 'full'
  binding_mode: 'flexible' | 'unified'
  bot_identity: string
  personal_binding: boolean
  allow_group_chat: boolean
  credentials_configured: boolean
  credential_ids: Record<string, string>
  created_by: string
  created_at: string
  updated_at: string
}

export interface IMChannelMutation {
  platform?: IMPlatform
  name?: string
  enabled?: boolean
  mode?: IMChannelSummary['mode']
  output_mode?: IMChannelSummary['output_mode']
  binding_mode?: IMChannelSummary['binding_mode']
  allow_group_chat?: boolean
  credentials?: Record<string, unknown>
}

export interface BindableIMChannel {
  id: string
  platform: IMPlatform
  name: string
  allow_group_chat: boolean
  binding_mode: IMChannelSummary['binding_mode']
  is_bound: boolean
}

export interface IMUserBinding {
  id: string
  im_channel_id: string
  platform: IMPlatform
  channel_name: string
  chat_type: 'direct' | 'group'
  binding_scope: 'conversation' | 'channel'
  external_user_id: string
  external_user_name: string
  tenant_id: number
  tenant_name: string
  created_at: string
}

export interface IMBindingLink {
  user_id: string
  platform: IMPlatform
  channel_name: string
  binding_mode: IMChannelSummary['binding_mode']
  chat_type: IMUserBinding['chat_type']
  external_user_id: string
  external_user_name: string
}

export interface WeChatQRCodeResult {
  qrcode_url: string
  qrcode: string
}

export interface WeChatQRCodeStatus {
  status: 'wait' | 'scaned' | 'confirmed' | 'expired'
  credentials?: {
    bot_token: string
    ilink_bot_id: string
    ilink_user_id: string
  }
}

export function listSystemIMChannels() {
  return get<{ data: IMChannelSummary[] }>('/api/v1/system/admin/im-channels')
}

export function createSystemIMChannel(data: IMChannelMutation) {
  return post<{ data: IMChannelSummary }>('/api/v1/system/admin/im-channels', data)
}

export function updateSystemIMChannel(id: string, data: IMChannelMutation & { confirm_binding_reset?: boolean }) {
  return put<{ data: IMChannelSummary }>(`/api/v1/system/admin/im-channels/${id}`, data)
}

export function deleteSystemIMChannel(id: string) {
  return del<{ success: boolean }>(`/api/v1/system/admin/im-channels/${id}`)
}

export function toggleSystemIMChannel(id: string) {
  return post<{ data: IMChannelSummary }>(`/api/v1/system/admin/im-channels/${id}/toggle`)
}

export function listBindableIMChannels() {
  return get<{ data: BindableIMChannel[] }>('/api/v1/im/channels')
}

export function previewIMBindingLink(token: string) {
  return post<{ data: IMBindingLink }>('/api/v1/im/binding-links/preview', { token })
}

export function confirmIMBindingLink(token: string, tenantId: number, expectedUserId: string) {
  return post<{ success: boolean }>('/api/v1/im/binding-links/confirm', {
    token,
    tenant_id: tenantId,
    expected_user_id: expectedUserId,
  })
}

export function listIMBindings() {
  return get<{ data: IMUserBinding[] }>('/api/v1/im/bindings')
}

export function deleteIMBinding(id: string) {
  return del<{ success: boolean }>(`/api/v1/im/bindings/${id}`)
}

export function getWeChatQRCode() {
  return post<{ data: WeChatQRCodeResult }>('/api/v1/system/admin/im-channels/wechat/qrcode')
}

export function pollWeChatQRCodeStatus(qrcode: string) {
  return post<{ data: WeChatQRCodeStatus }>('/api/v1/system/admin/im-channels/wechat/qrcode/status', { qrcode })
}
