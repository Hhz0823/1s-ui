import test from 'node:test'
import { computed, nextTick, ref } from 'vue'
import { useMonitorPage } from '../src/utils/monitorPage.ts'
import assert from 'node:assert/strict'
import { checkHistory, checkSummary, checkCsv, compareMetric } from '../src/utils/proxyPanel.ts'
import { buildTimeline, timelineValues, timelineCsv } from '../src/utils/fleetTimeline.ts'
import { rate, rateInBits, toggleRateUnit, encodeBindCode, decodeBindCode, currentLatency, ipCheckHost, ipCheckTargets, serverIssues, fleetOptions, renewalRows,renewalTotals } from '../src/utils/monitor.ts'
import { checksByServer, inboundSocks, ipFamilyLabel, latencyClass, latestInboundChecks, maskedAddress, monitorAddresses, monitorGridColumns, monitorRegions, publicHostForSave, regionName, serverNeedsAttention } from '../src/utils/monitor.ts'

test('monitor pages clamp after refresh, reset on a filter and never drop the source rows', async () => {
  const size = ref(1000), filter = ref('')
  const all = computed(() => Array.from({length:size.value}, (_, index) => index+1))
  const { page, pages, pageItems, range } = useMonitorPage(all,[filter])
  assert.equal(pages.value,42)
  assert.equal(pageItems.value.length,24)
  page.value=42
  assert.equal(range.value,'985–1000 / 1000')
  assert.equal(pageItems.value.at(-1),1000)
  size.value=31
  await nextTick()
  assert.equal(page.value,2)
  filter.value='Tokyo'
  await nextTick()
  assert.equal(page.value,1)
  size.value=0
  await nextTick()
  assert.equal(pageItems.value.length,0)
  assert.equal(page.value,1)
})

test('monitor badges count distinct addresses before masking and omit empty families', () => {
  assert.equal(ipFamilyLabel('V4', ['192.0.2.1', '192.0.2.2', '192.0.2.3']), 'V4 ×3')
  assert.equal(ipFamilyLabel('V6', ['2001:db8:1::1', '2001:db8:2::1', '2001:db8:1::1']), 'V6 ×2')
  assert.equal(ipFamilyLabel('V4', ['192.0.2.1', '192.0.2.1']), 'V4')
  assert.equal(ipFamilyLabel('V6', ['2001:db8::1']), 'V6')
  assert.equal(ipFamilyLabel('V4', []), '')
  assert.equal(ipFamilyLabel('V6'), '')
})

test('card grid accepts one through ten columns, with automatic layout for invalid preferences', () => {
  for (let n = 1; n <= 10; n++) assert.equal(monitorGridColumns(n), n)
  assert.equal(monitorGridColumns(11), 10)
  for (const n of [0, -1, 2.5, NaN, Infinity]) assert.equal(monitorGridColumns(n), 0)
})

test('monitor localizes countries and masks IPv4 and IPv6 addresses', () => {
  assert.equal(regionName('mx','zhHans'), '墨西哥')
  assert.equal(regionName('br','en'), 'Brazil')
  assert.equal(regionName('', 'zhHans'), '')
  const node = {public_host:'203.0.113.42', remote_ip:'127.0.0.1', report:{ipv4:['203.0.113.42','203.0.113.9']}}
  assert.deepEqual(monitorAddresses(node), ['203.XXX.XXX.42','203.XXX.XXX.9'])
  assert.equal(node.public_host, '203.0.113.42')
  assert.equal(monitorAddresses({report:{ipv6:['2001:db8:1::1','2001:db8:2::1']}}).length,2)
  assert.equal(maskedAddress('::ffff:192.0.2.6'), '192.XXX.XXX.6')
  assert.equal(maskedAddress('192.0.2.6:443'), '192.XXX.XXX.6')
  assert.equal(maskedAddress('64:ff9b::192.0.2.6'), '192.XXX.XXX.6')
  assert.equal(maskedAddress('[2001:db8::5]:443'), '2001:XXXX:…:XXXX:5')
  assert.deepEqual(monitorAddresses({public_host:'node.example',report:{},remote_ip:'192.0.2.1'}),['192.XXX.XXX.1'])
  assert.deepEqual(monitorAddresses({report:{}}),['—'])
})

