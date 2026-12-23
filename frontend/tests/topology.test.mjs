import test from 'node:test'
import assert from 'node:assert/strict'
import {groupRows, related, topologyRows, topologyServer, inTab} from '../src/utils/topology.ts'
import {roleAllowsPage} from '../src/utils/panelRoles.ts'

const paths = [['a','r1','x'],['a','r2','x'],['b','r1','y'],['b','r2','y']].map((nodes,i)=>({
  kind:'dns',id:String(i),nodes,state:i%2?'backup':'selected',at:10
}))
const edges = paths.flatMap(p=>[0,1].map(i=>({id:p.id+'/'+(i+1),path:p.id,from:p.nodes[i],to:p.nodes[i+1]})))
const snapshot = {nodes:{r1:{kind:'server',online:false}},paths,edges,overlay:{items:[
  {id:'0/1',hidden:true},{id:'manual:r1→external:db',level:'strong',from:'r1',to:'external:db'}
]}}
test('sharing a relay cannot produce a path to another exit',()=>{
  const {rows,nodes}=topologyRows(snapshot,{},40)
  assert.deepEqual(related(rows,'a').map(p=>p.nodes[2]),['x','x'])
  assert.deepEqual(related(rows,'r1').filter(p=>p.kind==='dns').map(p=>p.nodes[2]),['x','y'])
  assert.deepEqual(groupRows(rows).map(g=>g.length),[2,2,1])
  assert.equal(rows[0].legs[0].meta.hidden,true)
  assert.equal(rows[2].legs[0].meta,undefined)
  assert.equal(nodes['external:db'].label,'db')
  assert.equal(rows.at(-1).state,'affected')
  assert.equal(rows.filter(p=>inTab(p,'relations')).length,2)
})
test('stale answers disappear and remote data is dropped after losing management',()=>{
  const {rows}=topologyRows(snapshot,{r1:{paths:[{id:'remote'}],nodes:{},edges:[]}},70)
  assert.equal(rows.filter(p=>inTab(p,'issues')).length,5)
  assert.ok(!rows.some(p=>p.state==='selected'||p.id==='remote'))
  for(const profile of ['full','client','monitor'])assert.ok(roleAllowsPage(profile,'/topology'))
})
test('filtering to a failed relay does not imply the whole domain is down',()=>{
  const partial={...snapshot, paths:paths.map((p,i)=>i===1?{...p,state:'failed'}:p)}
  const {rows}=topologyRows(partial,{},20)
  assert.ok(!rows[1].noAnswer)
  assert.ok(topologyRows(partial,{},75).rows[1].noAnswer)
})
test('on-demand relay snapshots stop indicating active traffic when stale',()=>{
  const source={nodes:{r1:{kind:'server',managed:true}},edges:[],paths:[],overlay:{items:[]}}
  const remote={r1:{nodes:{},edges:[],paths:[{kind:'pool',nodes:['in','r1','out'],state:'configured',at:1,entry_active:2}]}}
  assert.equal(topologyRows(source,remote,42).rows[0].entry_active,2)
  const row=topologyRows(source,remote,61).rows[0]
  assert.equal(row.entry_active,undefined)
  assert.equal(row.state,'stale')
  const [path]=remote.r1.paths
  delete path.entry_active
  path.connect_ms=46
  assert.equal(topologyRows(source,remote,60).rows[0].connect_ms,46)
  assert.equal(topologyRows(source,remote,61).rows[0].connect_ms,undefined)
})

test('monitor links focus only a server in the current graph',()=>{
  const nodes={'server:4':{kind:'server'},'server:5':{kind:'entry'}}
  assert.equal(topologyServer(nodes,'4'),'server:4')
  for(const invalid of ['5','6','04','-4','4.1',['4'],undefined]) assert.equal(topologyServer(nodes,invalid),'')
})
