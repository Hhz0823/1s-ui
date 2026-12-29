import test from 'node:test'
import assert from 'node:assert/strict'
import {roleAllowsPage,primaryPages,homePage,panelGroups,menuTrail,savedPages} from '../src/utils/panelRoles.ts'
import {domainIssue,currentAnswers} from '../src/utils/domainRouting.ts'

test('role shortcuts land on usable pages and remote editing is hidden from monitoring',()=>{
 for(const p of ['full','client','monitor'])for(const url of primaryPages(p))assert.ok(roleAllowsPage(p,url))
 assert.ok(!roleAllowsPage('client','/agents/3'));assert.ok(roleAllowsPage('client','/agents'));assert.ok(roleAllowsPage('client','/inbounds'));assert.ok(!roleAllowsPage('client','/sdwan/domains'))
 assert.ok(roleAllowsPage('monitor','/agents/3'));assert.ok(!roleAllowsPage('monitor','/agents/3/inbounds'))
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

test('full controllers keep the SD-WAN overview accessible from monitoring', () => {
  assert.equal(primaryPages('full')[0], '/agents')
  assert.ok(roleAllowsPage('full','/sdwan/overview'))
})

test('desktop navigation and the mobile dock stay in sync across all four workspaces', () => {
  for (const [profile, commerce, home] of [
    ['full', false, '/agents'], ['full', true, '/agents'], ['monitor', false, '/agents'], ['client', false, '/'],
  ]) {
    const groups = panelGroups(profile, commerce)
    const paths = groups.flatMap(group => group.items.map(item => item.path))
    const dock = primaryPages(profile, commerce)
    assert.equal(homePage(profile), home)
    assert.equal(paths[0], home)
    assert.equal(dock[0], home)
    assert.equal(new Set(paths).size, paths.length)
    assert.equal(new Set(dock).size, 3)
    assert.ok(dock.every(path => paths.includes(path)))
    assert.ok(paths.every(path => roleAllowsPage(profile, path)))
    assert.equal(paths.includes('/sdwan/domains'), profile === 'full')
    assert.equal(paths.includes('/inbounds'), profile !== 'monitor')
    assert.equal(menuTrail('/agents/9', groups).item.path, '/agents')
    assert.equal(menuTrail('/agents/9', groups).item.title === 'workspace.commerce', commerce)
    assert.equal(menuTrail('/agents-old', groups).item, undefined)
  }
})

test('favorites only restore unique canonical destinations for this workspace', () => {
  const raw = '/inbounds,/agents/42,/topology,/settings?tab=t1,//other.invalid,/agents,/agents'
  assert.deepEqual(savedPages(panelGroups('full'),raw).map(i => i.path),['/inbounds','/topology','/agents'])
  assert.deepEqual(savedPages(panelGroups('monitor'),raw).map(i => i.path),['/topology','/agents'])
  assert.deepEqual(savedPages(panelGroups('client'),'bad,/sdwan/domains,/,/agents/7').map(i => i.path),['/'])
})
