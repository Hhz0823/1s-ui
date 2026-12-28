import test from 'node:test'
import assert from 'node:assert/strict'
import {autoBlock, invalidNames, availablePort, createEntries, entryLink, socksChoices} from '../src/utils/autoVless.ts'

import {previewRows,previewSocks,parseSocks,numberSelected,uniqueExits,retryable} from '../src/utils/socksBatch.ts'

test('create one main VLESS, bind only its selected SOCKS5 before issuing credentials, undo an incomplete save', async () => {
  const exit = {id: 11, type: 'socks', tag: 'X', server: '192.0.2.1', server_port: 1080}
  const host = 'panel.example'
  const plan = {revision: 4, tag: 'SOCKS5 韩国 X', port: 31001, tlsId: 7, host, exit}
  const original = {enabled:true, mode:'auto', relay_limit:4, landings:[{inbound_id:2,outbound_id:23}]}
  const wan = {can_control:true, core_running:true, members:[{node_id:5,online:true,managed:true,paths:[{}]}],
    settings:original, landing_exits:[exit], landing_paths:{11:[{relay:5}]}}
  const monitor = {type:'socks5',server_id:5,status:'up',host:exit.server,port:1080,last:{country:'KR',time:1,ok:true}}
  const items = [exit,{...exit,version:'4'}, {...exit,type:'direct'}]
  const checks = [monitor,{...monitor,server_id:0,last:{country:'US',time:2,ok:true}}]
  assert.deepEqual(socksChoices(wan,items,checks),[{...exit,region:'KR'}])
  assert.equal(autoBlock({...wan,members:[]}), 'autoRelayMissing')
  assert.equal(autoBlock({...wan,settings:{...original,enabled:false}}),'autoEnable')
  assert.equal(availablePort([{listen_port:31000}]),31001)
  const db = {revision:4, inbounds:[{id:2,tag:'other',listen_port:31000}],clients:[],outbounds:[exit],
    tls:[{id:7,server:{enabled:true,server_name:host}}]}
  const actions=[]
  let rejectUser = true
  const api = async (url, init) => {
    if (url==='api/load') return structuredClone(db)
    if (url==='api/sdwan') return structuredClone(wan)
    if (url==='api/sdwan/settings') {
      wan.settings=JSON.parse(init.body)
      actions.push(wan.settings.landings.length===2?'bind':'unbind')
      return wan
    }
    assert.equal(url,'api/save')
    assert.equal(Number(init.body.get('expected_revision')),db.revision)
    const value=JSON.parse(init.body.get('data'))
    const obj=init.body.get('object')
    actions.push(obj+':'+init.body.get('action'))
    if (obj==='inbounds' && init.body.get('action')==='new') {
      assert.equal(value.addrs[0].server, host)
      assert.equal(value.tls_id,7)
      assert.equal(value.users, undefined)
      db.inbounds.push({...value,id:6})
    } else if (obj==='inbounds') {
      assert.equal(value,plan.tag)
      db.inbounds=db.inbounds.filter(x=>x.id!==6)
    } else {
      assert.deepEqual(wan.settings,{...original, landings:[...original.landings,{inbound_id:6,outbound_id:11}]})
      assert.deepEqual(value.inbounds,[6])
      if (rejectUser) throw Error('save failed')
      db.clients.push({...value,id:15})
    }
    db.revision++
    return {...structuredClone(db),saved:true}
  }
  for (const invalid of [{port:31000},{tag:'other'},{revision:3},{exit:{...exit,server:'192.0.2.99'}}])
    await assert.rejects(createEntries(api,{...plan,...invalid},[{...plan,...invalid}],()=>crypto.randomUUID()))
  assert.equal(actions.length,0)
  await assert.rejects(createEntries(api,plan,[plan],()=>crypto.randomUUID()),/save failed/)
  assert.deepEqual(actions,['inbounds:new','bind','clients:new','unbind','inbounds:del'])
  assert.deepEqual(wan.settings,original)
  assert.equal(db.inbounds.length,1)
  rejectUser=false
  const uuid=crypto.randomUUID()
  assert.deepEqual(await createEntries(api,{...plan,revision:db.revision},[plan],()=>uuid),[{id:15,entry:6}])
  const uri='vless://'+uuid+'@panel.example:31001?security=tls&type=ws'
  assert.equal(entryLink({links:[{type:'local',remark:plan.tag,uri}]},plan.tag),uri+'#'+encodeURIComponent(plan.tag))
})

