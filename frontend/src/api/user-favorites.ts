// API client for per-user starred resources (DB-backed; see migration
// 000047 and internal/handler/user_resource_favorite.go).
//

// pair from the auth context — these helpers therefore never pass user_id

// right namespace.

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
