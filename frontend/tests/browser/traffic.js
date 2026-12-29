// Regression for overlapping time windows. Run on a loopback test panel.
async page=>{
  const start=new URL(page.url())
  if(!['localhost','127.0.0.1','[::1]'].includes(start.hostname)||!start.pathname.endsWith('/user-traffic'))throw Error('Local traffic page only')
  const route=/\/api\/(user-traffic|stats)(\?|$)/
  let release,tag='',calls=0
  const delayed=new Promise(resolve=>{release=resolve})
  const handler=async r=>{
    const url=new URL(r.request().url()),q=url.searchParams
    if(url.origin!==start.origin||r.request().method()!=='GET')return r.abort()
    const from=Number(q.get('start')),end=Number(q.get('end'))
    const answer=obj=>r.fulfill({json:{success:true,obj}}).catch(()=>{})
    if(url.pathname.endsWith('/stats')){
      tag=q.get('tag')
      return answer({startTime:from,bucketSpan:60,numBuckets:2,stats:{'0':[42,32]}})
    }
    calls++
    const hours=(end-from)/3600
    if(hours===1)await delayed
    const summary={upload_bytes:256,download_bytes:768,total_bytes:1024,average_upload_bytes_per_sec:64,average_download_bytes_per_sec:112,peak_upload_bytes_per_sec:300,peak_download_bytes_per_sec:500,active_users:2}
    return answer({start:from,end,enabled:true,bucket_seconds:60,retention_days:30,summary,items:[
      {...summary,name:'Alice '+hours,exists:true,enabled:true,online:true},
      {...summary,name:'Bob '+hours,exists:true,enabled:false,online:false},
    ]})
  }
  await page.route(route,handler)
  try{
    await page.reload()
    await page.getByText('Alice 24',{exact:true}).waitFor()
    const ranges=page.locator('.range-toolbar .v-btn')
    const pending=page.waitForRequest(r=>{
      const u=new URL(r.url()),q=u.searchParams
      return u.pathname.endsWith('/user-traffic')&&Number(q.get('end'))-Number(q.get('start'))===3600
    })
    await ranges.nth(0).click()
    await pending
    await ranges.nth(1).click()
    await page.getByText('Alice 6',{exact:true}).waitFor()
    release()
    await page.waitForTimeout(130)
    if(!await page.getByText('Alice 6',{exact:true}).count())throw Error('Old window replaced new ranking')
    if(await page.locator('.summary-grid strong').nth(2).innerText()!=='500 B/s')throw Error('Unrelated peaks were added')
    await page.locator('.ranking-results [data-state=disabled]').click()
    const trend=page.locator('.rank-trend')
    if(await trend.count()!==1 || !(await trend.innerText()).includes('Bob 6'))throw Error('Status filter failed')
    await trend.click()
    await page.locator('.trend-chart svg[tabindex]').waitFor()
    if(tag!=='Bob 6')throw Error('Chart user and data differ')
    return {calls,tag}
  }finally{
    release()
    await page.unroute(route,handler)
    await page.goto(start.href)
  }
}