test('batch uses observed exit country, stable order, skips existing, and binds before issuing a batch of UUIDs', async () => {
  const saved = {...parseSocks('192.0.2.1:1080:a:b'),id:11,tag:'first'}
  const other = {...parseSocks('192.0.2.2:1080:user:pw:1'),id:12,tag:'other'}
  assert.equal(other.password,'pw:1')
  const v6 = parseSocks('socks5://a:pa%23%3Ass@[2001:db8::1]:1080')
  assert.equal(v6.password,'pa#:ss')
  assert.equal(v6.server,'2001:db8::1')
  for (const s of ['something','1.1.1.256:1080','1.1.1.1:0','1.1.1.1:99999','socks5://user:pw@host:80','1.1.1.1:10:a:'])
    assert.equal(parseSocks(s),undefined)
  const target={host:'panel.example',tlsId:1,revision:10}
  const entries=[{tag:'🇰🇷-韩国-008-old',id:1,listen_port:31000}]
  const db={...target,inbounds:entries,services:[{listen_port:31002}],clients:[],outbounds:[saved,other],
    tls:[{id:1,server:{enabled:true,server_name:target.host}}]}
  const paths=[{managed:true,online:true,node_id:1,paths:[{}]},{managed:true,online:true,node_id:2,paths:[{}]}]
  const original=[{inbound_id:1,outbound_id:11}]
  const wan={can_control:true,core_running:true,settings:{enabled:true,landings:original,mode:'auto'},
    members:paths,landing_exits:db.outbounds,landing_paths:{}}
  const actions=[],probes=[]
  let refuse=true
  const api=async (url,init)=>{
    if(url==='api/load')return structuredClone(db)
    if(url==='api/sdwan')return structuredClone(wan)
    if(url==='api/proxy-monitors/test'){
      const {host,server_id,target}=JSON.parse(init.body)
      probes.push([host,server_id,target])
      assert.ok(server_id>0)
      if(host.endsWith('.2'))await new Promise(r=>setTimeout(r,12))
      if(host.endsWith('.6') || (host.endsWith('.4') && server_id===1))return {ok:false}
      return {ok:true,country:host.endsWith('.4')?'JP':'KR',exit_ip:'198.51.100.11',latency_ms:45}
    }
    if(url==='api/sdwan/settings'){
      wan.settings=JSON.parse(init.body)
      for(const b of wan.settings.landings)wan.landing_paths[b.outbound_id]=[{relay:1}]
      actions.push('bind')
      return wan
    }
    assert.equal(url,'api/save')
    assert.equal(+init.body.get('expected_revision'),db.revision)
    const obj=init.body.get('object'), op=init.body.get('action'), val=JSON.parse(init.body.get('data'))
    actions.push(obj+':'+op)
    if (op==='del')db[obj]=db[obj].filter(x=>x.tag!==val)
    else if (obj==='clients') {
      assert.equal(op,'addbulk')
      assert.deepEqual(wan.settings.landings,[...original,{inbound_id:2,outbound_id:12},{inbound_id:3,outbound_id:13},{inbound_id:4,outbound_id:14}])
      assert.deepEqual(val.map(c=>c.inbounds),[[2],[3],[4]])
      assert.equal(new Set(val.map(c=>c.config.vless.uuid)).size,3)
      if(refuse)throw Error('rejected')
      db.clients=val.map((c,i)=>({...c,id:100+i}))
    } else db[obj].push({...val,id:(obj==='inbounds'?1:11)+db[obj].length})
    db.revision++
    return {...structuredClone(db),saved:true}
  }
  const lines=['192.0.2.2:1080:user:pw:1','192.0.2.3:1080','192.0.2.4:1080','192.0.2.3:1080','bad','192.0.2.1:1080:a:b','192.0.2.6:1080','192.0.2.2:1080:user:other']
  const probePoint='https://api-ipv6.ip.sb/geoip'
  const res=await previewSocks(api,lines.join('\r\n'),'主控',10,new AbortController().signal,[],undefined,{target:probePoint})
  assert.ok(probes.length && probes.every(([, ,url])=>url===probePoint))
  assert.deepEqual(res.slice(3).map(x=>x.reason),['batchDup','batchInvalid','batchBound','batchOffline','batchConflict'])
  assert.equal(probes.filter(([h])=>h.endsWith('.4')).length,2)
  assert.deepEqual(actions,[])
  const rows=previewRows(res)
  assert.deepEqual(rows.map(x=>x.tag),['🇰🇷-韩国-009-主控','🇰🇷-韩国-010-主控','🇯🇵-日本-001-主控'])
  assert.deepEqual(rows.map(x=>x.port),[31001,31003,31004])
  wan.settings.landings=Array(30).fill(original[0])
  await assert.rejects(createEntries(api,target,rows,()=>crypto.randomUUID()),/batchLimit/)
  assert.deepEqual(actions,[])
  wan.settings.landings=original
  await assert.rejects(createEntries(api,target,rows,()=>crypto.randomUUID()),/rejected/)
  assert.deepEqual(wan.settings.landings,original)
  assert.deepEqual(db.outbounds,[saved,other])
  assert.equal(db.inbounds.length,1)
  refuse=false
  actions.length=0
  res[0].remark='  首尔 #1 / A  '
  res[1].remark='首尔 #1 / A'
  assert.deepEqual([...invalidNames(previewRows(res),db.inbounds)],['首尔 #1 / A'])
  await assert.rejects(createEntries(api,{...target,revision:db.revision},previewRows(res),()=>crypto.randomUUID()),/autoInvalid/)
  assert.deepEqual(actions,[])
  res[1].remark='   '
  const edited=previewRows(res)
  assert.deepEqual(edited.map(r=>r.tag),['首尔 #1 / A',rows[1].tag,rows[2].tag])
  assert.equal(edited[0].exit.tag,other.tag)
  assert.equal(rows[0].tag,'🇰🇷-韩国-009-主控')
  for(const tag of [entries[0].tag,edited[1].exit.tag,'x\ny','测'.repeat(86)]) {
    assert.ok(invalidNames([{...edited[0],tag},edited[1]],db.inbounds).has(tag))
  }
  const made=await createEntries(api,{...target,revision:db.revision},edited,()=>crypto.randomUUID())
  assert.deepEqual(db.inbounds.slice(1).map(i=>i.tag),edited.map(r=>r.tag))
  assert.deepEqual(made.map(x=>x.id),[100,101,102])
  assert.equal(actions.filter(op=>op==='bind').length,1)
  assert.deepEqual(actions.slice(-2),['bind','clients:addbulk'])
})

