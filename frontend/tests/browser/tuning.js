// Run with playwright-cli on a signed-in, full-control local /settings page.
// Intercept tuning and pairing requests. This check never writes kernel settings.
async page => {
  const base = new URL(page.url())
  if (!['localhost','127.0.0.1','[::1]'].includes(base.hostname) || !base.pathname.endsWith('/settings')) {
    throw Error('Open local panel settings first')
  }
  const requests = []
  const calls = '**/api/network-center/tuning'
  const access = '**/api/network-center/tuning/access'
  const nodes = /\/api\/agents(?:\?.*)?$/
  const respond = (route,obj) => route.fulfill({json:{success:true,obj}})
  const node = {id:23,name:'QA-Relay',online:true,managed:true,ws_secure:true,report:{panel:{capabilities:['network.tuning.v1']}}}
  const servers = route => respond(route,[node,{...node,id:24,name:'Offline',online:false}])
  const status = route => respond(route,{target:0,monitor:true,expires_at:0})
  const plan = route => {
    const q=route.request().postDataJSON()
    requests.push(q)
    return respond(route,{
      supported:true,mode:'off',profile:q.profile==='adaptive'?'balanced':q.profile,memory:1073741824,
      tcp:1,udp:1,congestion:'cubic',qdisc:'fq_codel',algorithms:['cubic','bbr'],
      rows:[{key:'net.ipv4.tcp_congestion_control',current:'cubic',target:'bbr',status:'change'}],
      ...(q.action==='preview'?{token:'mock',expires:Math.floor(Date.now()/1000)+300}:{})
    })
  }
  await page.route(nodes,servers)
  await page.route(calls,plan)
  await page.route(access,status)
  try {
    base.search='?tab=t5&target=24'
    await page.goto(base.href)
    await page.locator('.tune-settings .v-alert').waitFor()
    if(requests.length)throw Error('Offline server silently changed to local host')
    await page.locator('.quick-actions').click()
    await page.locator('.scopes [aria-pressed=true]').waitFor()
    await page.keyboard.press('Escape')
    await page.locator('.find-page').click()
    await page.locator('.page-search input').fill('QA-Relay BBR')
    await page.locator('.search-results a[href*="target=23"]').click()
    await page.locator('.strategy-list button').nth(1).click()
    await page.locator('.host-tune .controls button').click()
    await page.locator('.confirm').waitFor()
    if(!await page.locator('.parameter-list').evaluate(el=>el.open))throw Error('Hidden diff')
    await page.locator('.confirm button').first().click()
    await page.locator('.host-tune .controls').waitFor()
    if(!requests.some(q=>q.profile==='bbr'&&q.action==='preview') ||
      requests.some(q=>q.target!==23 || q.action==='apply'))throw Error('Wrong target or unexpected apply')
    return 'read, BBR preview and cancel for the selected peer only'
  }finally{
    await page.unroute(nodes,servers)
    await page.unroute(calls,plan)
    await page.unroute(access,status)
    base.search='?tab=t5'
    await page.goto(base.href)
  }
}
