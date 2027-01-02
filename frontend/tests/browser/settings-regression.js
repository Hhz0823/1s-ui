// Run from an authenticated, disposable local panel in Simplified Chinese.
// No settings write is allowed through, including on a failed assertion.
async page => {
  const url = new URL(page.url())
  if (!['localhost','127.0.0.1','[::1]'].includes(url.hostname) || !url.pathname.endsWith('/settings')) throw Error('Local settings only')
  let posts = 0, initial
  const endpoint = /\/api\/(?:save|restartApp)(?:\?.*)?$/
  const reject = route => { posts++; return route.abort() }
  const check = (ok, message) => { if (!ok) throw Error(message) }
  const age = page.getByRole('spinbutton', {name:'流量过期时限'})
  const save = page.locator('.settings-actions').getByRole('button', {name:'保存'})
  await page.route(endpoint, reject)
  await page.evaluate(() => { window._ask = window.confirm; window._checks=0; window.confirm=()=>{ window._checks++;return false } })
  try {
    await age.waitFor()
    await page.locator('.settings-actions button').first().click()
    await page.locator('.v-dialog:visible .v-card-actions button').first().click()
    check(posts===0,'Panel restarted before confirmation')
    initial = await age.inputValue()
    check(initial !== '0', 'Use a panel with statistics enabled')
    for (const input of ['', '-1', '3.5']) {
      await age.fill(input)
      await page.locator('.settings-body .v-alert').filter({hasText:'之间的整数'}).first().waitFor()
      check(await save.isDisabled(), 'Invalid retention accepted')
    }
    await age.fill('0')
    await save.click()
    const confirmations = await page.evaluate(() => window._checks)
    check(confirmations === 1 && posts === 0, 'Retention reset was not cancelled')
    await age.fill('45')
    await page.getByRole('button', {name:'切换语言'}).click()
    await page.getByText('English', {exact:true}).last().click()
    const english = page.getByRole('spinbutton', {name:'Traffic Maximum Age'})
    await english.waitFor()
    check(await english.inputValue() === '45', 'Language change discarded draft')
    await page.getByRole('button', {name:'Change language'}).click()
    await page.getByText('简体中文', {exact:true}).last().click()
    await age.waitFor()
    check(await age.inputValue() === '45', 'Returning to Chinese lost draft')
    await age.fill(initial)
    await save.waitFor({state:'hidden'})
    return {posts,confirmations}
  } finally {
    if (initial && await age.isVisible()) await age.fill(initial)
    await page.unroute(endpoint, reject)
    await page.evaluate(() => { window.confirm = window._ask; delete window._ask; delete window._checks })
  }
}
