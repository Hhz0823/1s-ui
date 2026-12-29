// Run on a signed-in local panel. A reset or a lost response must not look like zero traffic.
async page => {
  const origin = new URL(page.url())
  if (!['localhost','127.0.0.1','[::1]'].includes(origin.hostname)) throw Error('Local test only')
  const endpoint = /\/api\/status\?/
  let index = 0
  const feed = route => {
    const u = new URL(route.request().url())
    if (u.origin !== origin.origin || !u.searchParams.get('r')?.includes('dio')) return route.fallback()
    const i = index++
    if (i === 3) return route.fulfill({json:{success:false,msg:'test interruption',obj:null}})
    const sent = [100,12500100,700][i] ?? i*500000
    return route.fulfill({json:{success:true,msg:'',obj:{cpu:20+i,net:{sent,recv:2*sent},dio:{read:i*30,write:i*60}}}})
  }
  const check = (ok,reason) => { if (!ok) throw Error(reason) }
  const previous = await page.evaluate(() => [localStorage.getItem('rateUnit'),localStorage.getItem('networkTrend')])
  await page.route(endpoint,feed)
  try {
    await page.evaluate(() => { localStorage.setItem('rateUnit','bytes');localStorage.setItem('networkTrend','1') })
    await page.reload()
    await page.locator('.network-pulse .rate-unit').click()
    const chart = page.locator('.signal-trend svg')
    await chart.waitFor({timeout:9500})
    const labels = await chart.locator('text').allTextContents()
    check(labels.some(v=>v.includes('Mbps')) && !labels.some(v=>v.includes('B/s')), 'Mixed tick units')
    await chart.focus()
    await page.keyboard.press('End')
    check((await page.locator('.signal-trend .svg-chart__tip').innerText()).includes('Mbps'),'Wrong tooltip units')
    const tools = page.locator('.sample-tools')
    await tools.locator('button').nth(2).click()
    const speed = page.locator('.readout > bdi').first()
    await speed.filter({hasText:'—'}).waitFor({timeout:6800})
    await page.locator('.dash > [role="status"]').first().waitFor({timeout:6800})
    check(await chart.isVisible(),'Interruption discarded history')
    await page.locator('.readout > bdi').first().filter({hasText:/bps/}).waitFor({timeout:9300})
    await page.locator('.dash-card__head .dash-tabs button').nth(1).click()
    check(!(await speed.innerText()).includes('bps'),'Network units changed disk I/O')
  } finally {
    await page.unroute(endpoint,feed)
    await page.evaluate(([unit,trend]) => {
      for (const [key,val] of [['rateUnit',unit],['networkTrend',trend]]) {
        if (val == null) localStorage.removeItem(key)
        else localStorage.setItem(key,val)
      }
    },previous)
    await page.reload()
  }
}
