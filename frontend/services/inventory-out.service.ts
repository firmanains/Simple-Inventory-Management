import type { InventoryOut, InventoryOutInput, DocumentFilter, Paginated } from '~/types/inventory'
import { http } from './http'

const BASE = '/api/inventory-outs'

export const inventoryOutService = {
  list: (filter: DocumentFilter) => http.get<Paginated<InventoryOut>>(BASE, filter as Record<string, unknown>),
  get: (id: string) => http.get<InventoryOut>(`${BASE}/${id}`),
  create: (payload: InventoryOutInput) => http.post<InventoryOut>(BASE, payload),
  update: (id: string, payload: InventoryOutInput) => http.put<InventoryOut>(`${BASE}/${id}`, payload),
  remove: (id: string) => http.del<void>(`${BASE}/${id}`),
  post: (id: string) => http.post<InventoryOut>(`${BASE}/${id}/post`),
  cancel: (id: string) => http.post<InventoryOut>(`${BASE}/${id}/cancel`),
}