test('an entry QR and its copy button share only the selected local VLESS link', () => {
  const tag='🇰🇷-韩国-001-主控'
  const uri='vless://demo@panel.example:31003?type=ws&security=tls&path=%2F'
  const links=[
    {type:'sub', remark:tag, uri:'https://panel.example/sub/example'},
    {type:'external', remark:tag, uri:'vless://demo@other.example:443'},
    {type:'local', remark:'other', uri:'vless://demo@panel.example:31004'},
    {type:'local', remark:tag, uri:'trojan://demo@panel.example:31003'},
  ]
  assert.equal(entryLink({links},tag),'')
  links.push({type:'local',remark:tag,uri:uri+'#old'})
  assert.equal(entryLink({links},tag),uri+'#'+encodeURIComponent(tag))
})

test('reachable exit without GeoIP stays usable and probe errors keep distinct reasons', async () => {
  const probes=[]
  const api = async (path, init) => {
    if (path === 'api/load') return {revision:7}
    if (path === 'api/sdwan') return {settings:{enabled:true},can_control:true,core_running:true,members:[{node_id:1,managed:true,online:true,paths:[{}]}]}
    const host = JSON.parse(init.body).host
    probes.push(host)
    if (host.endsWith('.2')) throw Error('Gateway Timeout')
    if (host.endsWith('.3')) throw Error('too many proxy checks')
    return {ok:true,exit_ip:host,latency_ms:12,country:'ZZ'}
  }
  const result = await previewSocks(api, '192.0.2.1:1080\n192.0.2.2:1080\n192.0.2.3:1080','demo',7,new AbortController().signal)
  assert.equal(result[0].row.exit.server,'192.0.2.1')
  assert.equal(result[0].row.tag,'SOCKS5-001-demo')
  assert.equal(result[1].reason,'batchTimeout')
  assert.equal(result[2].reason,'batchBusy')
  probes.length=0
  await previewSocks(api, '192.0.2.1:1080\n192.0.2.2:1080\n192.0.2.3:1080','demo',7,new AbortController().signal,result,2)
  assert.deepEqual(probes,['192.0.2.2'])
})

