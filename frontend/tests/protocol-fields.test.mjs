import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import test from 'node:test'
import {protocolFields, readOption, writeOption} from '../src/utils/protocolFields.ts'

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8')
test('every editor type and one-click protocol has dedicated fields', () => {
  for (const [scope, file, key] of [['inbound','inbounds','InTypes'],['outbound','outbounds','OutTypes'],['endpoint','endpoints','EpTypes']]) {
    const types = read('../src/types/'+file+'.ts').split('export const '+key+' = {')[1].split('}')[0]
    for (const [,type] of types.matchAll(/:\s*'([^']+)'/g)) {
      assert.ok(protocolFields(scope,type).length || (scope==='inbound' && protocolFields(scope,type,true).length), scope+'/'+type)
    }
  }
  const catalog=JSON.parse(read('../../backend/service/quick_add_protocols.json'))
  for(const [core,types] of Object.entries(catalog)) for(const type of types)
    assert.ok(protocolFields('quick',type.toLowerCase(),core==='xray').length,core+'/'+type)
})
test('node form keeps the source immutable, validates values and clears only the edited field', () => {
  const mux=protocolFields('client','trojan').find(f=>f.path==='multiplex.enabled')
  const source={multiplex:{enabled:true,padding:true}}
  const edited=writeOption(source,mux,false)
  assert.equal(readOption(edited,mux.path),false)
  assert.deepEqual(source,{multiplex:{enabled:true,padding:true}})
  assert.deepEqual(writeOption(edited,mux,null),{multiplex:{padding:true}})
  assert.throws(()=>writeOption({multiplex:'invalid'},mux,true),/shape/)
  const hy=protocolFields('inbound','hysteria2').find(f=>f.path==='up_mbps')
  assert.throws(()=>writeOption({},hy,'-1'),/range/)
  const duration=protocolFields('client','socks').find(f=>f.path==='connect_timeout')
  assert.throws(()=>writeOption({},duration,'3'),/duration/)
  assert.equal(writeOption({},duration,'1m2s').connect_timeout,'1m2s')
})
