import assert from 'node:assert/strict'
import test from 'node:test'
import { computed, nextTick, ref } from 'vue'
import { useMonitorPage } from '../src/utils/monitorPage.ts'
import {
  classifyResourceHost,
  countResourceFilters,
  fleetResourceReadState,
  matchesResourceFilter,
  resourceFilterOptions,
} from '../src/desktop/fleetResource.ts'

const READY = { loaded: true, readError: false }

test('SSH and Agent on one host deduplicate into a single server status', () => {
  const rows = [
    { resource: classifyResourceHost('online', 'online', READY) },
    { resource: classifyResourceHost('error', 'stale', READY) },
    { resource: classifyResourceHost('paused', 'pending', READY) },
    { resource: classifyResourceHost('paused', 'paused', READY) },
  ]
  assert.deepEqual(countResourceFilters(rows), { all: 4, live: 1, error: 1, waiting: 2, unconfigured: 0, partialAnomaly: 0 })
  assert.equal(rows[0].resource.status, 'live')
  assert.deepEqual(rows[1].resource.anomalyChannels, ['SSH', 'Agent'])
  assert.equal(rows[2].resource.reason, 'pending')
  assert.equal(rows[3].resource.reason, 'paused')
})

test('dual-channel live + failing host stays usable (有效在线) and locatable in 已配置但异常', () => {
  const sshLiveAgentStale = classifyResourceHost('online', 'stale', READY)
  const agentLiveSshErr = classifyResourceHost('error', 'online', READY)
  const agentLiveSshStale = classifyResourceHost('stale', 'online', READY)
  const sshLiveAgentPaused = classifyResourceHost('online', 'paused', READY)

  for (const r of [sshLiveAgentStale, agentLiveSshErr, agentLiveSshStale]) {
    assert.equal(r.status, 'live')
    assert.equal(r.hasPartialAnomaly, true)
    assert.equal(matchesResourceFilter(r, 'live'), true)
    assert.equal(matchesResourceFilter(r, 'error'), true)
    assert.equal(matchesResourceFilter(r, 'waiting'), false)
    assert.equal(matchesResourceFilter(r, 'unconfigured'), false)
  }
  assert.deepEqual(sshLiveAgentStale.anomalyChannels, ['Agent'])
  assert.deepEqual(agentLiveSshErr.anomalyChannels, ['SSH'])

  assert.equal(sshLiveAgentPaused.status, 'live')
  assert.equal(matchesResourceFilter(sshLiveAgentPaused, 'error'), false)
  assert.equal(matchesResourceFilter(sshLiveAgentPaused, 'waiting'), false)

  const items = [
    { resource: sshLiveAgentStale },
    { resource: agentLiveSshErr },
    { resource: sshLiveAgentPaused },
    { resource: classifyResourceHost('error', 'none', READY) },
    { resource: classifyResourceHost('none', 'none', READY) },
  ]
  const counts = countResourceFilters(items)
  assert.deepEqual(counts, { all: 5, live: 3, error: 3, waiting: 0, unconfigured: 1, partialAnomaly: 2 })
  assert.equal(counts.live + counts.error + counts.waiting + counts.unconfigured - counts.partialAnomaly, counts.all)
})

test('network-only hosts, loading state and config read failures follow strict classification rules', () => {
  // Network-only host (no SSH/Agent) when loaded cleanly -> unconfigured, never live
  const netOnly = classifyResourceHost('none', 'none', READY)
  assert.equal(netOnly.status, 'unconfigured')
  assert.equal(netOnly.live, false)
  assert.equal(matchesResourceFilter(netOnly, 'live'), false)
  assert.equal(matchesResourceFilter(netOnly, 'unconfigured'), true)

  // Initial loading (fleet undefined) -> waiting/loading, never unconfigured
  const loadingState = fleetResourceReadState(undefined, '')
  assert.deepEqual(loadingState, { loaded: false, readError: false })
  const loadingHost = classifyResourceHost('none', 'none', loadingState)
  assert.equal(loadingHost.status, 'waiting')
  assert.equal(loadingHost.reason, 'loading')
  assert.equal(matchesResourceFilter(loadingHost, 'unconfigured'), false)

  // Initial RPC failure -> waiting/read-error, never unconfigured
  const rpcErrState = fleetResourceReadState(undefined, 'IPC timeout')
  assert.deepEqual(rpcErrState, { loaded: false, readError: true })
  assert.equal(classifyResourceHost('none', 'none', rpcErrState).reason, 'read-error')

  // ssh_error on loaded fleet -> unknown hosts stay waiting/read-error, known Agent stays live
  const sshErrState = fleetResourceReadState({ ssh_error: 'SSH 配置无法读取', receiver: { active: true, address: '100.64.0.1', choices: [], error: '', agents: {} } })
  assert.equal(classifyResourceHost('none', 'none', sshErrState).status, 'waiting')
  assert.equal(classifyResourceHost('none', 'none', sshErrState).reason, 'read-error')
  assert.equal(classifyResourceHost('none', 'online', sshErrState).status, 'live')

  // receiver.json read error (empty address + error) -> never misclassified as unconfigured
  const recvErrState = fleetResourceReadState({ ssh_error: '', receiver: { active: false, address: '', choices: [], error: '接收设置无法读取', agents: {} } })
  assert.equal(classifyResourceHost('none', 'none', recvErrState).status, 'waiting')
  assert.equal(classifyResourceHost('online', 'none', recvErrState).status, 'live')

  // Loaded receiver with non-empty address that later disconnected -> config is valid
  const recvStoppedState = fleetResourceReadState({ ssh_error: '', receiver: { active: false, address: '100.64.0.1', choices: [], error: '接收地址已断开', agents: {} } })
  assert.deepEqual(recvStoppedState, { loaded: true, readError: false })
  assert.equal(classifyResourceHost('none', 'paused', recvStoppedState).status, 'waiting')
  assert.equal(classifyResourceHost('none', 'none', recvStoppedState).status, 'unconfigured')
})

