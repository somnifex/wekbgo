import { del, get, post, put } from '@/utils/request'
import type { ModelConfig } from '@/api/model'

export interface ModelChannel {
  id: string
  name: string
  provider: string
  source: 'remote' | 'local'
  base_url?: string
  extra_config?: Record<string, string>
  model_count: number
  credentials?: Record<string, { configured: boolean }>
  header_names?: string[]
  is_builtin?: boolean
  status: 'active' | 'disabled'
  updated_at?: string
}

export type ModelChannelInput = Pick<ModelChannel, 'name' | 'provider' | 'source' | 'base_url' | 'extra_config' | 'status'> & {
  api_key?: string
  app_secret?: string
  custom_headers?: Record<string, string>
}
export type ChannelModelInput = Pick<ModelConfig, 'name' | 'type' | 'display_name'> & Partial<Pick<ModelConfig, 'parameters'>>
export interface ChannelBatchResult { index: number; model?: ModelConfig; error?: string }

function dataOf<T>(response: { success?: boolean; message?: string; data?: T }): T {
  if (response.success === false) throw new Error(response.message)
  return response.data as T
}
const path = (id: string) => '/api/v1/model-channels/' + encodeURIComponent(id)
export async function listModelChannels(): Promise<ModelChannel[]> {
  return dataOf(await get('/api/v1/model-channels'))
}
export async function createModelChannel(input: ModelChannelInput): Promise<ModelChannel> {
  return dataOf(await post('/api/v1/model-channels', input))
}
export async function updateModelChannel(id: string, input: Partial<ModelChannelInput>): Promise<ModelChannel> {
  return dataOf(await put(path(id), input))
}
export async function deleteModelChannel(id: string): Promise<void> {
  dataOf(await del(path(id)))
}
export async function listChannelModels(id: string): Promise<{ channel: ModelChannel; models: ModelConfig[] }> {
  return dataOf(await get(path(id) + '/models'))
}
export async function addChannelModels(id: string, models: ChannelModelInput[]): Promise<ChannelBatchResult[]> {
  return dataOf(await post(path(id) + '/models', { models }))
}
export async function testModelChannel(id: string): Promise<void> {
  dataOf(await post(path(id) + '/test', {}))
}
