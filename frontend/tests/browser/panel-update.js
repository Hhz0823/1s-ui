// Run from an authenticated local settings page. Both version endpoints are mocked.
async page => {
  const base = new URL(page.url())
  if (!['localhost', '127.0.0.1', '[::1]'].includes(base.hostname) || !base.pathname.endsWith('/settings')) {
    throw Error('Open the local panel settings first')
  }
  const api = /\/api\/(version|update)(?:\?|$)/
  const section = page.locator('.version-section')
  const update = section.locator('.version-actions button')
  const controls = section.locator('.version-header button')
  const assert = (ok, reason) => { if (!ok) throw Error(reason) }
  const state = (name) => ({ state: name, version: '1.8.9', started: 123, message: '' })
  const running = { ...state('downloading'), download: { source: 'mirror.example', file: 's-ui-linux-amd64.tar.gz', received: 1024, total: 4096 } }
  const failed = { ...state('failed'), message: 'download failed (mirror.example: download stalled)' }
  let current = '1.8.6', job = running, starts = 0, polls = 0, checks = 0
  const mock = async route => {
    const req = route.request(), url = new URL(req.url())
    const reply = (obj, success = true, msg = '') => route.fulfill({ json: { success, msg, obj } })
    if (url.pathname.endsWith('/update')) {
      starts++
      assert(req.method() === 'POST' && req.postData().includes('check_id=checked'), 'missing check ID')
      job = running
      // The retry starts work, but the HTTP acknowledgement is lost.
      if (starts === 2) return route.abort()
      // Another tab started between the check and confirmation.
      return reply(job, false, ': panel update is already running')
    }
    const poll = url.searchParams.get('view') === 'status'
    if (poll) polls++
    else checks++
    const active = ['downloading', 'installing', 'restarting'].includes(job.state)
    const full = !poll && !active
    return reply({ current, update: job, source: 'stable', latest: full ? '1.8.9' : '',
      check_id: full ? 'checked' : '', update_available: full && current !== '1.8.9', can_update: full })
  }
  await page.route(api, mock)
  try {
    base.search = '?tab=updates'
    await page.goto(base.href)
    await section.getByText('25%', { exact: false }).first().waitFor()
    assert(await update.isDisabled() && await controls.isDisabled(), 'download allowed a second update')
    assert(starts === 0, 'opening settings launched an update')
    await page.reload()
    await section.getByText('mirror.example', { exact: true }).waitFor()
    job = failed
    await section.getByText(/download stalled/).first().waitFor()
    await page.waitForFunction(() => !document.querySelector('.version-actions button')?.disabled)
    assert(polls > 0 && starts === 0, 'failure was not recovered by status polling')
    await page.evaluate(() => {
      window.updateConfirmations = 0
      window.confirm = text => text.includes('1.8.9') && ++window.updateConfirmations > 0
    })
    await update.evaluate(button => { button.click(); button.click() })
    await section.getByText('mirror.example', { exact: true }).waitFor()
    assert(starts === 1 && await page.evaluate(() => window.updateConfirmations) === 1, 'duplicate submission or confirmation')
    assert(await update.isDisabled() && !await page.getByText(/panel update is already running/).count(), 'duplicate request shown as an error')
    job = failed
    await section.getByText(/download stalled/).first().waitFor()
    assert(await update.isEnabled(), 'empty status metadata prevented retry')
    await update.click()
    await section.getByText('mirror.example', { exact: true }).waitFor()
    const confirmations = await page.evaluate(() => window.updateConfirmations)
    assert(starts === 2 && confirmations === 2, 'retry did not start exactly once')
    const reload = page.waitForEvent('load', { timeout: 11000 })
    current = '1.8.9'
    job = state('idle')
    await reload
    await page.waitForFunction(() => [...document.querySelectorAll('.version-section input')].some(input => input.value === '1.8.9'))
    assert(starts === 2 && await update.isDisabled(), 'unexpected submit after restart')
    return { checks, polls, starts, confirmations }
  } finally {
    base.search = ''
    await page.goto(base.href)
    await page.unroute(api, mock)
  }
}
