import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, nextTick, reactive } from 'vue'
import { useQuickAddDraft } from '../src/utils/quickAddDraft.ts'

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
