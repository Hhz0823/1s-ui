// Run with playwright-cli run-code on docs/index.html served from a loopback address.
async page => {
  const origin = new URL(page.url())
  if (!['localhost', '127.0.0.1', '[::1]'].includes(origin.hostname)) throw Error('Open the local project site')
  const images = new Set()
  const check = async () => {
    const url = await page.locator('.stage img').evaluate(async image => {
      await image.decode()
      const tabs = document.querySelector('.views')
      if (document.documentElement.scrollWidth > innerWidth || tabs.scrollWidth > tabs.clientWidth) throw Error('Overflow')
      if (image.currentSrc !== document.querySelector('#expand').href) throw Error('Wrong original')
      const dark = document.querySelector('#theme').getAttribute('aria-pressed') === 'true'
      if (!image.currentSrc.endsWith(dark ? '-dark.png' : '-light.png')) throw Error('Wrong theme')
      return image.currentSrc
    })
    images.add(url)
  }
  const theme = page.locator('#theme')
  for (const dark of [false, true]) {
    if ((await theme.getAttribute('aria-pressed')) !== String(dark)) await theme.click()
    for (const width of [1280, 390, 320]) {
      await page.setViewportSize({width, height: 820})
      for (const link of await page.locator('.views a').all()) {
        await link.click()
        await check()
        const mobile = page.locator('#mobile-view')
        if (await mobile.isVisible()) {
          await mobile.click()
          await check()
          await mobile.click()
        }
      }
    }
  }
  if (images.size !== 14) throw Error('Incomplete gallery')
  await page.keyboard.press('Control+k')
  await page.locator('#search-input').fill('BBR')
  await page.locator('#search-input').press('Enter')
  await check()
  if (!(await page.locator('.views [aria-current=true]').textContent()).includes('BBR')) throw Error('Wrong search target')
  await page.keyboard.press('Control+k')
  await page.locator('#search-input').fill('Windows')
  const firstResult = await page.locator('#search-results a').first().getAttribute('href')
  if (!firstResult.endsWith('windows-x64.zip')) throw Error('Expected the Windows package before the preview')
  await page.keyboard.press('Escape')
  return {images: images.size}
}
