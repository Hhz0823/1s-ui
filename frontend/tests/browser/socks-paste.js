// Open a signed-in local panel's /outbounds page in Simplified Chinese, then run
// playwright-cli run-code "$(cat frontend/tests/browser/socks-paste.js)".
// Reject creation at the API boundary so the test never provisions nodes.
async page => {
  const { origin, hostname } = await page.evaluate(() => ({ origin: location.origin, hostname: location.hostname }))
  if (!['127.0.0.1', 'localhost', '[::1]'].includes(hostname)) throw Error('Use a local test panel')
  const requests = []
  const reject = async route => {
    requests.push(route.request().postDataJSON())
    await route.fulfill({ json: { success: false, msg: 'Paste regression check' } })
  }
  const endpoint = '**/relay/create'
  await page.route(endpoint, reject)
  try {
    await page.locator('.outbounds-tools').getByRole('button', { name: '更多', exact: true }).click()
    await page.getByText('旧版直连映射',{exact:true}).last().click()
    const field = page.getByPlaceholder('192.0.2.10:1080:user:password')
    const first = '192.0.2.10:1080:user:p:a:ss'
    const second = 'socks5://user:pass@[2001:db8::11]:1080'
    const dialog=page.getByRole('dialog')
    const toggle=dialog.locator('.advanced-toggle')
    if(await toggle.getAttribute('aria-expanded')!=='false')throw Error('Transport should start collapsed')
    await field.fill(first)
    if (requests.length) throw Error('Typing submitted a batch')

    await field.evaluate((el,value)=>{
      el.value=value
      el.dispatchEvent(new InputEvent('input',{bubbles:true,inputType:'insertFromPaste'}))
    },[first,'','# comment',second].join('\n'))
    const submit=page.getByRole('dialog').getByRole('button',{name:/创建.*2|2.*VLESS/})
    await submit.waitFor()
    const port=dialog.locator('.import-fields input[type=number]')
    const start=await port.inputValue()
    await port.fill('65535')
    if(!await submit.isDisabled())throw Error('Batch exceeds the highest allowed port')
    await port.fill(start)
    await toggle.click()
    await dialog.locator('.advanced-content .v-select').first().waitFor()
    await toggle.click()
    if(requests.length) throw Error('Paste submitted a batch')
    await page.evaluate(()=>{window.confirm=()=>false})
    await submit.click()
    if(requests.length) throw Error('Cancelled batch submitted')
    await page.evaluate(()=>{window.confirm=()=>true})
    const response = page.waitForResponse(r => r.url().endsWith('/relay/create'), { timeout: 7000 })
    await submit.click()
    await response
    await page.getByRole('dialog').getByText('Paste regression check', { exact: true }).waitFor()
    if (requests.length !== 1 || requests[0].count !== 2 || requests[0].protocol !== 'vless' ||
        requests[0].transport !== 'ws' || requests[0].mode !== 'upstream' || requests[0].upstream_text !== await field.inputValue()) {
      throw Error('Explicit confirmation must submit the edited list exactly once with one node per entry')
    }
  } finally {
    await page.unroute(endpoint, reject)
    await page.reload()
  }
}
