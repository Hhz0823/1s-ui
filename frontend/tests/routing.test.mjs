import assert from 'node:assert/strict'
import test from 'node:test'
import {blockedExits,composeRule,draftFromRule,inspectRules,ruleBlock,ruleLinks,validRule} from '../src/utils/routing.ts'
import {createOutbound} from '../src/types/outbounds.ts'

const base={inbound:['web'],network:'tcp',match:'domain_suffix',targets:'example.org，Example.NET\nexample.org',ports:'443, 8000-8100',action:'route',outbound:'manual'}
const make=(patch={},engine='sing-box')=>composeRule({...base,...patch},engine,['web'],['manual'])
test('common forms preserve tags, exact port types and both IPv4 and IPv6 CIDRs',()=>{
  const {rule}=make()
  assert.deepEqual(rule,{inbound:['web'],network:['tcp'],domain_suffix:['example.org','example.net'],port:[443],port_range:['8000:8100'],action:'route',outbound:'manual'})
  assert.deepEqual(make(draftFromRule(rule)).rule,rule)
  assert.deepEqual(make({match:'ip_cidr',targets:'192.0.2.0/24, 2001:db8::/32'}).rule.ip_cidr,['192.0.2.0/24','2001:db8::/32'])
  assert.equal(make({inbound:[]},'xray').issue,'needEntry')
  assert.equal(make({inbound:['other']}).issue,'needEntry')
  assert.equal(make({outbound:'gone'}).issue,'needExit')
  assert.equal(make({action:'reject'}).rule.outbound,undefined)
  for(const ports of ['0','65536','90:80','1-65536','80x','-1']) assert.equal(make({ports}).issue,'badPorts')
  for(const targets of ['300.0.0.1','192.0.2.0/33','10.0.0.1/','::1/129',':::/1','10.0.0.1/1/2'])assert.equal(make({match:'ip_cidr',targets}).issue,'badIP')
  for(const targets of ['https://example.org','10.0.0.1','a..b','*.example.net','-test'])assert.equal(make({targets}).issue,'badHost')
})
test('rule links include logical children once and report stale references and shadowing',()=>{
  const r=make().rule
  const logical={type:'logical',mode:'or',rules:[{inbound:'web'},{inbound:['web'],rule_set:'sites'}],action:'reject'}
  const rules=[r,{...r,action:'reject',outbound:undefined},logical,{action:'reject'},{inbound:'other',action:'reject'}]
  assert.deepEqual(ruleLinks(rules,'inbound').get('web'),[1,2,3])
  assert.deepEqual(ruleLinks(rules,'outbound').get('manual'),[1])
  const checks=inspectRules(rules,['web'],['manual'],[],['action','outbound','invert'])
  assert.equal(checks[1].covered,1)
  assert.equal(checks[2].issue,'needSet')
  assert.equal(checks[4].issue,'needEntry')
  assert.equal(checks[4].covered,4)
})
test('route imports distinguish the core, allow native sing-box rules and reject corrupt structures',()=>{
  const rule=make().rule
  const packet={core:'xray',route:{rules:[rule]}}
  assert.deepEqual(ruleBlock(packet,'xray').rules,[rule])
  assert.equal(ruleBlock(packet,'sing-box'),null)
  assert.equal(ruleBlock({rules:[rule]},'xray'),null)
  assert.ok(ruleBlock({route:{rules:[{action:'sniff'}]}},'sing-box'))
  for(const v of [{rules:{}},{rules:[null]},{rule_set:[{}]},{rules:[{type:'logical',mode:'or',rules:[null]}]}])assert.equal(ruleBlock(v,'sing-box'),null)
  for(const patch of [{action:'sniff'},{username:'private'},{port:[0]},{ip_cidr:['10.0.0.1']},{inbound:[]},{network:['icmp']}])assert.equal(validRule({...rule,...patch},'xray'),false)
})
test('outbound groups block parents, detours and self without sharing defaults',()=>{
  const rows=[{tag:'A'},{tag:'B',outbounds:['A']},{tag:'C',detour:'B'},{tag:'D',outbounds:['C']},{tag:'E'}]
  assert.deepEqual([...blockedExits(rows,'A')],['A','B','C','D'])
  const a=createOutbound('selector')
  a.outbounds.push('A')
  assert.deepEqual(createOutbound('selector').outbounds,[])
  const first=createOutbound('vmess')
  first.tls.enabled=true
  assert.equal(createOutbound('vmess').tls.enabled,undefined)
})
