import test from 'node:test'
import assert from 'node:assert/strict'
import { ipFamilyLabel, latencyClass, latestInboundChecks, maskedAddress, monitorAddresses, monitorGridColumns, monitorRegions, publicHostForSave, regionName, serverNeedsAttention } from '../src/utils/monitor.ts'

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
