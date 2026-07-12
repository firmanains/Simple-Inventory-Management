import type { StockEvent } from '~/types/inventory'
import { wsURL } from '~/services/http'

export type ConnectionStatus = 'connecting' | 'connected' | 'reconnecting' | 'disconnected'

interface UseStockSocketOptions {
  onMessage: (event: StockEvent) => void
  // Called after a reconnect succeeds (not on the initial connect) — the
  // caller must refetch its REST state before trusting further events,
  // since events lost while disconnected are never replayed (PRD.md §8).
  onReconnected?: () => void
}

const MAX_BACKOFF_MS = 30_000
const BASE_BACKOFF_MS = 1_000

export function useStockSocket(options: UseStockSocketOptions) {
  const status = ref<ConnectionStatus>('connecting')

  let socket: WebSocket | null = null
  let reconnectAttempts = 0
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null
  let closedByCaller = false

  function backoffDelay(): number {
    return Math.min(BASE_BACKOFF_MS * 2 ** reconnectAttempts, MAX_BACKOFF_MS)
  }

  function scheduleReconnect() {
    reconnectAttempts += 1
    reconnectTimer = setTimeout(connect, backoffDelay())
  }

  function connect() {
    if (closedByCaller) return
    status.value = reconnectAttempts === 0 ? 'connecting' : 'reconnecting'

    socket = new WebSocket(wsURL())

    socket.addEventListener('open', () => {
      const wasReconnect = reconnectAttempts > 0
      reconnectAttempts = 0
      status.value = 'connected'
      if (wasReconnect) {
        options.onReconnected?.()
      }
    })

    socket.addEventListener('message', (evt) => {
      try {
        options.onMessage(JSON.parse(evt.data as string) as StockEvent)
      } catch {
        // Malformed payload — ignore, don't crash the dashboard over one bad frame.
      }
    })

    socket.addEventListener('close', () => {
      if (closedByCaller) return
      status.value = 'reconnecting'
      scheduleReconnect()
    })

    socket.addEventListener('error', () => {
      socket?.close()
    })
  }

  function disconnect() {
    closedByCaller = true
    if (reconnectTimer) clearTimeout(reconnectTimer)
    socket?.close()
  }

  onMounted(connect)
  onBeforeUnmount(disconnect)

  return { status: readonly(status) }
}
