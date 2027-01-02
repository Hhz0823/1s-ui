import type { LocalFleet } from './native'

export type ResourceFilter = 'all' | 'live' | 'error' | 'waiting' | 'unconfigured'
export type ResourceStatus = 'live' | 'error' | 'waiting' | 'unconfigured'
export type ResourceReason = 'live' | 'partial-error' | 'error' | 'paused' | 'pending' | 'loading' | 'read-error' | 'unconfigured'
export type SSHChannelState = 'none' | 'paused' | 'error' | 'connecting' | 'stale' | 'online'
export type AgentChannelState = 'none' | 'paused' | 'pending' | 'stale' | 'online'

export const resourceFilterOptions: readonly { value: ResourceFilter; label: string }[] = [
  { value: 'all', label: '资源采集：全部' },
  { value: 'live', label: '有效在线' },
  { value: 'error', label: '已配置但异常' },
  { value: 'waiting', label: '暂停/等待' },
  { value: 'unconfigured', label: '未配置' },
]

export interface ResourceReadState {
  loaded: boolean
  readError: boolean
}

export function fleetResourceReadState(
  fleet: Pick<LocalFleet, 'ssh_error' | 'receiver'> | undefined,
  fetchError?: string | boolean
): ResourceReadState {
  const loaded = Boolean(fleet)
  // desktop/receiver.go leaves address empty when receiver.json fails to load.
  const receiverReadError = Boolean(fleet?.receiver?.error && !fleet.receiver.address)
  const readError = Boolean(fetchError) || Boolean(fleet?.ssh_error) || receiverReadError
  return { loaded, readError }
}

export interface HostResourceState {
  configured: boolean
  live: boolean
  hasAnomaly: boolean
  hasPartialAnomaly: boolean
  anomalyChannels: ('SSH' | 'Agent')[]
  status: ResourceStatus
  reason: ResourceReason
}

/**
 * Classifies one server's resource collection state from sshStateOf / agentStateOf.
 * SSH + Agent always count as one server; network-only probe replies are never treated as live;
 * initial loading or config read errors never misclassify as unconfigured.
 */
export function classifyResourceHost(
  sshState: SSHChannelState,
  agentState: AgentChannelState,
  readState: ResourceReadState
): HostResourceState {
  const configured = sshState !== 'none' || agentState !== 'none'
  const live = sshState === 'online' || agentState === 'online'
  const anomalyChannels: ('SSH' | 'Agent')[] = []
  if (sshState === 'error' || sshState === 'stale') anomalyChannels.push('SSH')
  if (agentState === 'stale') anomalyChannels.push('Agent')
  const hasAnomaly = anomalyChannels.length > 0
  const hasPartialAnomaly = live && hasAnomaly

  if (live) {
    return { configured, live, hasAnomaly, hasPartialAnomaly, anomalyChannels, status: 'live', reason: hasPartialAnomaly ? 'partial-error' : 'live' }
  }
  if (hasAnomaly) {
    return { configured, live, hasAnomaly, hasPartialAnomaly, anomalyChannels, status: 'error', reason: 'error' }
  }
  if (configured) {
    const pending = sshState === 'connecting' || agentState === 'pending'
    return { configured, live, hasAnomaly, hasPartialAnomaly, anomalyChannels, status: 'waiting', reason: pending ? 'pending' : 'paused' }
  }
  if (!readState.loaded || readState.readError) {
    return { configured: false, live: false, hasAnomaly: false, hasPartialAnomaly: false, anomalyChannels, status: 'waiting', reason: readState.readError ? 'read-error' : 'loading' }
  }
  return { configured: false, live: false, hasAnomaly: false, hasPartialAnomaly: false, anomalyChannels, status: 'unconfigured', reason: 'unconfigured' }
}

export function matchesResourceFilter(
  resource: Pick<HostResourceState, 'status' | 'hasAnomaly'>,
  filter: ResourceFilter
): boolean {
  switch (filter) {
    case 'all': return true
    case 'live': return resource.status === 'live'
    case 'error': return resource.status === 'error' || resource.hasAnomaly
    case 'waiting': return resource.status === 'waiting'
    case 'unconfigured': return resource.status === 'unconfigured'
  }
}

export interface ResourceFilterCounts {
  all: number
  live: number
  error: number
  waiting: number
  unconfigured: number
  partialAnomaly: number
}

export function countResourceFilters<T extends { resource: Pick<HostResourceState, 'status' | 'hasAnomaly' | 'hasPartialAnomaly'> }>(
  rows: readonly T[]
): ResourceFilterCounts {
  const counts: ResourceFilterCounts = { all: rows.length, live: 0, error: 0, waiting: 0, unconfigured: 0, partialAnomaly: 0 }
  for (const { resource: r } of rows) {
    if (r.status === 'live') counts.live++
    if (r.status === 'error' || r.hasAnomaly) counts.error++
    if (r.status === 'waiting') counts.waiting++
    if (r.status === 'unconfigured') counts.unconfigured++
    if (r.hasPartialAnomaly) counts.partialAnomaly++
  }
  return counts
}
