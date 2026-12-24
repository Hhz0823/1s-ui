import { watch } from 'vue'
import catalog from '../../../backend/service/quick_add_protocols.json' with { type: 'json' }

// Derive both selectors from the same catalog the backend validates.
const coreNames = { 'sing-box': 'sing-box', xray: 'Xray-core', hysteria2: 'Hysteria 2' }
const catalogEntries = Object.entries(catalog) as [keyof typeof catalog, string[]][]
const labels = [...new Set([...catalog['sing-box'], ...catalog.xray])]
export const quickProtocols = labels.map(title => ({
  title, value: title.toLowerCase(),
  cores: catalogEntries.filter(([, supported]) => supported.includes(title))
    .map(([value]) => ({ title: coreNames[value], value })),
}))
export const configurableProtocols = quickProtocols.filter(item => item.cores.length > 1)
export const coreSetting = (protocol: string) => 'nodeCore.' + protocol
export const factoryCore = (protocol: string) => protocol === 'hysteria2' ? 'hysteria2' : 'sing-box'
export const fullCores = Object.keys(coreNames)
export const coreLabel = (core: string) => coreNames[core as keyof typeof coreNames] ?? core

// No credentials are reused between newly opened dialogs.
export function hyDraft(password: string): Record<string,any> {
  return {obfs:{type:'salamander',password}}
}

export function hyPayload(hy: Record<string,any>) {
  return {obfs:hy.obfs ?? {type:'none'}, hop_ports:hy.hop_ports, hop_interval_seconds:hy.hop_interval_seconds}
}

export type QuickAddCreatedItem = {
  id: number
  tag: string
  port: number
  client_id?: number
  client_name?: string
  link?: string
}

export type QuickAddResponse = {
  revision?: number
  created?: QuickAddCreatedItem[]
  remaining?: number
  failed_port?: number
  partial_error?: string
}

export function quickAddPartialInfo(result: QuickAddResponse | null | undefined, requestedCount: number, requestedPort: number) {
  const created = Array.isArray(result?.created) ? result!.created : []
  const reportedRemaining = Math.floor(Number(result?.remaining) || 0)
  const partialError = String(result?.partial_error || '').trim()
  const remaining = reportedRemaining > 0
    ? reportedRemaining
    : Math.max(0, requestedCount - created.length)
  const isPartial = remaining > 0 && (Boolean(partialError) || reportedRemaining > 0 || Array.isArray(result?.created))
  const reportedFailedPort = Math.floor(Number(result?.failed_port) || 0)
  let retryPort = requestedPort
  if (reportedFailedPort >= 1 && reportedFailedPort <= 65535) {
    retryPort = reportedFailedPort
  } else if (created.length > 0) {
    const maxPort = Math.max(...created.map(item => Math.floor(Number(item.port) || 0)))
    if (maxPort >= 1 && maxPort <= 65535) {
      retryPort = maxPort >= 65535 ? 1 : maxPort + 1
    }
  }
  return { created, remaining, partialError, isPartial, retryPort }
}

export function compatibleCores(protocol: string, available: string[] = fullCores) {
  return quickProtocols.find(item => item.value === protocol)?.cores.filter(c => available.includes(c.value)) ?? []
}

export function preferredCore(protocol: string, saved: Record<string, string>, available: string[] = fullCores) {
  const preferred = saved[protocol] || factoryCore(protocol)
  const supported = compatibleCores(protocol, available)
  return supported.find(c => c.value === preferred)?.value ?? supported[0]?.value
}

export function useQuickAddDraft(form: () => {
  core_type: string, protocol: string, vless: { variant: string }, advanced: Record<string, unknown>
}) {
  const drafts = new Map<string, Record<string, unknown>>()
  watch(() => {
    const { core_type, protocol, vless } = form()
    return [core_type, protocol, protocol === 'vless' ? vless.variant : ''].join('/')
  }, (key, previous) => {
    drafts.set(previous, form().advanced)
    form().advanced = drafts.get(key) ?? {}
  })
  return () => { drafts.clear(); form().advanced = {} }
}
