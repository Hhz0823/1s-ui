// Run on a signed-in local desktop /agents page, using playwright-cli run-code.
// Two local records exercise a saved filter and a fleet-wide alert in a different group.
async page => {
  const base = new URL(page.url())
  if (!['localhost', '127.0.0.1', '[::1]'].includes(base.hostname) || !base.pathname.endsWith('/agents')) {
    throw Error('Open the local server monitor first')
  }
  const check = (ok, message) => { if (!ok) throw Error(message) }
  const endpoint = /\/api\/agents(?:\?.*)?$/
  const mock = route => route.fulfill({json:{success:true, msg:'', obj:[
    {id:1, name:'Example A', group:'North', region:'JP', online:true, report:{}},
    {id:2, name:'Example B', group:'South', region:'FR', online:false, report:{}},
  ]}})
  const original = await page.evaluate(() => localStorage.getItem('monitorGroup'))
  const search = page.locator('.search-field input')
  const popup = page.locator('.page-search input')
  const focused = loc => loc.evaluate(el => el.matches(':focus'))
  await page.route(endpoint, mock)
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
  } finally {
    await page.unroute(endpoint, mock)
    await page.evaluate(value => value == null ? localStorage.removeItem('monitorGroup') : localStorage.setItem('monitorGroup', value), original)
    await page.reload()
  }
}
