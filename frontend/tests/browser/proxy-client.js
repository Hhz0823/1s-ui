// An authenticated Chinese client panel is required. Never switch a real device.
async page => {
  const start = new URL(page.url())
  if (!['localhost','[::1]','127.0.0.1'].includes(start.hostname) || !start.pathname.endsWith('/proxy-client')) throw Error('Local proxy page only')
  const devices = /\/api\/proxy-client\/devices$/
  const state = /\/api\/proxy-client(\?|$)/
  const client = (name, size) => ({
    settings:{enabled:false,mode:'rule',mixed:true,mixed_listen:'local',mixed_port:10808,dns_port:5335,auto_tolerance:50,test_url:'',node_id:1},
    platform:{os:'linux'}, subscriptions:[], rule_sets:[],
    nodes:Array.from({length:size},(_,i)=>({id:i+1,name:name+(i+1),protocol:i===42?'xray-vless':'http',host:'test.invalid',port:8000,subscription_id:0,
      tested_at:i<43?123:0,delay_ms:i===41?1:i===40||i===42?0:45,test_error:i===40||i===42?'timeout':''})),
  })
  let pending, writes=0, switched=false, tested
  const choices = r => r.fulfill({json:{success:true,obj:[{id:7,name:'Fixture 7',online:true,supported:true}]}})
  const intercept = async r => {
    if (r.request().method()!=='GET') {
      const body=r.request().postDataJSON()
      if(body.action==='test'){
        tested=body.data.ids
        return r.fulfill({json:{success:true,obj:{...client('Local ',1000),testing:true}}})
      }
      writes++
      return r.abort()
    }
    if(new URL(r.request().url()).searchParams.get('server')==='7'){
      switched=true
      return r.fulfill({json:{success:true,obj:client('Remote ',1)}})
    }
    if (!pending) {pending=r;return}
    await r.fulfill({json:{success:true,obj:client('Local ',1000)}})
  }
  await page.route(devices,choices)
  await page.route(state,intercept)
  try {
    await page.reload()
    await page.locator('.pc-device .v-field').click()
    await page.getByRole('option',{name:'Fixture 7'}).click()
    await page.getByText('Remote 1',{exact:true}).waitFor()
    await pending.fulfill({json:{success:true,obj:client('Delayed ',1)}}).catch(()=>{})
    await page.waitForTimeout(300)
    if (!switched || !(await page.getByText('Remote 1',{exact:true}).count())) throw Error('Stale response replaced the current device')
    await page.locator('.pc-device .v-field').click()
    await page.getByRole('option').first().click()
    await page.getByText('Local 1',{exact:true}).waitFor()
    if (await page.locator('.pc-node').count()!==40) throw Error('Large subscription mounted all rows')
    await page.locator('.pc-search input').fill('Local 999')
    await page.getByText('Local 999',{exact:true}).waitFor()
    if (writes!==0 || await page.locator('.pc-node').count()!==1) throw Error('Filtering did not cover the full inventory')
    await page.locator('.pc-search input').fill('test.invalid:8000')
    await page.locator('.pc-order .v-field').click()
    await page.getByRole('option',{name:'低延迟优先'}).click()
    const names=page.locator('.pc-node__name')
    if(await names.first().innerText()!=='Local 42')throw Error('Missing measurements sorted ahead of tested nodes')
    await page.locator('.pc-results [data-state="failed"]').click()
    if(await names.count()!==2)throw Error('Wrong failed subset')
    await page.locator('.pc-test').click()
    await page.locator('.pc-test:not(:disabled)').waitFor()
    if(tested?.join(',')!=='41')throw Error('Unselected native nodes must not be probed')
    await page.locator('.pc-search input').fill('xray')
    if(await page.locator('.pc-test').isEnabled())throw Error('Empty test selection would test all nodes')
    await page.locator('.pc-locate').click()
    await page.locator('.pc-node--active:focus').waitFor()
    await page.locator('.proxy-client .v-tabs .v-tab').last().click()
    const settings=page.locator('.pc-settings')
    const advanced=settings.locator('.advanced-toggle')
    const port=settings.getByRole('spinbutton',{name:'本地 DNS 端口'})
    const save=settings.locator('.pc-save button').last()
    await advanced.waitFor()
    if(await port.isVisible()||await advanced.getAttribute('aria-expanded')!=='false')throw Error('DNS tuning opened by default')
    await advanced.click()
    await port.fill('10808')
    await advanced.click()
    if(await save.isEnabled() || !await advanced.locator('[role=status]').isVisible())throw Error('Hidden port conflict')
    await advanced.click()
    if(await port.inputValue()!=='10808')throw Error('Lost DNS port')
    await port.fill('5335')
    if(await save.isDisabled() || writes)throw Error('Invalid proxy draft state')
    return {switched,inventory:1000,mounted:40,writes,tested}
  } finally {
    await page.unroute(devices,choices)
    await page.unroute(state,intercept)
    await page.goto(start.href)
  }
}