test('dozens of hosts: faceted counts, composition and useMonitorPage pagination stay consistent', async () => {
  const states = [
    ['online', 'none'],   // live
    ['none', 'online'],   // live
    ['online', 'online'], // live (deduped)
    ['online', 'stale'],  // live + partial anomaly
    ['error', 'online'],  // live + partial anomaly
    ['error', 'none'],    // error
    ['none', 'stale'],    // error
    ['paused', 'none'],   // waiting
    ['connecting', 'none'], // waiting
    ['none', 'pending'],  // waiting
    ['none', 'none'],     // unconfigured (probing)
    ['none', 'none'],     // unconfigured (not probing)
  ]
  const rows = Array.from({ length: 36 }, (_, i) => {
    const [sshState, agentState] = states[i % states.length]
    const kind = i % states.length
    return {
      id: i + 1,
      region: i % 2 === 0 ? 'JP' : 'US',
      reply: kind !== 5 && kind !== 6,
      probing: kind !== 11,
      resource: classifyResourceHost(sshState, agentState, READY),
    }
  })

  const region = ref('')
  const monitorFilter = ref('all')
  const resourceFilter = ref('all')
  const scoped = computed(() => rows.filter(r => !region.value || r.region === region.value))
  const resourceBase = computed(() =>
    scoped.value.filter(r =>
      monitorFilter.value === 'reply' ? r.reply
        : monitorFilter.value === 'network' ? r.probing && r.resource.status === 'unconfigured'
          : true
    )
  )
  const resourceCounts = computed(() => countResourceFilters(resourceBase.value))
  const visible = computed(() => resourceBase.value.filter(r => matchesResourceFilter(r.resource, resourceFilter.value)))
  const { page, pages, range, pageItems } = useMonitorPage(visible, [region, monitorFilter, resourceFilter])

  // 36 hosts = 3 repetitions of 12 patterns
  assert.deepEqual(resourceCounts.value, { all: 36, live: 15, error: 12, waiting: 9, unconfigured: 6, partialAnomaly: 6 })
  assert.equal(pages.value, 2)
  page.value = 2
  assert.equal(range.value, '25–36 / 36')
  assert.equal(pageItems.value.length, 12)

  // Every resource filter resets page to 1 and matches its exact count
  for (const next of ['live', 'error', 'waiting', 'unconfigured', 'all']) {
    page.value = 2
    resourceFilter.value = next
    await nextTick()
    assert.equal(page.value, 1)
    assert.equal(visible.value.length, resourceCounts.value[next])
  }
  assert.deepEqual(resourceFilterOptions.map(o => o.value), ['all', 'live', 'error', 'waiting', 'unconfigured'])

  // Compose region + network-only + resource filter, then clear
  region.value = 'JP'
  monitorFilter.value = 'network'
  resourceFilter.value = 'unconfigured'
  await nextTick()
  assert.equal(visible.value.length, resourceCounts.value.unconfigured)
  assert.ok(visible.value.every(r => r.region === 'JP' && r.probing && r.resource.status === 'unconfigured'))

  region.value = ''
  monitorFilter.value = 'all'
  resourceFilter.value = 'all'
  await nextTick()
  assert.equal(visible.value.length, 36)
  assert.equal(page.value, 1)
})
