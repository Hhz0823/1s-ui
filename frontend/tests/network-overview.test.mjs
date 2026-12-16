import test from 'node:test'
import assert from 'node:assert/strict'
import {relayRows,landingStatus,protocolRows} from '../src/utils/networkOverview.ts'

test('keeps relay capacity shared across exits and latency specific to the chosen exit',()=>{
  const s={settings:{enabled:true,relay_limit:2},members:[{node_id:1},{node_id:2},{node_id:3}],landing_paths:{
    10:[{relay:1,rtt_ms:0,active:2},{relay:1,rtt_ms:10,active:2},{relay:2,rtt_ms:null,active:1}],
    11:[{relay:2,rtt_ms:5,active:1},{relay:1,rtt_ms:38,active:2}]}}
  assert.deepEqual(relayRows(s,10).map(r=>[r.node_id,r.rtt,r.active]),[[1,0,2],[2,null,1],[3,null,null]])
  assert.equal(relayRows(s,11)[0].node_id,2)
  assert.equal(landingStatus(s,10),'atCapacity')
  assert.equal(landingStatus(s,11),'available')
  assert.equal(landingStatus(s,12),'unmeasured')
  assert.equal(landingStatus({...s,settings:{...s.settings,enabled:false}},11),'disabled')
})

test('split needs TCP, UDP and QUIC samples before showing full availability',()=>{
  const s={settings:{enabled:true,relay_limit:2,mode:'split'},landing_paths:{
    1:[{relay:5,network:'tcp',rtt_ms:95,active:0},{relay:5,network:'udp',rtt_ms:90,active:0}]}}
  assert.equal(landingStatus(s,1),'partial')
  s.landing_paths[1][1].quic_ms=123
  assert.equal(landingStatus(s,1),'partial')
  s.landing_paths[1][1].udp_ms=111
  assert.equal(relayRows({...s,members:[{node_id:5}]},1)[0].rtt,95)
  assert.equal(landingStatus(s,1),'available')
})

test('split display matches protocols per relay without substituting HTTP for missing UDP', () => {
  const udp = {tag:'one-hy2',relay:1,active:2,network:'udp',rtt_ms:12,udp_ms:null,quic_ms:31}
  const tcp = {tag:'one-naive',relay:1,active:2,network:'tcp',rtt_ms:43}
  const rows = protocolRows([udp,{...tcp,relay:2,tag:'two-naive'},tcp])
  assert.equal(rows[0].active,2)
  assert.deepEqual(rows[0].metrics.map(m=>m.delay),[43,null,31])
  assert.deepEqual(rows[1].metrics.map(m=>m.path?.network),['tcp',undefined,undefined])
  assert.equal(protocolRows([{...tcp,network:''},{...udp,network:''}]).length,2)
})