test('selecting, numbering and retrying preserve names, skip managed port ranges and never write during preview', async () => {
  const calls=[], progress=[]
  let fail=true, relay=1
  const api=async(path,init)=>{
    if (path==='api/load') return {revision:9,inbounds:[{listen_port:32000,hop_ports:20,cdn:{port:32020}}]}
    if (path==='api/sdwan') return {settings:{enabled:true},can_control:true,core_running:true,members:[{node_id:relay,managed:true,online:true,paths:[{}]}]}
    assert.equal(path,'api/proxy-monitors/test')
    const {host}=JSON.parse(init.body)
    calls.push(host)
    if(host.endsWith('.3') && fail)throw Error('timed out')
    return {ok:true, country:'KR', latency_ms:host.endsWith('.1')?50:12, exit_ip:host.endsWith('.3')?'198.51.100.7':'198.51.100.8'}
  }
  const input='# list\n192.0.2.1:1080\n192.0.2.2:1080\n192.0.2.3:1080\ninvalid'
  const signal=new AbortController().signal
  const options={startPort:32000,progress:(n,total)=>progress.push([n,total])}
  const first=await previewSocks(api,input,'demo',9,signal,[],undefined,options)
  assert.deepEqual(progress.at(-1),[3,3])
  assert.equal(first.filter(retryable).length,1)
  assert.deepEqual([...uniqueExits(first)],[3])
  assert.deepEqual(previewRows(first).map(r=>r.port),[32021,32022])
  first[0].selected=false
  numberSelected(first,'video',7)
  assert.deepEqual(previewRows(first).map(r=>r.tag),['video-007'])
  fail=false
  calls.length=0
  const second=await previewSocks(api,input,'demo',9,signal,first,'failed',options)
  assert.deepEqual(calls,['192.0.2.3'])
  assert.deepEqual([...uniqueExits(second)],[3,4])
  assert.equal(second[0].selected,false)
  assert.equal(second[1].remark,'video-007')
  assert.equal(previewRows(second).length,2)
  // A replaced relay invalidates prior successes even on a failed-only retry.
  relay=2
  calls.length=0
  const refreshed=await previewSocks(api,input,'demo',9,signal,first,'failed',options)
  assert.equal(calls.length,3)
  assert.equal(refreshed[1].remark,'video-007')
  assert.ok(refreshed.filter(p=>p.row).every(p=>p.relay===2))
  assert.equal(availablePort([{listen_port:65535}],65535),null)
  await assert.rejects(previewSocks(api,'x'.repeat(65537),'demo',9,signal),/batchSize/)
  await assert.rejects(previewSocks(api,input,'demo',9,AbortSignal.abort()),{name:'AbortError'})
})
