import { writable } from 'svelte/store'
import type { ToolEvent } from '../lib/activity'

export const toolEvents = writable<ToolEvent[]>([])
export const toolError = writable('')
let sequence = 0
let controller: AbortController | undefined

export async function fetchTools(baseURL = '') {
  const request = ++sequence
  controller?.abort()
  controller = new AbortController()
  try {
    const response = await fetch(`${baseURL}/api/tool-usage?period=all&limit=100`, { signal: controller.signal, cache: 'no-store' })
    if (!response.ok) throw new Error(`HTTP ${response.status}`)
    const data = await response.json()
    if (request !== sequence) return
    toolEvents.set(data.events ?? [])
    toolError.set('')
  } catch (e) {
    if (request === sequence && !(e instanceof DOMException && e.name === 'AbortError')) {
      toolError.set(`Tool activity could not be refreshed (${e instanceof Error ? e.message : 'network error'}). Previous tool entries may be out of date.`)
    }
  }
}

export function stopToolFetch() { ++sequence; controller?.abort() }