test('editing node metadata preserves real addresses and rejects partial masks', () => {
  for (const host of ['203.0.113.42', '2001:db8::5']) {
    assert.equal(publicHostForSave(maskedAddress(host), host), host)
    assert.equal(publicHostForSave(maskedAddress(host) + '1', host), undefined)
    assert.equal(publicHostForSave(' node.example ', host), 'node.example')
    assert.equal(publicHostForSave('', host), '')
  }
  assert.equal(publicHostForSave('203.0.113.7', '203.0.113.42'), '203.0.113.7')
  assert.equal(publicHostForSave('node.example', 'node.example'), 'node.example')
})

test('fleet groups normalize configured regions and preserve resource alerts', () => {
  const node = { online: true, report: { cpu_percent: 2, memory: { used: 89, total: 100 } } }
  assert.deepEqual(monitorRegions([{ region: ' jp ', online: true }, { region: 'US', online: false }, { region: 'JP', online: false }, node, {region:'DE', online:true}]),
    [{ code: 'JP', count: 2, online: 1 }, { code:'DE', count:1, online:1 }, { code: 'US', count: 1, online: 0 }])
  assert.deepEqual(monitorRegions([]), [])
  assert.equal(serverNeedsAttention(node), false)
  assert.equal(serverNeedsAttention({ ...node, online: false }), true)
  assert.equal(serverNeedsAttention({ ...node, report: { memory: { used: 90, total: 100 } } }), true)
})

test('latency colors respect packet loss and ignore disconnected samples', () => {
  const sample = (last_ms, loss_pct = 0, online = true) => latencyClass({online, latency: {last_ms, loss_pct}})
  assert.equal(sample(99), 'text-success')
  assert.equal(sample(100), 'text-warning')
  assert.equal(sample(250), 'text-error')
  assert.equal(sample(5, 2), 'text-warning')
  assert.equal(sample(5, 20), 'text-error')
  assert.equal(sample(250, 0, false), 'text-medium-emphasis')
  assert.equal(sample(undefined), 'text-medium-emphasis')
})

test('VLESS mappings show the newest active check for that server and inbound only', () => {
  const items = [
    {node_inbound_id: 1, status: 'down', last: {time: 8}},
    {node_inbound_id: 1, status: 'up', last: {time: 6}},
    {node_server_id: 9, node_inbound_id: 1, status: 'up', last: {time: 12}},
    {node_inbound_id: 1, status: 'paused', last: {time: 10}},
    {node_inbound_id: 2, status: 'pending'},
    {node_inbound_id: 3, status: 'paused'},
    {status:'up', last: {time: 10}},
  ]
  for (const order of [items, items.toReversed()]) {
    const checks = latestInboundChecks(order, 0)
    assert.equal(checks.size, 3)
    assert.equal(checks.get(1).status, 'down')
    assert.equal(checks.get(2).status, 'pending')
    assert.equal(checks.get(3).status, 'paused')
    assert.equal(latestInboundChecks(order, 9).get(1).status, 'up')
  }
})

test('downstream checks belong to the probing relay and expire without hiding paused checks', () => {
  const x = { type: 'socks5', id: 1, server_id: 3, status: 'up', interval: 60, last: { ok: true, time: 100, connect_ms: 0, latency_ms: 140 } }
  const grouped = checksByServer([x, { ...x, server_id: 0 }, { ...x, type: 'node', node_server_id: 3 },
    { ...x, id: 2, server_id: 4 }, { ...x, id: 3, status: 'down' }], 160)
  assert.deepEqual([...grouped.keys()], [3, 4])
  assert.deepEqual(grouped.get(3).map(m => m.status), ['up', 'up', 'down'])
  assert.equal(grouped.get(3)[0].last.connect_ms, 0)
  assert.equal(grouped.get(3)[0].last.latency_ms, 140)
  assert.deepEqual(checksByServer([x, { ...x, status: 'paused' }], 250).get(3).map(m => m.status), ['stale', 'paused'])
})

