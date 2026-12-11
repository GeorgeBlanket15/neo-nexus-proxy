import type { Request } from '../stores/requests'

export interface ToolEvent {
  id: number
  event_id: string
  occurred_at: string
  source: string
  provider: string
  operation: 'search' | 'fetch'
  success: boolean
  status: number
  duration_ms: number
  error_code: string
  cost_usd: number | null
}

export interface ToolGroup {
  source: string
  provider: string
  operation: 'search' | 'fetch'
  requests: number
  succeeded: number
  failed: number
  avg_duration_ms: number
}

export function toolActivityLabel(provider: string, operation: string): string {
  return `${provider === 'ollama-cloud' || provider === 'ollama_cloud' ? 'ollama' : provider}-${operation}`
}

export function toolRows(groups: ToolGroup[]) {
  const rows = new Map<string, { operation: string; requests: number; failed: number }>()
  for (const group of groups) {
    const row = rows.get(group.operation) ?? { operation: group.operation, requests: 0, failed: 0 }
    row.requests += group.requests
    row.failed += group.failed
    rows.set(group.operation, row)
  }
  return [...rows.values()].sort((a, b) => a.operation === b.operation ? 0 : a.operation === 'search' ? -1 : 1)
}

export type ActivityItem =
  | { kind: 'model'; key: string; timestamp: string; request: Request }
  | { kind: 'tool'; key: string; timestamp: string; event: ToolEvent }

// Namespaced ids prevent collisions between the independent SQLite tables.
export function mergeActivity(requests: Request[], tools: ToolEvent[], limit = 100): ActivityItem[] {
  const items: ActivityItem[] = [
    ...requests.map(request => ({ kind: 'model' as const, key: `model:${request.id}`, timestamp: request.timestamp, request })),
    ...tools.map(event => ({ kind: 'tool' as const, key: `tool:${event.id}`, timestamp: event.occurred_at, event })),
  ]
  return items.sort((a, b) => Date.parse(b.timestamp) - Date.parse(a.timestamp) || a.key.localeCompare(b.key)).slice(0, limit)
}
