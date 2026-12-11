import assert from 'node:assert/strict'
import test from 'node:test'
import { mergeActivity, toolActivityLabel, toolRows } from '../src/lib/activity.ts'

test('Ollama Cloud aliases share tool labels while local providers remain distinct', () => {
  assert.equal(toolActivityLabel('ollama_cloud', 'search'), 'ollama-search')
  assert.equal(toolActivityLabel('ollama-cloud', 'fetch'), 'ollama-fetch')
  assert.equal(toolActivityLabel('chromedp', 'fetch'), 'chromedp-fetch')
})

test('one search/fetch row sums multiple clients without changing model data', () => {
  const rows = toolRows([
    { source: 'a', operation: 'fetch', requests: 1, failed: 0 },
    { source: 'a', operation: 'search', requests: 2, failed: 1 },
    { source: 'b', operation: 'search', requests: 3, failed: 0 },
  ])
  assert.deepEqual(rows, [{ operation: 'search', requests: 5, failed: 1 }, { operation: 'fetch', requests: 1, failed: 0 }])
})

test('feed interleaves tools and model requests by time with independent ids', () => {
  const models = [{ id: 1, timestamp: '2026-12-11T00:00:02Z' }, { id: 2, timestamp: '2026-12-11T00:00:00Z' }]
  const tools = [{ id: 1, occurred_at: '2026-12-11T00:00:03Z', cost_usd: null }, { id: 2, occurred_at: '2026-12-11T00:00:01Z', cost_usd: 0 }]
  const feed = mergeActivity(models, tools)
  assert.deepEqual(feed.map(item => item.key), ['tool:1', 'model:1', 'tool:2', 'model:2'])
  assert.equal(feed[0].event.cost_usd, null)
  assert.equal(feed[2].event.cost_usd, 0)
  assert.equal(mergeActivity(models, tools, 2).length, 2)
  assert.equal(models[0].timestamp, '2026-12-11T00:00:02Z')
})
