export type Engine = 'sing-box' | 'xray'
export type FlowRule = Record<string, any>
export type RuleDraft = {
  inbound: string[], network: string, match: string, targets: string,
  ports: string, action: string, outbound: string
}

export function values(value: unknown): string[] {
  return value == null || value === '' ? [] : (Array.isArray(value) ? value : [value]).map(String)
}

const split = (s: string) => [...new Set(s.trim().split(/[\s,，;；]+/).filter(Boolean))]

export function validIP(s: string) {
  const [host, mask, rest] = s.split('/')
  if (rest !== undefined || mask !== undefined && !/^(0|[1-9]\d{0,2})$/.test(mask)) return false
  if (host.includes(':')) {
    if (!/^[\da-f:.]+$/i.test(host) || Number(mask) > 128) return false
    try { return new URL('http://[' + host + ']/').hostname.endsWith(']') } catch { return false }
  }
  return !(Number(mask) > 32) && host.split('.').length === 4 &&
    host.split('.').every(p => /^(0|[1-9]\d{0,2})$/.test(p) && Number(p) <= 255)
}

export function simpleRule(r: FlowRule) {
  return Object.keys(r).every(k => ['inbound','network','port','port_range','domain','domain_suffix','ip_cidr','action','outbound'].includes(k)) &&
    ['route','reject','direct'].includes(r.action) && values(r.network).length <= 1 &&
    (!r.network || ['tcp','udp'].includes(values(r.network)[0])) &&
    ['domain','domain_suffix','ip_cidr'].filter(k=>r[k]).length <= 1
}

export function draftFromRule(r: FlowRule): RuleDraft {
  const match = ['domain','domain_suffix','ip_cidr'].find(k=>r[k]) || ''
  return {inbound: values(r.inbound),network: values(r.network)[0] || '', match,
    targets: values(r[match]).join('\n'), ports: [...values(r.port),...values(r.port_range).map(s=>s.replace(':','-'))].join(', '),
    action:r.action ?? 'route', outbound:r.outbound || ''}
}

export function composeRule(d: RuleDraft, engine:Engine, entries:string[], exits:string[]) {
  const r: FlowRule = {action:d.action}
  if ((engine === 'xray' && !d.inbound.length) || d.inbound.some(tag=>!entries.includes(tag))) return {issue:'needEntry'}
  if (d.inbound.length) r.inbound = [...d.inbound]
  if (d.network) r.network = [d.network]
  if (d.action === 'route') {
    if (!exits.includes(d.outbound)) return {issue:'needExit'}
    r.outbound = d.outbound
  }
  if (d.match) {
    const targets = split(d.targets.toLowerCase())
    if (!targets.length) return {issue:'needTarget'}
    if (d.match === 'ip_cidr') {
      if (!targets.every(validIP)) return {issue:'badIP'}
    } else if (!targets.every(host => host.length <= 253 && !/^[\d.]+$/.test(host) &&
      host.split('.').every(p=>/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(p)))) return {issue:'badHost'}
    r[d.match] = targets
  }
  const ports:number[] = [], ranges:string[] = []
  for (const p of split(d.ports)) {
    const m = /^(\d{1,5})(?:[-:](\d{1,5}))?$/.exec(p)
    if (!m || +m[1]<1 || +m[1]>65535 || m[2] && (+m[2]<+m[1] || +m[2]>65535)) return {issue:'badPorts'}
    if (m[2]) ranges.push(`${+m[1]}:${+m[2]}`)
    else ports.push(+m[1])
  }
  if (ports.length) r.port=ports
  if (ranges.length) r.port_range=ranges
  return {rule:r}
}

export function refs(r:FlowRule,key:string):string[] {
  if (Array.isArray(r?.rules)) return r.rules.flatMap((child:FlowRule)=>refs(child,key))
  return values(r?.[key])
}

// Build once per inventory change. Count explicit rule references only.
export function ruleLinks(rules:FlowRule[],key:'inbound'|'outbound') {
  const links = new Map<string,number[]>()
  rules.forEach((rule,i)=>{
    const tags = key==='inbound' ? refs(rule,key) : values(rule.outbound)
    for (const tag of new Set(tags)) {
      if (!links.has(tag)) links.set(tag,[])
      links.get(tag)!.push(i+1)
    }
  })
  return links
}

