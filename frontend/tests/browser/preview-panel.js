// Run against a signed-in local Chinese client panel. All edits remain drafts.
async page => {
  const start = new URL(page.url())
  if (!['127.0.0.1', 'localhost', '[::1]'].includes(start.hostname)) throw Error('Local panel only')
  const check = (ok, why) => { if (!ok) throw Error(why) }
  const stop = /\/api\/(save|controller-mode|update)(\?|$)/
  let writes = 0
  const deny = route => {
    if (route.request().method() === 'GET') return route.continue()
    writes++
    return route.abort()
  }
  const dialog = page.locator('.v-dialog.v-overlay--active').last()
  const open = async button => {
    await button.click()
    await dialog.waitFor()
    await dialog.locator('.v-card').first().waitFor()
  }
  const close = async () => {
    await page.keyboard.press('Escape')
    await dialog.waitFor({state:'hidden'})
  }
  const visit = async path => {
    await page.goto(new URL(path, start).href)
    await page.waitForSelector('.app-page')
  }
  await page.route(stop,deny)
  const acceptDiscard = dialog => dialog.accept()
  page.on('dialog',acceptDiscard)
  try {
    await page.locator('.network-pulse').waitFor()
    const trend = page.locator('.pulse-tools button').first()
    await trend.click()
    await page.locator('.signal-trend svg').waitFor({timeout:10500})
    check(!await page.locator('.network-pulse canvas').count(),'Animation still allocated in chart mode')
    await trend.click()
    await page.locator('.network-pulse canvas').waitFor()
    for (const id of ['logs','usage','backup']) {
      await open(page.locator('#dashboard-'+id))
      await close()
    }
    await page.locator('[data-stat="online"]').click()
    await page.locator('.account-filters [data-state="online"][aria-pressed="true"]').waitFor()
    await page.locator('.account-filters [data-state="online"]').click()
    await page.locator('.account-filters [data-state=""][aria-pressed="true"]').waitFor()
    await visit('basics')
    const clash = page.locator('.v-expansion-panel').filter({hasText:'Clash API'}).last()
    await clash.locator('.v-expansion-panel-title').click()
    const toggle = clash.locator('input[type=checkbox]').first()
    await toggle.waitFor()
    const wasChecked = await toggle.isChecked()
    if (!wasChecked) await toggle.press('Space')
    const key = clash.locator('input[type=password]')
    const initial = await key.inputValue()
    await key.fill('draft-regression')
    await clash.locator('.v-switch label').first().click()
    await key.waitFor({state:'hidden'})
    await toggle.press('Space')
    await key.waitFor()
    check(await key.inputValue() === 'draft-regression', 'API draft lost on toggle')
    await key.fill(initial)
    if (!wasChecked) await toggle.press('Space')
    await visit('dns')
    await open(page.getByRole('button',{name:'添加 DNS 服务器',exact:true}).first())
    await dialog.getByRole('textbox',{name:'标签',exact:true}).fill('draft-local')
    const dnsOptions=dialog.locator('.advanced-toggle')
    check(await dnsOptions.getAttribute('aria-expanded')==='false','DNS dial options leaked')
    const type=dialog.locator('.dns-basics .v-select .v-field')
    const choose=async name=>{
      await type.click()
      await page.locator('.v-overlay--active.v-menu').getByRole('option',{name,exact:true}).click()
    }
    await choose('HTTPS')
    const patch=dialog.getByRole('button',{name:'加入草稿',exact:true})
    check(await patch.isDisabled(),'Missing DNS server address')
    await dialog.getByRole('textbox',{name:'地址',exact:true}).fill('127.0.0.1')
    await dnsOptions.click()
    const path=dialog.locator('.dns-options > .v-text-field input').first()
    await path.fill('/local-query')
    await choose('UDP')
    await choose('HTTPS')
    check(await path.inputValue()==='/local-query','DNS transport draft lost')
    await dnsOptions.click()
    await patch.click()
    await page.locator('.resource-name').filter({hasText:'draft-local'}).waitFor()
    await open(page.getByRole('button',{name:'添加 DNS 规则',exact:true}).first())
    await close()
    const row = page.getByRole('row').filter({hasText:'draft-local'})
    await open(row.getByRole('button',{name:'删除',exact:true}))
    await dialog.getByRole('button',{name:'删除',exact:true}).click()
    await row.waitFor({state:'hidden'})
    await visit('rules')
    for (const name of ['新建分流','高级规则','导入']) {
      await open(page.getByRole('button',{name,exact:true}).first())
      await close()
    }
    check(writes===0,'Unexpected data write')
    return {dashboard:true,filters:true,apiDraft:true,dns:true,routing:true,writes}
  } finally {
    await page.unroute(stop,deny)
    if (!await page.locator('.list-unsaved:visible').count()) await page.goto(start.href)
    page.off('dialog',acceptDiscard)
  }
}