test('inbound cards match the relay and SOCKS endpoint even with a shared egress', () => {
  const path = { id: 'pool:server:7:9:3', kind: 'pool', nodes: ['in', 'server:7', 'out'] }
  const graph = { paths: [path], nodes: {out: {protocol:'SOCKS5', label:'192.0.2.17:1080'}} }
  const x = { type:'socks5', server_id:7, host:'192.0.2.17', port:1080, last:{exit_ip:'198.51.100.2'} }
  const items = [x, {...x, server_id:6}, {...x, host:'192.0.2.18'}, {...x, port:1081}, {...x, type:'node'}]
  assert.deepEqual(inboundSocks(graph, 7, items).get(3), [x])
  assert.equal(inboundSocks(graph, 6, items).size, 0)
  assert.equal(inboundSocks(undefined, 7, items).size, 0)
  graph.nodes.backup = {protocol:'SOCKS5', label:'192.0.2.18:1080'}
  graph.paths.push(path, {...path, nodes:['in', 'server:7', 'backup']})
  assert.deepEqual(inboundSocks(graph, 7, items).get(3), [x,items[2]])
})

test('renewal links require a web URL without embedded credentials', async () => {
  const {renewalLink}=await import('../src/utils/monitor.ts')
  assert.equal(renewalLink(' https://billing.example/account '),'https://billing.example/account')
  for(const s of ['javascript:alert(1)','https://me:secret@vendor.example','//example.com','bad',''])assert.equal(renewalLink(s),'')
})

test('renewal sorting and attention use the closest billing date', async () => {
  const { nextBillingDate } = await import('../src/utils/monitor.ts')
  const now=Math.floor(Date.now()/1000)
  const n={online:true,report:{},traffic_limit:0,expire_at:now+864000,next_due_at:now+86400}
  assert.equal(nextBillingDate(n),n.next_due_at)
  assert.equal(serverNeedsAttention(n),true)
  assert.equal(nextBillingDate({...n,next_due_at:0}),n.expire_at)
})

test('attention groups actual issues, ignoring old resource and network readings', () => {
  const now = 1800000000000
  const node = {online:true,report:{cpu_percent:92,memory:{used:9,total:10}},traffic:{sent:70,recv:20},
    traffic_limit:100,expire_at:now/1000+3600,latency:{last_ms:null,loss_pct:100,updated_at:now/1000}}
  const down = {status:'down',interval:30,last:{time:now/1000}}
  const kinds = (n, checks) => serverIssues(n,checks,now).map(issue=>issue.kind)
  assert.deepEqual(kinds(node,[down]), ['network','network','resources','resources','quota','billing'])
  assert.deepEqual(kinds({...node,online:false},[down]), ['offline','quota','billing'])
  const stale = {...node,latency:{last_ms:250,loss_pct:20,updated_at:now/1000-46}}
  assert.equal(currentLatency(stale,now),undefined)
  assert.deepEqual(kinds(stale,[{...down,last:{time:now/1000-76}}]), ['resources','resources','quota','billing'])
  assert.deepEqual(kinds({...node,report:{},latency:{last_ms:250},expire_at:0,traffic_limit_type:'max'}), ['network'])
})

test('timeline aligns samples to the controller minute and exports only numeric readings and aliases', () => {
  const end = 1800000000
  const point = {id:876543,time:end-3600,down:10,up:0,cpu:45,mem:55,ping:null,loss:100,name:'PrivateName'}
  const data = buildTimeline({end,points:[point, {...point,id:42,down:20}, {...point,time:end-60,down:0},
    {...point,time:end}, {...point,time:end-61}, {...point,time:end-3700}]})
  assert.equal(data.times.length,60)
  assert.deepEqual(data.totals[0],{down:30,up:0,count:2})
  assert.equal(data.totals[58].count,0)
  assert.equal(data.series.get(876543)[58],undefined)
  assert.deepEqual(data.totals[59],{down:0,up:0,count:1})
  const csv=timelineCsv(data,[876543])
  assert.doesNotMatch(csv,/PrivateName|876543|S2|undefined|null/)
  const rows=csv.split('\r\n')
  assert.equal(rows.length,61)
  assert.match(rows[1],/^S1,.*Z,10,0,45,55,,100$/)
  assert.match(rows[2],/^S1,.*Z,,,,,,$/)
  assert.deepEqual(buildTimeline({end,points:[]}).series.size,0)
})

