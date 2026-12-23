import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, nextTick, reactive } from 'vue'
import { compatibleCores, configurableProtocols, preferredCore, quickAddPartialInfo, useQuickAddDraft } from '../src/utils/quickAddDraft.ts'

test('protocol preferences respect the target server and single-core protocols', () => {
  assert.equal(configurableProtocols.length, 8)
  assert.deepEqual(compatibleCores('hysteria2').map(c => c.value), ['hysteria2', 'sing-box', 'xray'])
  assert.equal(preferredCore('hysteria2', {}), 'hysteria2')
  assert.equal(preferredCore('hysteria2', { hysteria2: 'xray' }), 'xray')
  assert.equal(preferredCore('hysteria2', {}, ['sing-box', 'xray']), 'sing-box')
  assert.equal(preferredCore('vless', { vless: 'xray' }, ['sing-box']), 'sing-box')
  assert.equal(preferredCore('tuic', { tuic: 'xray' }), 'sing-box')
  assert.equal(preferredCore('dokodemo-door', {}), 'xray')
  assert.equal(preferredCore('dokodemo-door', {}, ['sing-box']), undefined)
})

test('drafts are isolated per core, protocol and VLESS variant within one dialog', async () => {
  const form = reactive({ core_type: 'sing-box', protocol: 'mixed', vless: { variant: 'tls' }, advanced: {} })
  const scope = effectScope()
  const clear = scope.run(() => useQuickAddDraft(() => form))
  try {
    form.advanced = { listen: '127.0.0.1' }
    form.core_type = 'xray'
    form.protocol = 'vless'
    await nextTick()
    assert.deepEqual(form.advanced, {})
    form.advanced = { sniffing: { enabled: true } }
    form.vless.variant = 'reality-vision'
    await nextTick()
    assert.deepEqual(form.advanced, {})
    form.vless.variant = 'tls'
    await nextTick()
    assert.equal(form.advanced.sniffing.enabled, true)
    form.core_type = 'sing-box'
    form.protocol = 'mixed'
    await nextTick()
    assert.equal(form.advanced.listen, '127.0.0.1')
    clear()
    form.core_type = 'xray'
    form.protocol = 'vless'
    await nextTick()
    assert.deepEqual(form.advanced, {})
  } finally { scope.stop() }
})

test('a partial batch keeps completed links and retries only the remainder', () => {
  const created = [{ id: 1, tag: 'first', port: 30001, link: 'test://local' }]
  const result = quickAddPartialInfo({ created, remaining: 1, failed_port: 30004, partial_error: 'busy' }, 2, 30000)
  assert.deepEqual(result, { isPartial: true, created, remaining: 1, retryPort: 30004, partialError: 'busy' })
  assert.equal(quickAddPartialInfo({ created }, 1, 30001).isPartial, false)
  assert.equal(quickAddPartialInfo({ created, partial_error: 'saved but not applied' }, 1, 30001).isPartial, false)
})
