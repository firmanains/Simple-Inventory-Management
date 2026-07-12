import type { Item } from '~/types/inventory'
import { http } from './http'

export const itemService = {
  list: () => http.get<Item[]>('/api/items'),
}