import { arcShape, arcCenter, fleetPaths, fleetLongitude, groupPaths, pathsByServer } from '../src/utils/fleetRoutes.ts'

test('globe starts with connected regions in view even when a distant server is busier', () => {
  const paths=[['US','CA'],['JP','KR'],['SG','TW'],['AU','JP'],['HK','SG']].map(([from,to])=>({from,to}))
  const center=fleetLongitude(paths)
  assert.ok(center >= 90 && center <= 145)
  assert.equal(fleetLongitude(paths.reverse()),center)
})

test('exit map separates observed dispatches, probe paths and missing geography',()=>{
  const nodes=[{id:1,geo_region:'SG',region:'JP',online:true,landing_notes:{1:{region:'US',name:'A'}},report:{panel:{landings:{at:997,exits:[
    {id:1,protocol:'socks5',region:'FR',engine:'both',active:3},
    {id:2,protocol:'trojan',region:'US',engine:'xray',group:true},
    {id:3,protocol:'vless',engine:'sing-box'},
  ]}}}},{id:2,geo_region:'DE',online:false,report:{panel:{landings:{at:991,exits:[{id:2,region:'JP',active:88}]}}}}]
  const check={id:9,server_id:1,enabled:true,type:'node',protocol:'tuic',host:'hidden',username:'hidden',status:'up',interval:20,last:{time:998,country:'gb',ok:true,latency_ms:35}}
  const rows=fleetPaths(nodes,[check,{...check,enabled:false},{...check,server_id:3}],1000)
  assert.equal(rows.length,5)
  assert.equal(rows[0].from,'JP')
  assert.equal(rows[0].to,'US')
  assert.equal(rows.at(-1).ms,35)
  assert.equal(rows.at(-1).state,'checked')
  assert.equal(rows.at(-1).active,0)
  assert.equal(rows.find(r=>r.server===2).state,'offline')
  assert.equal(rows.find(r=>r.server===2).active,0)
  assert.equal(JSON.stringify(rows).includes('hidden'),false)
  const byServer=pathsByServer(rows)
  assert.equal(byServer.get(1)[0].active,3)
  assert.equal(byServer.get(1).length,4)
  assert.equal(byServer.get(2)[0].state,'offline')
  const groups=groupPaths(rows)
  assert.equal(groups.length,3)
  assert.deepEqual(groups[0],{from:'JP',to:'US',count:2,state:'active',active:3})
  assert.ok(fleetPaths(nodes,[check],1080).every(p=>!p.active && p.ms==null))
  assert.deepEqual(fleetPaths([{id:4,report:{}}],[],1000),[])
})
test('flat routes break at the date line, skip a hidden hemisphere and keep a local loop',()=>{
  const view={project:(lon,lat)=>({x:180+lon,y:90-lat,z:1}),mapWidth:360,cx:180,cy:90,r:75,w:360,h:180}
  const pacific={from:'JP',to:'US'}
  const line=arcShape(pacific,view,true).path
  assert.equal(line.split('M').length,3)
  assert.ok(!line.includes('NaN') && Math.abs(arcCenter('JP','US').lon)>150)
  assert.ok(arcShape({from:'JP',to:'JP'},view,true).path.includes('c'))
  assert.equal(arcShape(pacific,{...view,project:()=>({x:6,y:2,z:-1})},false),undefined)
})

test('monitor summaries expose only the selected IP service', () => {
  assert.deepEqual(ipCheckTargets.map(ipCheckHost), ['Cloudflare','api.ip.sb','api-ipv4.ip.sb','api-ipv6.ip.sb','api.ipapi.is','api.internetdata.io'])
  assert.equal(ipCheckHost(''), 'Cloudflare')
  assert.equal(ipCheckHost('https://api.ipapi.is/'), 'api.ipapi.is')
  assert.equal(ipCheckHost('https://api.ipapi.is/?token=private'), '')
})

