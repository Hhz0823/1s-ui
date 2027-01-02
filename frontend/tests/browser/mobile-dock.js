// Run on a loopback /agents or /rules page with enough test rows to scroll.
async (page, resizeTo) => {
  const url = new URL(page.url())
  if (!['localhost','127.0.0.1','[::1]'].includes(url.hostname)) throw Error('Local panel only')
  const viewport = resizeTo ?? page.viewportSize()
  const agents = url.pathname.endsWith('/agents')
  const selector = agents ? '.node-footer button' : '.r-item .r-controls button[aria-haspopup]'
  const button = page.locator(selector).last()
  const dock = page.locator('.workspace-dock')
  await page.addInitScript(() => {
    window.resizeErrors = []
    window.addEventListener('error', e => {
      if (e.message?.includes('ResizeObserver')) window.resizeErrors.push(e.message)
    })
  })
  await page.reload()
  await button.waitFor()
  if (resizeTo) await page.setViewportSize(resizeTo)
  const mobile = viewport.width < 960
  await dock.waitFor({state:mobile?'visible':'hidden'})
  await page.evaluate(async () => {
    await document.fonts.ready
    window.scrollTo(0,document.documentElement.scrollHeight)
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
  })
  const bounds = await button.evaluate(el => {
    const r = el.getBoundingClientRect(), nav = document.querySelector('.workspace-dock')?.getBoundingClientRect()
    const x = r.x + r.width/2, y = r.y + r.height/2
    return {x,y,scrollY,bottom:r.bottom,limit:nav?.top ?? innerHeight,dockBottom:nav?.bottom,hit:el.contains(document.elementFromPoint(x,y))}
  })
  if (!bounds.scrollY || !bounds.hit || bounds.bottom>bounds.limit || (mobile && Math.abs(bounds.dockBottom-viewport.height)>1))
    throw Error('Last action or dock out of view: '+JSON.stringify(bounds))
  await page.mouse.click(bounds.x,bounds.y)
  await page.waitForFunction(selector => [...document.querySelectorAll(selector)].at(-1)?.getAttribute('aria-expanded')==='true', selector)
  const errors = await page.evaluate(() => window.resizeErrors)
  if (errors.length) throw Error(errors.join(', '))
  return bounds
}
