import type { Warehouse } from '~/types/inventory'
import { http } from './http'

export const warehouseService = {
  list: () => http.get<Warehouse[]>('/api/warehouses'),
}
