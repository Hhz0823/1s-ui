import test from 'node:test'
import assert from 'node:assert/strict'
import {roleAllowsPage,primaryPages} from '../src/utils/panelRoles.ts'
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
