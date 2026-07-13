import type { ItemStock, WarehouseStockRow, StockMovement, Paginated } from '~/types/inventory'
import { http } from './http'

export const stockService = {
  getItemStock: (itemId: string) => http.get<ItemStock>(`/api/items/${itemId}/stock`),
  getItemMovements: (itemId: string, page = 1, perPage = 20) =>
    http.get<Paginated<StockMovement>>(`/api/items/${itemId}/stock/movements`, { page, per_page: perPage }),
  getWarehouseStock: (warehouseId: string, page = 1, perPage = 20) =>
    http.get<Paginated<WarehouseStockRow>>(`/api/warehouses/${warehouseId}/stock`, { page, per_page: perPage }),
}
