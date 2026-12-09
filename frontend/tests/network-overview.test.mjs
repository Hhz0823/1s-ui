import test from 'node:test'
import assert from 'node:assert/strict'
import {relayRows,landingStatus} from '../src/utils/networkOverview.ts'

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
