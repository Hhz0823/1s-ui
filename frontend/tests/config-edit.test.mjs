import test from 'node:test'
import assert from 'node:assert/strict'
import { deepCompare, mergeConfig, validInteger } from '../src/utils/configEdit.ts'

test('retention can only be cleared with an explicit zero', () => {
  for (const v of ['',' ',null,'-1','00','0.0','1.5','2e1','2147483648']) assert.equal(validInteger('trafficAge',v),false)
  assert.ok(validInteger('trafficAge','0'))
  assert.ok(validInteger('subUpdates','0'))
  assert.equal(validInteger('statsBucketSeconds','0'),false)
  assert.ok(validInteger('subPort','65535'))
  assert.equal(validInteger('subPort','65536'),false)
})

test('merge independent changes without merging ordered rule lists by position',()=>{
  assert.equal(deepCompare([],{}),false)
  assert.ok(deepCompare({a:undefined},{}))
  const conflicts=[]
  const merged=mergeConfig(
    {dns:{final:'a',rules:[1,2]},log:{level:'info',output:'old'}},
    {dns:{final:'b',rules:[2,1]},log:{level:'info'}},
    {dns:{final:'a',rules:[1,3]},log:{level:'warn',output:'old'}},
    conflicts)
  assert.deepEqual(conflicts,['dns.rules'])
  assert.deepEqual(JSON.parse(JSON.stringify(merged)),{dns:{final:'b',rules:[2,1]},log:{level:'warn'}})
})
