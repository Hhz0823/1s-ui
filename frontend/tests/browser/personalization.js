// Start on the full controller's local /inbounds page with a fresh Chinese browser profile.
async page => {
  const here = new URL(page.url())
  if (!['localhost','127.0.0.1','[::1]'].includes(here.hostname) || !here.pathname.endsWith('/inbounds')) {
    throw Error('Local inbound editor required')
  }
  const root = new URL('./',here).href
  const check = (ok, hint) => { if (!ok) throw Error(hint) }
  const pin = page.locator('.pin-page')
  const pinned = page.locator('[data-area="fleet.pinned"] a[href$="/inbounds"]')
  const theme = page.locator('.mode-switch')
  const mode = async value => page.waitForFunction(v => document.documentElement.dataset.surface === v, value)
  const snapshot = await page.evaluate(() => ({...localStorage}))
  try {
    await pin.click()
    await pinned.waitFor()
    check(await page.locator('.rail-group a[href$="/inbounds"]').count() === 1, 'Duplicate favorite')
    await page.reload()
    await pinned.waitFor()
    await page.locator('.find-page').click()
    const matches = page.locator('.search-results a[href$="/inbounds"]')
    await matches.first().waitFor()
    check(await matches.count() === 1, 'Duplicate search result')
    await page.keyboard.press('Escape')
    await theme.locator('[data-theme=ops]').click()
    await mode('light')
    await page.emulateMedia({colorScheme:'dark'})
    await page.reload()
    await mode('light')
    await theme.locator('[data-theme=system]').click()
    await mode('dark')
    await page.emulateMedia({colorScheme:'light'})
    await mode('light')
    await page.goto(root + 'settings?tab=t1')
    await page.locator('.start-page .v-field').click()
    await page.locator('.v-overlay--active .v-list-item').filter({hasText:'入站管理'}).first().click()
    await page.goto(root)
    await page.waitForURL(root+'inbounds')
    await page.setViewportSize({width:360,height:760})
    await pin.click()
    await page.waitForFunction(() => document.querySelector('.pin-page')?.getAttribute('aria-pressed') === 'false')
    await page.evaluate(() => {
      const name = Object.keys(localStorage).find(k=>k.endsWith(':full:home'))
      if(!name) throw Error('No start page stored')
      localStorage.setItem(name,'//invalid.example/redirect')
    })
    await page.goto(root)
    await page.waitForURL(root+'agents')
    check(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), 'Navigation overflows the phone')
  } finally {
    await page.setViewportSize({width:1440,height:900})
    await page.emulateMedia({colorScheme:'dark'})
    await page.evaluate(saved => {
      for (const k of Object.keys(localStorage)) if (k.startsWith('nav:') || k==='theme') localStorage.removeItem(k)
      for (const [k,v] of Object.entries(saved)) if (k.startsWith('nav:') || k==='theme') localStorage.setItem(k,v)
    },snapshot)
    await page.goto(here.href)
  }
}
