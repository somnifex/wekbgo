// 收藏按用户持久化。服务端从登录上下文读取用户 ID，客户端只需传资源类型和资源 ID。

import { get, post, del } from '@/utils/request'

export type FavoriteResourceType = 'kb' | 'agent'

export interface FavoriteEntry {
  user_id: string

  resource_type: FavoriteResourceType
  resource_id: string
  /** ISO timestamp from the server (created_at column). */
  created_at: string
}

export function listFavorites(type: FavoriteResourceType) {
  return get<{ success: boolean; data: FavoriteEntry[] }>(
    `/api/v1/user/favorites?type=${encodeURIComponent(type)}`
  )
}

export function addFavorite(type: FavoriteResourceType, id: string) {
  return post('/api/v1/user/favorites', { type, id })
}

export function removeFavorite(type: FavoriteResourceType, id: string) {
  return del(`/api/v1/user/favorites/${encodeURIComponent(type)}/${encodeURIComponent(id)}`)
}
