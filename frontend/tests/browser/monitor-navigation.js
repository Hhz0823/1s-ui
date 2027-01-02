// Run on a signed-in local desktop /agents page, using playwright-cli run-code.
// Two local records exercise a saved filter and a fleet-wide alert in a different group.
async page => {
  const base = new URL(page.url())
  if (!['localhost', '127.0.0.1', '[::1]'].includes(base.hostname) || !base.pathname.endsWith('/agents')) {
    throw Error('Open the local server monitor first')
  }
  const check = (ok, message) => { if (!ok) throw Error(message) }
  const endpoint = /\/api\/agents(?:\?.*)?$/
  const timeline = /\/api\/agents\/timeline$/
  const end = Math.floor(Date.now()/60000)*60
  const point = {cpu:10,mem:12,down:0,up:300,ping:null,loss:null}
  const history = route => route.fulfill({json:{success:true,msg:'',obj:{end,points:[
    {...point,id:1,time:end-180,down:100}, {...point,id:1,time:end-60},
    {...point,id:2,time:end-180,down:500},
  ]}}})
  const mock = route => route.fulfill({json:{success:true, msg:'', obj:[
    {id:1, name:'Example A', group:'North', region:'JP', online:true, report:{}},
    {id:2, name:'Example B', group:'South', region:'FR', online:false, report:{}},
  ]}})
  const original = await page.evaluate(() => localStorage.getItem('monitorGroup'))
  const search = page.locator('.search-field input')
  const popup = page.locator('.page-search input')
  const focused = loc => loc.evaluate(el => el.matches(':focus'))
  await page.route(endpoint, mock)
  await page.route(timeline, history)
  try {
    await page.reload()
    const group = page.locator('#server-filters select').nth(1)
    await group.selectOption('North')
    await search.fill('Example A')
    const alert = page.locator('.alert-filter')
    await alert.click()
    check(await page.getByText('Example B', {exact:true}).first().isVisible(), 'The alert must include other groups')
    await alert.click()
    check(await group.inputValue() === 'North' && await search.inputValue() === 'Example A', 'Filter was not restored')
    await page.reload()
    await search.waitFor()
    check(await group.inputValue() === 'North', 'The alert overwrote the saved group')
    await search.focus()
    await page.keyboard.press('Control+k')
    await popup.waitFor()
    await page.waitForFunction(() => document.activeElement?.matches('.page-search input'))
    await popup.fill('agents')
    for (const key of ['ArrowDown','Enter']) {
      const handled = await popup.evaluate((el, key) => el.dispatchEvent(
        new KeyboardEvent('keydown', {key, isComposing:true, cancelable:true, bubbles:true})
      ), key)
      check(handled && await focused(popup), 'Composing ' + key + ' was intercepted')
    }
    await page.keyboard.press('ArrowDown')
    check(await focused(page.locator('.search-results a').first()), 'First result did not receive focus')
    await page.keyboard.press('ArrowUp')
    check(await focused(popup), 'Up did not return to the search field')
    await popup.fill('no-match-012345')
    await page.keyboard.press('ArrowDown')
    check(await focused(popup), 'No-match search lost focus')
    await page.keyboard.press('Escape')
    // Reopen before the previous dialog's leave animation has finished.
    await page.keyboard.press('Control+k')
    await page.waitForFunction(() => document.activeElement?.matches('.page-search input') && document.activeElement.value === '')
    await page.keyboard.press('Escape')
    await page.waitForFunction(() => document.activeElement?.matches('.search-field input'))
    await page.keyboard.press('Control+k')
    await popup.fill('Example B')
    await page.locator('.search-results a[href$="agents/2"]').waitFor()
    await popup.fill('replay')
    await page.keyboard.press('Enter')
    const dialog = page.locator('.replay')
    const slider = dialog.locator('input[type=range]')
    await slider.waitFor()
    check(await slider.inputValue() === '59', 'Newest sample not selected')
    await dialog.locator('.scrub button').click()
    check(await slider.inputValue() === '57', 'Peak time not located')
    check(await dialog.locator('tbody tr').first().innerText().then(text=>text.includes('Example B')), 'Wrong peak ranking')
    await dialog.locator('tbody input').first().check()
    check(await dialog.locator('.legends').innerText().then(text=>text.includes('Example B')), 'Comparison ignored selection')
    await page.keyboard.press('Escape')
    const bandwidth = page.locator('.bandwidth [role="tab"][data-metric="bandwidth"]')
    await bandwidth.press('ArrowRight')
    const load = page.locator('.bandwidth [role="tab"][data-metric="load"][aria-selected="true"]')
    await load.waitFor()
    check(await focused(load), 'Metric tabs did not follow the keyboard')
    check(await page.locator('.bandwidth [role="tabpanel"]:visible').count() === 1, 'Hidden charts still visible')
    await page.locator('.bandwidth .graph svg[tabindex]').press('End')
    await page.locator('.bandwidth .graph svg[tabindex]').press('Enter')
    await dialog.locator('.metric-list button[aria-pressed=true]').filter({hasText:'CPU'}).waitFor()
    check(await slider.inputValue()==='59','Chart inspection dropped the minute')
    await page.keyboard.press('Escape')
    await page.locator('.wall-action').click()
    const wall=page.locator('.watch-room')
    await wall.waitFor()
    check(!(await wall.innerText()).includes('Example'), 'Wall exposed a server name')
    await wall.locator('.alert-filter').click()
    check(await wall.locator('article.offline').count()===1 && await wall.locator('article').count()===1, 'Wall attention filter failed')
    await page.keyboard.press('Escape')
    check(await group.inputValue() === 'North', 'Wall leaked its filters to the live page')
  } finally {
    await page.unroute(endpoint, mock)
    await page.unroute(timeline, history)
    await page.evaluate(value => value == null ? localStorage.removeItem('monitorGroup') : localStorage.setItem('monitorGroup', value), original)
    await page.reload()
  }
}
