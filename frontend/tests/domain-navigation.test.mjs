import test from 'node:test'
import assert from 'node:assert/strict'
import {roleAllowsPage,primaryPages,homePage,panelGroups,menuTrail,savedPages,dockPages} from '../src/utils/panelRoles.ts'
import {domainIssue,currentAnswers} from '../src/utils/domainRouting.ts'

test('the mobile dock restores only available pages once, filling gaps with unified defaults',()=>{
  const paths=(saved)=>dockPages(panelGroups('full'),primaryPages('full'),saved).map(i=>i.path)
  assert.deepEqual(paths('/inbounds,/rules,/agents'),['/inbounds','/rules','/agents'])
  assert.deepEqual(paths('/settings,/topology,/topology'),['/topology','/','/agents'])
  assert.deepEqual(paths('https://invalid.test,/agents?key=blocked'),primaryPages('full'))
})

test('unified panel allows proxy, monitoring, and SD-WAN pages without role gating',()=>{
  for(const url of primaryPages('full'))assert.ok(roleAllowsPage('full',url))
  for(const p of ['/','/inbounds','/outbounds','/agents','/agents/3','/agents/3/inbounds','/sdwan/overview','/sdwan/domains','/topology']) {
    assert.ok(roleAllowsPage('full',p))
    assert.ok(roleAllowsPage('client',p))
  }
})

test('domain editor catches port, zone and relay pair conflicts before saving',()=>{
  const r={domain:'One.example.com.',port:20000,relays:[1,2],landing:1}
  const cfg={enabled:true,ns:'ns.example.net',limit:100,routes:[r]}
  assert.equal(domainIssue(cfg),undefined);assert.equal(domainIssue({...cfg,limit:2.3}).key,'limit')
  assert.equal(domainIssue({...cfg,ns:'ns.one.example.com'}).key,'overlap')
  assert.equal(domainIssue({...cfg,routes:[r,{...r,domain:'two.example.net'}]}).key,'port')
  assert.equal(domainIssue({...cfg,routes:[r,{...r,domain:'a.one.example.com',port:20001}]}).key,'overlap')
  assert.equal(domainIssue({...cfg,routes:[{...r,relays:Array.from({length:17},(_,i)=>i+1)}]}).key,'pairs')
})

test('only show confirmed non-expired server answers, including separate address families',()=>{
  const s={config:{enabled:true},listening:true,answers:{entry:[2,3]},paths:{entry:[{node:1,ip:'192.0.2.1',at:10},{node:2,ip:'192.0.2.2',at:10},{node:3,ip:'2001:db8::3',at:20}]}}
  assert.deepEqual(currentAnswers(s,'entry',30).map(p=>p.family),['A','AAAA'])
  assert.deepEqual(currentAnswers(s,'entry',70).map(p=>p.path.node),[3])
  assert.deepEqual(currentAnswers({...s,listening:false},'entry',30),[])
  assert.deepEqual(currentAnswers({...s,answers:undefined},'entry',30),[])
})

test('unified proxy and monitor navigation leads with Server Panel, Proxy, and Monitor', () => {
  assert.equal(homePage(), '/')
  assert.deepEqual(primaryPages(), ['/', '/agents', '/inbounds'])
  const groups = panelGroups()
  assert.deepEqual(groups.map(g => g.label), ['desk.proxy', 'desk.monitor', 'desk.network', 'desk.manage'])
  assert.equal(groups[0].items[0].path, '/')
  assert.equal(groups[0].items[0].title, 'desk.serverPanel')
  const paths = groups.flatMap(g => g.items.map(i => i.path))
  assert.equal(new Set(paths).size, paths.length)
  assert.ok(paths.includes('/inbounds'))
  assert.ok(paths.includes('/agents'))
  assert.ok(paths.includes('/sdwan/domains'))
  assert.equal(menuTrail('/agents/9', groups).item.path, '/agents')
  assert.equal(menuTrail('/agents-old', groups).item, undefined)
})

test('favorites only restore unique canonical destinations for the unified workspace', () => {
  const raw = '/inbounds,/agents/42,/topology,/settings?tab=t1,//other.invalid,/agents,/agents'
  assert.deepEqual(savedPages(panelGroups(), raw).map(i => i.path), ['/inbounds', '/topology', '/agents'])
})

test('VPS deployments exclude the proxy client page while OpenWrt Lite retains it', () => {
  assert.equal(roleAllowsPage('full', '/proxy-client'), false)
  assert.equal(panelGroups('full', false, false).flatMap(g => g.items.map(i => i.path)).includes('/proxy-client'), false)
  assert.deepEqual(savedPages(panelGroups('full', false, false), '/proxy-client,/inbounds').map(i => i.path), ['/inbounds'])
  assert.equal(roleAllowsPage('full', '/proxy-client', true), true)
  assert.equal(panelGroups('full', false, true).flatMap(g => g.items.map(i => i.path)).includes('/proxy-client'), true)
})