// Walk backwards from the edited exit. Groups and dial detours share the same namespace.
export function blockedExits(rows:FlowRule[], own:string) {
  const parents = new Map<string,string[]>()
  for (const row of rows) {
    for (const tag of [...values(row.outbounds), ...values(row.detour)]) {
      if (!parents.has(tag)) parents.set(tag,[])
      parents.get(tag)!.push(row.tag)
    }
  }
  const blocked = new Set<string>()
  if (own) blocked.add(own)
  for (const tag of blocked) for (const name of parents.get(tag) || []) blocked.add(name)
  return blocked
}

export function inspectRules(rules: FlowRule[], entries:string[], exits:string[], sets:string[], actionKeys:string[]) {
  const seen = new Map<string,number>()
  const ins=new Set(entries), outs=new Set(exits), rs=new Set(sets)
  let caught = 0
  return rules.map((rule,i)=>{
    const issue = refs(rule,'inbound').find(tag=>!ins.has(tag)) ? 'needEntry'
      : ((rule.action ?? 'route')==='route' || rule.outbound) && !outs.has(rule.outbound) ? 'needExit'
      : refs(rule,'rule_set').find(tag=>!rs.has(tag)) ? 'needSet' : ''
    const keys = Object.keys(rule).filter(k=>k==='invert' ? rule.invert : !actionKeys.includes(k)).sort()
    const signature = JSON.stringify(keys.map(key=>[key,rule[key]]))
    const covered = caught || seen.get(signature)
    if (['route','direct','reject','hijack-dns'].includes(rule.action ?? 'route')) {
      if (!keys.length && !caught) caught = i+1
      if (!seen.has(signature)) seen.set(signature,i+1)
    }
    return {issue,covered}
  })
}

function record(v:unknown):v is FlowRule {
  return !!v && typeof v==='object' && !Array.isArray(v)
}

// Validate the container and fields displayed by the panel before rendering
// an import. The complete sing-box schema is checked by the embedded core.
export function validRule(r:unknown,engine:Engine,depth=0):boolean {
  if (!record(r) || depth>24 || !Object.keys(r).length) return false
  if (engine==='xray') {
    const keys=['action','outbound','inbound','network','domain','domain_suffix','ip_cidr','port','port_range']
    if (!Object.keys(r).every(k=>keys.includes(k)) || !['route','direct','reject'].includes(r.action) ||
      !Array.isArray(r.inbound) || !r.inbound.length ||
      (r.action==='route' ? !r.outbound : !!r.outbound) || (r.ip_cidr?.length && (r.domain?.length||r.domain_suffix?.length))) return false
    for (const k of keys.slice(2)) {
      if (k in r && (!Array.isArray(r[k]) || !r[k].every((item:unknown)=> k==='port'
        ? typeof item==='number' && Number.isInteger(item) && item>0 && item<=65535 : typeof item==='string' && item.length>0))) return false
    }
    if (r.network?.length && (r.network.length!==1 || !['tcp','udp'].includes(r.network[0]))) return false
  }
  if (['action','outbound','type','mode'].some(k=>k in r && typeof r[k]!=='string')) return false
  if (r.type==='logical' || 'rules' in r) {
    return r.type==='logical' && ['and','or'].includes(r.mode) && Array.isArray(r.rules) &&
      r.rules.length>0 && r.rules.every((child:unknown)=>validRule(child,engine,depth+1))
  }
  return true
}

export function ruleBlock(input:unknown,engine:Engine) {
  if (!record(input) || input.core && input.core!==engine) return null
  const block=input.route ?? input
  if (!record(block) || (!Array.isArray(block.rules) && !Array.isArray(block.rule_set))) return null
  if (engine==='xray' && (input.core!=='xray'||'rule_set' in block||'final' in block||block.rules?.length>512)) return null
  if ('rules' in block && (!Array.isArray(block.rules)||!block.rules.every((r:unknown)=>validRule(r,engine)))) return null
  if ('rule_set' in block && (!Array.isArray(block.rule_set) || !block.rule_set.every((rs:unknown)=>record(rs) && typeof rs.tag==='string' && rs.tag.trim()))) return null
  if ('final' in block && typeof block.final!=='string') return null
  return {rules:block.rules, rule_set:block.rule_set, final:block.final}
}
