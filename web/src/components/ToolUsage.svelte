<script lang="ts">
  import { onMount } from 'svelte'
  import { toolUsageRevision } from '../stores/requests'

  type ToolEvent = { id: number; occurred_at: string; source: string; provider: string;
    operation: string; success: boolean; status: number; duration_ms: number; error_code: string }
  type Group = { source: string; provider: string; operation: string; requests: number;
    succeeded: number; failed: number; avg_duration_ms: number }
  let events: ToolEvent[] = []
  let groups: Group[] = []
  let period = 'today'
  let operation = ''
  let loading = true
  let error = ''
  let mounted = false
  let sequence = 0
  let controller: AbortController | undefined

  async function load() {
    const request = ++sequence
    controller?.abort()
    controller = new AbortController()
    loading = true
    try {
      const query = new URLSearchParams({ period, operation })
      const response = await fetch(`/api/tool-usage?${query}`, { signal: controller.signal, cache: 'no-store' })
      if (!response.ok) throw new Error(`The server returned HTTP ${response.status}. Try refreshing.`)
      const data = await response.json()
      if (request !== sequence) return
      events = data.events ?? []
      groups = data.groups ?? []
      error = ''
    } catch (e) {
      if (request === sequence && !(e instanceof DOMException && e.name === 'AbortError')) {
        error = e instanceof Error ? e.message : 'Could not load tool activity. Try refreshing.'
      }
    } finally {
      if (request === sequence) loading = false
    }
  }

  $: total = groups.reduce((n, g) => n + g.requests, 0)
  $: failures = groups.reduce((n, g) => n + g.failed, 0)
  $: latency = total ? groups.reduce((n, g) => n + g.requests * g.avg_duration_ms, 0) / total : 0
  $: if (mounted) { period; operation; load() }

  onMount(() => {
    mounted = true
    let first = true
    const unsubscribe = toolUsageRevision.subscribe(() => {
      if (!first) load()
      first = false
    })
    const timer = setInterval(load, 15000)
    return () => { mounted = false; controller?.abort(); clearInterval(timer); unsubscribe() }
  })
</script>

<section class="tools" aria-labelledby="tools-title" aria-busy={loading}>
  <div class="head">
    <div><h2 id="tools-title">Search &amp; fetch activity</h2>
      <p>Reported by connected apps. Separate from model tokens and provider billing.</p></div>
    <button type="button" on:click={load} disabled={loading}>{loading ? 'Loading…' : 'Refresh tools'}</button>
  </div>
  <div class="filters">
    <label>Period<select bind:value={period}>
      <option value="today">Today (UTC)</option><option value="week">Last 7 days</option>
      <option value="month">Last 30 days</option><option value="all">All time</option>
    </select></label>
    <label>Operation<select bind:value={operation}>
      <option value="">Search and fetch</option><option value="search">Search</option><option value="fetch">Fetch</option>
    </select></label>
  </div>
  {#if error}<div class="error" role="alert">{error} Previous results may be out of date.</div>{/if}
  <div class="summary" aria-live="polite">
    <div><b>{total}</b><span>Tool calls</span></div>
    <div><b>{total - failures}</b><span>Succeeded</span></div>
    <div><b>{failures}</b><span>Failed</span></div>
    <div><b>{Math.round(latency)} ms</b><span>Average duration</span></div>
  </div>
  {#if !events.length && !loading && !error}
    <p class="empty">No tool activity recorded for this selection. Connect an app that reports search and fetch operations to see them here.</p>
  {:else if events.length}
    <ul class="groups" aria-label="Tool totals by app, provider and operation">
      {#each groups as group (group.source + '/' + group.provider + '/' + group.operation)}
        <li><strong>{group.source}</strong><span>{group.provider} · {group.operation}</span>
          <span>{group.requests} calls · {group.failed} failed</span></li>
      {/each}
    </ul>
    <h3>Recent tool calls <span>(up to 100)</span></h3>
    <ol class="events">
      {#each events as event (event.id)}
        <li>
          <div class="identity"><strong>{event.operation === 'search' ? 'Search' : 'Fetch'}</strong>
            <span>{event.source} · {event.provider}</span></div>
          <div class="outcome" class:failed={!event.success}>
            {event.success ? 'Succeeded' : 'Failed'}{event.status ? ` · HTTP ${event.status}` : ''}
            {event.error_code ? ` · ${event.error_code}` : ''}
          </div>
          <span>{event.duration_ms} ms</span>
          <time datetime={event.occurred_at}>{new Date(event.occurred_at).toLocaleString()}</time>
        </li>
      {/each}
    </ol>
  {:else if loading}<p class="empty" role="status">Loading tool activity…</p>{/if}
</section>

<style>
  .tools { margin: 24px 0; padding: 18px; border: 1px solid #293247; border-radius: 12px; background: #0c1120; color: #dce5f4; }
  .head, .filters { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
  .head { justify-content: space-between; }
  h2 { font-size: 16px; margin: 0; } h3 { font-size: 13px; margin: 20px 0 10px; }
  p, h3 span, .identity span, time, .summary span, .groups span { color: #b0bed4; }
  p { line-height: 1.6; margin: 6px 0 12px; font-size: 12px; }
  button, select { background: #182238; color: #eef4ff; border: 1px solid #607493; border-radius: 7px; min-height: 44px; padding: 8px 12px; font: inherit; max-width: 100%; }
  button { cursor: pointer; } button:disabled { opacity: .7; cursor: wait; }
  button:focus-visible, select:focus-visible { outline: 2px solid #aebeff; outline-offset: 3px; }
  .filters { margin: 12px 0; } label { display: grid; gap: 5px; font-size: 12px; }
  .summary { display: grid; grid-template-columns: repeat(auto-fit, minmax(110px, 1fr)); gap: 12px; margin: 16px 0; }
  .summary div { display: grid; gap: 6px; } .summary b { font-size: 20px; } .summary span { font-size: 12px; }
  .empty { padding: 14px 0; } .error { color: #ffc2c2; padding: 12px; background: #371c28; border-radius: 6px; }
  ul, ol { list-style: none; padding: 0; margin: 0; }
  .groups li { display: flex; flex-wrap: wrap; gap: 8px 16px; padding: 8px 0; font-size: 12px; overflow-wrap: anywhere; }
  .events li { display: grid; grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) auto; gap: 8px 16px; padding: 14px 0; border-top: 1px solid #293247; font-size: 12px; overflow-wrap: anywhere; }
  .identity { display: grid; gap: 5px; } time { grid-column: 1 / -1; } .outcome { color: #8de5bc; } .failed { color: #ffc2c2; }
  @media (max-width: 500px) { .tools { padding: 12px; } .events li { grid-template-columns: minmax(0, 1fr); } .filters label { width: 100%; } .head button { width: 100%; } }
</style>
