import test from 'node:test'
import assert from 'node:assert/strict'
import { createDnsServer, dnsReference, dnsUsesTls } from '../src/types/dns.ts'
import { localDateInput, deepCompare, mergeConfig, validInteger } from '../src/utils/configEdit.ts'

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

test('DNS defaults are independent and references distinguish resolver tags from hosts', () => {
  const a = createDnsServer('https')
  a.tls.enabled = true
  assert.deepEqual(createDnsServer('https').tls, {})
  for(const type of ['https','h3','tls','quic'])assert.ok(dnsUsesTls(type))
  for(const type of ['udp','tcp','local','hosts'])assert.ok(!dnsUsesTls(type))
  const dns = {servers:[{tag:'a', server:'x'}], rules:[]}
  const ref = (route={}, rows=[]) => dnsReference('x', dns, route, {'pages.outbounds':rows})
  assert.equal(ref(), undefined)
  assert.equal(ref({default_domain_resolver:{server:'x'}}), 'pages.rules')
  assert.equal(ref({rules:[{action:'resolve',server:'x'}]}), 'pages.rules')
  assert.equal(ref({},[{domain_resolver:'x'}]), 'pages.outbounds')
  dns.servers[0].address_resolver = 'x'
  assert.equal(ref(), 'dns.title')
  dns.rules.push({server:'x'})
  assert.equal(ref(), 'dns.rule.title')
  dns.final = 'x'
  assert.equal(ref(), 'dns.final')
})

test('client expiry round-trips local time and traffic ranges use minutes', () => {
  const when = new Date(2028, 1, 29, 14, 0, 33)
  assert.equal(localDateInput(when), '2028-02-29T14:00')
  assert.equal(new Date(localDateInput(when, true)).getTime(),when.getTime())
  assert.equal(localDateInput(new Date(NaN)), '')
})