test('view thresholds, earlier renewal dates and separate currency totals',()=>{
  const now=1800000000000
  const opts=fleetOptions({refresh:0,loss:-1,cpu:75,latency:150,lead:14})
  assert.equal(opts.loss,20)
  assert.equal(opts.refresh,0)
  const n={online:true,report:{cpu_percent:76},latency:{last_ms:155},expire_at:now/1000+864000}
  assert.equal(serverIssues(n,[],now).length,0)
  assert.deepEqual(serverIssues(n,[],now,opts).map(i=>i.kind),['network','resources','billing'])
  const rows=renewalRows([
    {...n,id:1,price:10,currency:'USD',renewal_url:'https://shop.example.com/orders/1'},
    {...n,id:2,next_due_at:now/1000-30,price:12,currency:'USD'},
    {id:3,price:8,renewal_url:'javascript:void(0)'},
    {...n,id:4,price:30,currency:'CNY'},
    {...n,id:5,price:12,currency:'usd'},
    {...n,id:6,price:25,billing_cycle:-1},
  ],now,opts.lead)
  assert.equal(rows[0].status,'late')
  assert.equal(rows[1].host,'shop.example.com')
  assert.equal(rows.at(-1).status,'none')
  assert.equal(rows.at(-1).url,'')
  assert.deepEqual(renewalTotals(rows),['USD 22.00','CNY 30.00'])
})

test('desktop accepts HTTPS and HTTP mobile bind codes without allowing credentials in the address',()=>{
 const key='abc-_'.repeat(8)
 const url='https://example.org/主控/app/'
 assert.deepEqual(decodeBindCode(encodeBindCode(url,key)),{url:new URL('/主控/','https://example.org').href,key})
 assert.deepEqual(decodeBindCode(encodeBindCode('http://192.0.2.10:2095/app/',key)),{url:'http://192.0.2.10:2095/',key})
 for(const value of ['https://a:b@example.org/','http://a:b@192.0.2.10:2095/','https://example.org/?key=oops','file:///no'])
   assert.equal(decodeBindCode(encodeBindCode(value,key)),undefined)
 assert.equal(decodeBindCode('1sui-monitor:~wrong'),undefined)
})
import { acceptsTune, remoteTuner, bufferLimit, tuningPage } from '../src/utils/tuning.ts'
test('only secure, online, managed peers qualify for tuning and restore needs readable values',()=>{
  const node={id:7,online:true,managed:true,report:{panel:{capabilities:['network.tuning.v1']}}}
  assert.equal(remoteTuner(node).available,false)
  node.ws_secure=true
  assert.equal(remoteTuner(node).available,true)
  assert.equal(remoteTuner({...node,online:false}).available,false)
  const p={mode:'off',supported:true,rows:[{status:'change'}]}
  assert.ok(acceptsTune(p,'once'))
  assert.ok(!acceptsTune(p,'restore'))
  p.mode='auto'
  assert.ok(!acceptsTune(p,'once'))
  assert.ok(acceptsTune(p,'restore'))
  p.rows[0].status='unavailable'
  assert.ok(!acceptsTune(p,'restore'))
  p.supported=false
  assert.ok(acceptsTune(p,'pause'))
  assert.equal(bufferLimit('net.ipv4.tcp_rmem','4096 131072 4194304'),'4 MiB')
  assert.equal(bufferLimit('net.core.default_qdisc','fq'),'')
})
test('desktop links keep the selected panel origin, API prefix and server number',()=>{
  const base='https://panel.example/child/'
  assert.equal(tuningPage(base,'/my-app/',7),base+'my-app/settings?tab=t5&target=7')
  assert.equal(tuningPage(base,'/',0),base+'settings?tab=t5&target=0')
  assert.equal(tuningPage('http://192.0.2.10:2095/','/app/',0),'')
  assert.equal(tuningPage('http://127.0.0.1:2095/','/app/',0),'http://127.0.0.1:2095/app/settings?tab=t5&target=0')
  for (const path of ['//outside.example/','/a/../','/a/?q=','/a/#key','/bad\\path/'])assert.equal(tuningPage(base,path,0),'')
  assert.equal(tuningPage('javascript://evil/','/app/',0),'')
})

