// Run on a signed-in, disposable Chinese panel. No save request may leave the browser.
async page => {
  const base=new URL(page.url())
  const viewport=page.viewportSize()
  if(!['localhost','127.0.0.1','[::1]'].includes(base.hostname))throw Error('Local panel only')
  const check=(ok,reason)=>{if(!ok)throw Error(reason)}
  const visit=async target=>{
    await page.goto(new URL(target,base).href)
    await page.waitForSelector('.app-page')
  }
  const dialog=page.locator('.v-dialog:visible').last()
  const toggle=dialog.locator('.advanced-toggle')
  const choose=async (select,name)=>{
    await select.locator('.v-field').click()
    await page.locator('.v-overlay--active.v-menu').getByRole('option',{name,exact:true}).click()
  }
  let writes=0
  const endpoint=/\/api\/(save|inbounds\/quick-add)(\?|$)/
  const block=route=>{writes++;return route.abort()}
  await page.route(endpoint,block)
  try{
    await visit('inbounds?create=manual&protocol=shadowtls&engine=sing-box')
    const users=dialog.locator('.user-picker .v-select').first()
    await users.waitFor()
    check(await dialog.locator('.required-fields .v-select').filter({hasText:'转发到入站'}).isVisible(),'ShadowTLS detour is hidden')
    check((await users.innerText()).includes('新建独立用户'),'Missing default dedicated account')
    const save=dialog.locator('.inbound-actions button').last()
    await dialog.getByRole('textbox',{name:'握手服务器',exact:true}).fill('example.org')
    check(await save.isEnabled(),'Complete ShadowTLS draft was blocked')
    await choose(users,'无')
    check(await save.isDisabled(),'ShadowTLS v3 needs a user')
    await choose(users,'新建独立用户')
    check(await save.isEnabled(),'Could not restore the automatic assignment')

    await visit('services')
    await page.locator('.list-toolbar__actions button').first().click()
    await toggle.waitFor()
    const service=dialog.locator('.service-editor')
    const timeout=service.locator('[data-option="udp_timeout"] input').first()
    check(!await timeout.isVisible(),'Transport controls outside advanced settings')
    await toggle.click()
    await timeout.fill('42s')
    await toggle.click()
    const type=service.locator('.v-select').first()
    await choose(type,'Resolved')
    await choose(type,'DERP')
    await toggle.click()
    check(await timeout.inputValue()==='42s','Changing service lost the UDP timeout')
    await timeout.fill('invalid')
    await toggle.click()
    check(await service.locator(':scope > .v-card-actions button').last().isDisabled(),'Hidden invalid timeout')
    await visit('tls')
    await page.locator('.list-toolbar__actions button').first().click()
    const profile=dialog.locator('.tls-editor')
    const cert=profile.getByRole('textbox',{name:'证书文件路径',exact:true})
    const picker=profile.locator('.cert-picker button')
    await cert.fill('/test/cert.pem')
    await picker.nth(1).click()
    await profile.getByRole('textbox',{name:'证书文件内容',exact:true}).fill('test draft')
    await picker.first().click()
    await profile.locator('.tls-basics button').last().click()
    await profile.locator('.tls-basics button').first().click()
    check(await cert.inputValue()==='/test/cert.pem','Lost certificate path after a mode switch')
    await picker.nth(1).click()
    check(await profile.getByRole('textbox',{name:'证书文件内容',exact:true}).inputValue()==='test draft','Lost inline draft')

    if(viewport)await page.setViewportSize({width:320,height:640})
    await visit('outbounds?create=proxy')
    const editor=dialog.locator('.outbound-editor')
    await toggle.waitFor()
    check(await toggle.getAttribute('aria-expanded')==='false','Advanced settings opened unexpectedly')
    const input=editor.locator('.server-basics input')
    await input.first().fill('127.0.0.1')
    await input.nth(1).fill('4080')
    await toggle.click()
    await editor.locator('.advanced-content').waitFor()
    if(viewport)check(await toggle.evaluate(button=>{
      const body=button.closest('.v-card-text').getBoundingClientRect()
      return body.bottom-button.getBoundingClientRect().bottom>body.height/3
    }),'New options stayed below the visible area')
    await editor.locator('.json-trigger').click()
    const json=page.locator('.advanced-json textarea').first()
    const original=JSON.parse(await json.inputValue())
    check(original.server_port===4080,'JSON does not reflect the form')
    await json.fill(JSON.stringify({...original,server_port:4081}))
    await dialog.locator('.v-card-actions button').last().click()
    await json.waitFor({state:'hidden'})
    await toggle.click()
    check(await input.nth(1).inputValue()==='4081','Structured form did not receive the JSON edit')
    check(!writes,'An intermediate edit reached the server')
    return {writes}
  }finally{
    await page.unroute(endpoint,block)
    if(viewport)await page.setViewportSize(viewport)
    await page.goto(base.href)
  }
}
