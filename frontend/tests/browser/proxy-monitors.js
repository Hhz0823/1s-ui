// Run only on a disposable, authenticated Chinese panel. No real checks or writes.
async page => {
  const start = new URL(page.url())
  if(!['localhost','127.0.0.1','[::1]'].includes(start.hostname)||!start.pathname.endsWith('/proxy-monitors'))throw Error('Local monitor page only')
  const now=Math.floor(Date.now()/1000), bucket=Math.floor(now/240)*240
  const items=['down','up','paused','up','unknown','down'].map((status,i)=>({
    id:i+1,name:'Fixture '+(i+1),type:i===0?'socks5':'node',protocol:i===0?'':'vless',interval:60,host:'demo.invalid',port:443,
    enabled:status!=='paused',status,server_id:i===5?5:1,node_server_id:1,server_name:'Probe',username:'',has_password:i===0,
    last:{time:now-(i===3?180:1),ok:status==='up',latency_ms:12},recent:[],target:'',checks:1,uptime:status==='up'?100:0,
  }))
  const route=/\/api\/proxy-monitors(?:\/|\?|$)/
  const probed=[],writes=[]
  let release
  const hold=new Promise(resolve=>{release=resolve})
  const stub=async r=>{
    const req=r.request(),url=new URL(req.url())
    const key=url.pathname.split('/proxy-monitors')[1]
    const send=obj=>r.fulfill({json:{success:true,obj}})
    if(req.method()==='GET'){
      if(!key)return send(items)
      if(key==='/1')return send({...items[0],exit_ips:[],failures:[],range:86400,points:[
        {time:bucket-720,checks:2,failures:0,latency_ms:54,max_ms:97},
        {time:bucket-480,checks:2,failures:2,latency_ms:0,max_ms:0},
        {time:bucket,checks:1,failures:0,latency_ms:15,max_ms:15},
      ]})
    }
    if(key.endsWith('/check')){
      const id=Number(key.split('/')[1])
      probed.push(id)
      if(probed.length===1)await hold
      if(id===5)return r.fulfill({json:{success:false,msg:'Fixture error'}})
      return send({ok:id===4,time:now,latency_ms:42})
    }
    writes.push(key)
    return r.abort()
  }
  const check=(ok,msg)=>{if(!ok)throw Error(msg)}
  await page.route(route,stub)
  try{
    await page.goto(start.href+'?server=1&scope=probe')
    const cards=page.locator('.pm-card')
    await cards.first().waitFor()
    check(await cards.count()===5 && await page.locator('.pm-card[data-state="stale"]').count()===1,'Source/probe or freshness error')
    await page.locator('button[data-state=issues]').click()
    check(await cards.count()===3,'Down, unknown and stale must all be visible')
    await page.locator('.pm-breakdown button[data-state=stale]').click()
    check(await cards.count()===1 && await cards.first().getAttribute('data-state')==='stale','Stale filter')
    await page.locator('.pm-context button').click()
    check(await cards.count()===5,'Clearing filters lost the probe scope')
    const search=page.locator('.pm-search input')
    await page.keyboard.press('/')
    await page.locator('.pm-search input:focus').waitFor()
    await search.fill('socks5')
    check(await cards.count()===1,'Protocol lookup')
    await page.locator('.pm-name').click()
    const dialog=page.locator('.pm-detail')
    await dialog.locator('.svg-chart__failures').waitFor()
    check((await dialog.locator('.pm-summary').innerText()).includes('97 ms'),'Incorrect peak')
    await dialog.locator('.pm-chart svg[tabindex]').press('End')
    check((await dialog.locator('.svg-chart__tip').innerText()).includes('15 ms'),'Missing last sample')
    await page.keyboard.press('ArrowLeft')
    check((await dialog.locator('.svg-chart__tip').innerText()).includes('缺测'),'Missing sample connected')
    await page.keyboard.press('Escape')
    await dialog.waitFor({state:'hidden'})
    await search.fill('')
    const retry=page.locator('.pm-recheck')
    await retry.click()
    await page.locator('.pm-retry button').click()
    release()
    await retry.waitFor()
    check(probed.join(',')==='1','Cancellation did not stop new probes')
    await search.fill('vless')
    await retry.click()
    await retry.waitFor()
    check(probed.join(',')==='1,4,5','Rechecked outside selection or skipped stale probe '+probed)
    await page.getByText(/恢复 1 项.*请求失败 1 项/).waitFor()
    await search.fill('socks5')
    await page.locator('.pm-card-actions button').nth(1).click()
    const form=page.locator('.pm-editor')
    const save=page.locator('.v-dialog:visible .v-card-actions .v-btn').last()
    await form.locator('.advanced-toggle[aria-expanded=false]').waitFor()
    await form.locator('input[type=number]').fill('444')
    check(await save.isDisabled(),'Changed endpoint retained a stored password')
    await form.locator('input[type=password]').fill('dummy')
    check(await save.isEnabled(),'Valid proxy draft rejected')
    await form.locator('.pm-kind .v-btn').nth(1).click()
    check(await save.isDisabled(),'Empty node link reused proxy endpoint')
    await form.locator('textarea:not([readonly])').first().fill('vless://sample.invalid')
    await form.locator('.pm-kind .v-btn').first().click()
    check(await form.locator('input[type=number]').inputValue()==='444','Drafts crossed input types')
    check(writes.length===0,'Unexpected write')
    return {probed,writes,peak:97}
  }finally{
    release()
    await page.unroute(route,stub)
    await page.goto(start.href)
  }
}
