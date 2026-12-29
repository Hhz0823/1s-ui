// Local preview client with Chinese locale. Leave the expiry draft unsaved.
async page => {
  const start = new URL(page.url())
  if (!['localhost','[::1]','127.0.0.1'].includes(start.hostname) || !start.pathname.endsWith('/clients')) throw Error('Local clients page only')
  const api = /\/api\/save(?:\?|$)/
  let writes = 0
  const stop = r => {writes++;return r.abort()}
  const edit = async () => {
    await page.locator('.clients-tools button').first().click()
    await page.locator('input[id^=expiry-]').waitFor()
    await page.locator('input[id^=expiry-]').click()
  }
  await page.route(api,stop)
  try {
    await edit()
    const modal = page.locator('.v-dialog.v-overlay--active').last()
    const field = modal.locator('input[type=datetime-local]')
    await field.fill('2028-02-29T19:31:18')
    await modal.getByRole('button',{name:'提交',exact:true}).click()
    const expiry=page.locator('input[id^=expiry-]')
    await expiry.click()
    if(await field.inputValue()!=='2028-02-29T19:31:18') throw Error('Time zone or seconds changed')
    await modal.getByRole('button',{name:'重置',exact:true}).click()
    if(!(await expiry.inputValue()).includes('无限')) throw Error('Reset did not clear expiry')
    const size = () => page.evaluate(()=>performance.getEntriesByType('resource')
      .filter(entry=>entry.name.includes('/assets/')).reduce((n,entry)=>n+entry.decodedBodySize,0))
    const nativeBytes = await size()
    await page.evaluate(()=>localStorage.setItem('locale','fa'))
    await page.reload()
    await page.locator('.clients-tools button').first().click()
    await page.locator('.vpd-main').first().waitFor({state:'attached'})
    await page.locator('input[id^=expiry-]').click()
    await page.locator('.vpd-content').first().waitFor()
    if(writes)throw Error('Unexpected save')
    return {nativeBytes,persianBytes:await size(),writes}
  } finally {
    await page.unroute(api,stop)
    await page.evaluate(()=>localStorage.setItem('locale','zhHans'))
    await page.goto(start.href)
  }
}
