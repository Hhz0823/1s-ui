import test from 'node:test'
import assert from 'node:assert/strict'
import { ipFamilyLabel, maskedAddress, monitorAddresses, monitorGridColumns, publicHostForSave, regionName } from '../src/utils/monitor.ts'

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
