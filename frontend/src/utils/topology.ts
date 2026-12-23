export interface TopoNode {
  kind: 'entry'|'exit'|'local'|'server'|'external'
  label: string
  protocol?: string
  online?: boolean
  server_id?: number
  region?: string
  group?: string
  managed?: boolean
  cpu?: number
  memory?: number
  last_seen?: number
}
export interface Path {
  id: string
  kind: 'dns'|'binding'|'pool'|'control'|'policy'|'manual'
  nodes: string[]
  state: string
  family?: string
  group?: string
  rtt_ms?: number
  entry_rtt_ms?: number
  exit_rtt_ms?: number
  connect_ms?: number
  at?: number
  limit?: number
  active?: number
  entry_active?: number
  probes?: number
  reason?: string
}
export interface Edge { id: string; path: string; from: string; to: string }
export interface Annotation {
  id: string
  from?: string
  to?: string
  note?: string
  level?: string
  hidden?: boolean
}
export interface Overlay { profile: string; revision: number; items: Annotation[] }
export interface Graph {
  nodes: Record<string,TopoNode>
  paths: Path[]
  edges: Edge[]
  sampled_at: number
}
export type Snapshot = Graph & {overlay: Overlay}
export type Row = Path & {noAnswer?: boolean; legs: (Edge & {meta?: Annotation})[]}
export type Tab = 'all'|'routes'|'pool'|'control'|'relations'|'issues'

export function topologyRows(snapshot: Snapshot, remotes: Record<string, Graph>, now: number) {
  const nodes = {...snapshot.nodes}
  const paths = [...snapshot.paths]
  const edges = [...snapshot.edges]
  for (const [server, remote] of Object.entries(remotes)) {
    if (!nodes[server]?.managed) continue
    Object.assign(nodes, remote.nodes)
    paths.push(...remote.paths)
    edges.push(...remote.edges)
  }
  const notes = new Map(snapshot.overlay.items.map(a => [a.id, a]))
  const rows = new Map<string, Row>()
  for (const path of paths) {
    const row: Row = {...path, legs: []}
    if (path.kind === 'dns' && path.at && now - path.at >= 60 && path.state !== 'disabled') {
      row.state = 'stale'
      row.family = undefined
    }
    rows.set(path.id, row)
  }
  // Evaluate availability before filtering. Viewing only failed legs must
  // never mark a domain down when it still has a healthy DNS answer.
  const answers = new Set(Array.from(rows.values()).filter(p=>p.kind==='dns'&&p.state==='selected').map(p=>p.nodes[0]))
  for (const p of rows.values()) {
    if(p.kind==='dns' && !answers.has(p.nodes[0]) && !['disabled','pending'].includes(p.state)) p.noAnswer=true
    if(p.kind==='pool' && p.at && now-p.at>=60 && (p.entry_active!=null || p.connect_ms!=null)){
      p.entry_active=undefined
      p.connect_ms=undefined
      if(p.state==='configured') p.state='stale'
    }
  }
  for (const e of edges) rows.get(e.path)?.legs.push({...e, meta: notes.get(e.id)})
  for (const a of snapshot.overlay.items) {
    if (!a.from || !a.to) continue
    const endpoints = [a.from, a.to]
    for (const id of endpoints) {
      if (id.startsWith('external:')) nodes[id] = {kind:'external', label:id.slice(9)}
    }
    const source = nodes[a.from]
    const down = source?.kind === 'server' && !source.online
    const impact = a.level === 'strong' ? 'affected' : 'degraded'
    rows.set(a.id, {id:a.id, kind:'manual', nodes:endpoints,
      state: endpoints.some(id => !nodes[id]) ? 'missing' : down ? impact : 'manual',
      legs:[{id:a.id, path:a.id, from:a.from, to:a.to, meta:a}]})
  }
  return {nodes, rows:Array.from(rows.values())}
}

export const issue = (row: Path) => ['failed','offline','full','stale','affected','degraded','missing','partial'].includes(row.state)
export const inTab = (row: Row, tab: Tab) => {
  switch (tab) {
    case 'all': return true
    case 'routes': return ['dns','binding','policy'].includes(row.kind)
    case 'issues': return issue(row)
    case 'relations': return row.legs.some(l => l.meta)
    default: return row.kind === tab
  }
}

// Branch only when BOTH endpoints are identical. Never join neighbors via a shared relay.
export function groupRows(rows: Row[]) {
  const groups = new Map<string, Row[]>()
  for (const row of rows) {
    const key = row.nodes.length === 3 ? JSON.stringify([row.kind,row.nodes[0],row.nodes[2]]) : row.id
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key)!.push(row)
  }
  return Array.from(groups.values())
}
export const related = (rows: Row[], id: string) => rows.filter(row => row.nodes.includes(id))


// A deep link may refer to a removed server or a different controller profile.
export function topologyServer(nodes: Graph['nodes'], value: unknown) {
  if (typeof value !== 'string' || !/^[1-9]\d*$/.test(value)) return ''
  const id = 'server:' + value
  return nodes[id]?.kind === 'server' ? id : ''
}
