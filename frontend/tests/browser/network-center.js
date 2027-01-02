// Run with playwright-cli run-code on a signed-in local /network-center?tab=cores.
// Open the forms actually advertised by this build. Never save an entry.
async page => {
  const base = new URL(page.url())
  if (!['localhost', '127.0.0.1', '[::1]'].includes(base.hostname) || !base.pathname.endsWith('/network-center')) {
    throw Error('Open the network center of a local test panel')
  }
  const check = (v,message) => { if(!v) throw Error(message) }
  const matrix = page.locator('.compatibility')
  base.search = '?tab=cores'
  await page.goto(base.href)
  await matrix.waitFor()
  check(await matrix.locator('tbody tr').count() === 20, 'Incomplete catalog')
  await matrix.locator('.nc-options button').nth(1).click()
  check(await matrix.locator('tbody tr').count() === 8, 'Shared catalog')
  await matrix.locator('.nc-options button').first().click()
  const links = await matrix.locator('tbody a.create').evaluateAll(items => items.map(item => item.href))
  check(links.length > 0, 'Use a writable profile')
  for(const href of links) {
    const {searchParams:q} = new URL(href)
    await page.goto(href)
    const dialog = page.locator('.v-dialog .v-card').first()
    const options = dialog.locator(q.get('create') === 'quick'
      ? '.protocol-choice .v-autocomplete, .fixed-core, .quick-cores input:checked + span'
      : '.v-select .v-select__selection-text')
    await options.nth(1).waitFor()
    const [type, engine] = await options.allInnerTexts()
    const normalize = v => v.toLowerCase().replace(/[- ]/g,'')
    check(normalize(type).includes(normalize(q.get('protocol'))), 'Unexpected protocol on '+q.get('protocol'))
    check(normalize(engine).includes(normalize(q.get('engine'))), 'Unexpected core on '+type)
    const pane=page.locator('.v-dialog .inbound-options:visible')
    const toggle=dialog.locator('.advanced-toggle')
    check(await toggle.getAttribute('aria-expanded')==='false' && !await pane.count() &&
      !await dialog.locator('.json-trigger:visible').count(), 'Advanced controls visible by default on '+type)
    await toggle.click()
    await pane.waitFor()
    check(await pane.getAttribute('data-protocol')===q.get('protocol'), 'Wrong protocol settings on '+type)
    check(normalize(await pane.getAttribute('data-core')).includes(normalize(q.get('engine'))), 'Wrong settings engine on '+type)
    check(await dialog.locator('[data-option]:visible').count()>=2, 'Missing dedicated controls on '+type)
    const inactive = pane.locator('.v-field:not(.v-field--active) :is(input,textarea)[placeholder]:not([placeholder=""])')
    const overlapped = await inactive.evaluateAll(inputs=>inputs.some(el=>Number(getComputedStyle(el,'::placeholder').opacity)>0))
    check(!overlapped,'Placeholder overlaps field label on '+type)
    if(q.get('protocol') === 'tuic') {
      const timeout = pane.locator('[data-option="auth_timeout"] input').first()
      const save = dialog.locator('.quick-add-dialog-actions button').last()
      await timeout.fill('invalid')
      check(await save.isDisabled(), 'Invalid TUIC timeout accepted')
      await toggle.click()
      check(await save.isDisabled() && await toggle.locator('[role=status]').isVisible(), 'Hidden error lost')
      await toggle.click()
      check(await timeout.inputValue()==='invalid', 'Collapsed field lost its draft')
      await timeout.fill('3s')
      check(await save.isEnabled(), 'Corrected TUIC timeout still blocked')
    }
    if(q.get('protocol') === 'shadowtls' || q.get('protocol') === 'hysteria') {
      check(await dialog.locator('.v-card-actions button').last().isDisabled(), 'Missing required settings accepted')
    }
    await page.keyboard.press('Escape')
    await dialog.waitFor({state:'hidden'})
  }
  await page.goto(base.href)
  await matrix.locator('.nc-link').click()
  const cf = page.locator('.cf-proxy')
  const domain = cf.locator('input[placeholder="panel.example.com"]')
  await domain.fill('https://example.com')
  check(await cf.locator('.config header button').last().isDisabled(), 'Bad origin allowed')
  await domain.fill('edge.example.org')
  check((await cf.locator('pre').innerText()).includes('server_name edge.example.org;'), 'Wrong Nginx host')
  await cf.locator('.nc-options button').nth(1).click()
  check((await cf.locator('pre').innerText()).includes('reverse_proxy http://127.0.0.1:'), 'Wrong Caddy address')
  await page.goto(base.href)
  await matrix.waitFor()
  const origin=new URL(base)
  origin.search='?tab=cloudflare&entry=new'
  await page.goto(origin.href)
  const cfToggle=cf.locator('.advanced-toggle')
  await cfToggle.waitFor()
  check(await cfToggle.getAttribute('aria-expanded')==='false','New origin exposes advanced transport')
  await cfToggle.click()
  check(await cf.locator('.advanced-content .v-select').isVisible(),'Missing origin transport')
  await page.goto(base.href)
  await matrix.waitFor()
  const oneCore = page.locator('.network-center nav.summary button').filter({hasText:'1S-Core'})
  let shortcuts=0
  if (await oneCore.isVisible()) {
    for (const type of ['proxy','xray']) {
      await oneCore.click()
      await page.locator('.onecore .core-info').waitFor()
      const shortcut = page.locator('.handoff[href$="create='+type+'"]')
      if (await shortcut.count()) {
        shortcuts++
        await shortcut.click()
        const dialog = page.locator('.v-dialog:visible')
        if (type==='xray') await dialog.locator('.native-exit').waitFor()
        else check((await dialog.locator('.v-select').first().innerText()).includes('SOCKS'), 'Wrong proxy shortcut')
        await page.keyboard.press('Escape')
        await dialog.waitFor({state:'hidden'})
      }
      await page.goto(base.href)
      await matrix.waitFor()
    }
  }
  return {forms:links.length,shortcuts}
}
