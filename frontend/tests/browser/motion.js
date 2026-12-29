// Start on a local, authenticated, Chinese dashboard with default motion.
async page => {
  if (!['localhost', '127.0.0.1', '[::1]'].includes(new URL(page.url()).hostname)) throw Error('Local test only')
  const wave = page.locator('canvas.spectrum-wave').first()
  const sample = () => wave.evaluate(canvas => {
    const {data} = canvas.getContext('2d').getImageData(0, 0, canvas.width, canvas.height)
    let ink = 0, hash = 0
    for (let i = 3; i < data.length; i += 16) {
      ink += data[i]
      hash = (Math.imul(hash, 31) ^ data[i]) | 0
    }
    if (!ink) throw Error('Blank spectrum')
    return hash
  })
  const check = async (moving, stage) => {
    await page.waitForTimeout(200)
    const a = await sample()
    await page.waitForTimeout(345)
    if ((a !== await sample()) !== moving) throw Error(stage)
  }
  const size = page.viewportSize()
  const oldMode = await page.evaluate(() => localStorage.getItem('uiMotion'))
  try {
    await wave.waitFor()
    await check(true, 'Animation did not start')
    await page.getByRole('button', {name: '暂停粒子动效'}).click()
    await check(false, 'Pause had no effect')
    await page.reload()
    await wave.waitFor()
    await check(false, 'Pause did not persist')
    await page.getByRole('button', {name: '开启粒子动效'}).click()
    await check(true, 'Resume had no effect')
    await page.emulateMedia({reducedMotion: 'reduce'})
    await check(false, 'System motion preference ignored')
    await page.emulateMedia({reducedMotion: 'no-preference'})
    await page.setViewportSize({width: 390, height: 750})
    await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
    await check(false, 'Offscreen animation still running')
    await page.evaluate(() => window.scrollTo(0, 0))
    await check(true, 'Visible animation did not restart')
  } finally {
    await page.emulateMedia({reducedMotion: null})
    if (size) await page.setViewportSize(size)
    await page.evaluate(mode => mode == null ? localStorage.removeItem('uiMotion') : localStorage.setItem('uiMotion', mode), oldMode)
    await page.reload()
  }
}
