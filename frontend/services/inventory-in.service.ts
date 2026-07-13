import type { InventoryIn, InventoryInInput, DocumentFilter, Paginated } from '~/types/inventory'
import { http } from './http'

const BASE = '/api/inventory-ins'

export const inventoryInService = {
  list: (filter: DocumentFilter) => http.get<Paginated<InventoryIn>>(BASE, filter as Record<string, unknown>),
  get: (id: string) => http.get<InventoryIn>(`${BASE}/${id}`),
  create: (payload: InventoryInInput) => http.post<InventoryIn>(BASE, payload),
  update: (id: string, payload: InventoryInInput) => http.put<InventoryIn>(`${BASE}/${id}`, payload),
  remove: (id: string) => http.del<void>(`${BASE}/${id}`),
  post: (id: string) => http.post<InventoryIn>(`${BASE}/${id}/post`),
  cancel: (id: string) => http.post<InventoryIn>(`${BASE}/${id}/cancel`),
}