test('probe ownership, paused checks, stale latency and weighted availability',()=>{
  const m={server_id:4,node_server_id:2,type:'node',status:'up',checks:90,uptime:100,interval:30,last:{time:60,ok:true,latency_ms:14}}
  const grouped=checksByServer([m,{...m,type:'http',checks:10,uptime:0,last:{time:54,ok:true,latency_ms:8}},
    {...m,enabled:false,checks:0},{...m,server_id:0}],130)
  assert.deepEqual([...grouped.keys()],[4])
  assert.deepEqual(grouped.get(4).map(i=>i.status),['up','stale','paused'])
  assert.deepEqual(checkSummary(grouped.get(4)),{checks:100,uptime:90,median:14})
  assert.equal(checkSummary([]).uptime,undefined)
  const skewed={...m,sampled_at:120,receivedAt:2120}
  assert.equal(checksByServer([skewed],2120).get(4)[0].status,'up')
  assert.equal(checksByServer([skewed],2140).get(4)[0].status,'stale')
  assert.equal(compareMetric(undefined,0,true),1)
})

test('history keeps gaps, zeroes, true peaks and failure counts without exporting identifiers',()=>{
  const data=checkHistory([
    {time:60,checks:4,failures:1,latency_ms:40,max_ms:87},
    {time:120,checks:2,failures:2,latency_ms:0,max_ms:0},
    {time:240,checks:1,failures:0,latency_ms:0,max_ms:0,host:'example.org'},
  ],240,60,255)
  assert.deepEqual(data.rows.map(r=>r.latency),[null,40,null,null,0])
  assert.deepEqual([data.checks,data.failures,data.peak,data.mean],[7,3,87,30])
  assert.match(checkCsv(data),/Z,2,2,,\r\n/)
  assert.doesNotMatch(checkCsv(data),/example/)
  assert.equal(checkHistory([],3600,30,0).uptime,undefined)
  // An older controller has no sampled_at. A slow response can cross a time bucket.
  const points=[0,240].map(time=>({time,checks:4,failures:0,latency_ms:40,max_ms:87}))
  const delayed=checkHistory(points,240,60,301)
  assert.equal(delayed.checks,8)
  assert.deepEqual(delayed.rows.map(r=>r.checks),[4,0,0,0,4])
})

test('replay and overview share totals and per-minute maxima, without turning missing data into zero',()=>{
  const points=[{id:1,time:3540,up:3,down:12,cpu:15,loss:null,ping:null},{id:2,time:3540,up:4,down:0,cpu:0,loss:0,ping:null}]
  const data=buildTimeline({end:3600,points})
  assert.deepEqual(timelineValues(data,'up').slice(-2),[null,7])
  assert.deepEqual(timelineValues(data,'loss').slice(-2),[null,0])
  assert.equal(timelineValues(data,'ping').at(-1),null)
  assert.equal(timelineValues(data,'cpu').at(-1),15)
  assert.equal(timelineValues(data,'cpu',2).at(-1),0)
})

test('monitor and port rates convert bytes to decimal bits only for display', () => {
  assert.equal(rate(1024 ** 2, false),'1 MiB/s')
  assert.equal(rate(12500000,true),'100 Mbps')
  assert.equal(rate(0, true),'0 bps')
  for (const v of [null,undefined,NaN,Infinity,-1]) assert.equal(rate(v),'—')
  const initial = rateInBits.value
  toggleRateUnit()
  assert.equal(rate(125000),rate(125000,!initial))
  toggleRateUnit()
})

test('network-only minutes preserve gaps, loss and a real zero rate',()=>{
  const point={id:1,time:0,cpu:null,mem:null,up:null,down:null,ping:144,loss:0}
  const data=buildTimeline({end:3600,points:[point,{...point,id:2,time:60,up:0,down:0}]})
  assert.deepEqual(timelineValues(data,'down').slice(0,2),[null,0])
  assert.equal(timelineValues(data,'loss')[0],0)
  assert.equal(timelineValues(data,'ping')[0],144)
  assert.equal(data.totals[0].count,1)
  assert.equal(timelineCsv(data,[1]).split('\r\n')[1].split(',').slice(2).join(','),',,,,144,0')
})
