// Run with playwright-cli on a loopback server hosting the desktop Vite build.
// Provide only test bindings in a new page, never attach to a native session.
async page => {
  const url = new URL(page.url())
  if (url.hostname !== '127.0.0.1' || url.protocol !== 'http:') throw Error('Expected a local desktop test build')
  const tab = await page.context().browser().newPage()
  const check = (ok, message) => { if (!ok) throw Error(message) }
  try {
    const errors=[]
    tab.on('pageerror',e=>errors.push(e.message))
    tab.setDefaultTimeout(4500)
    await tab.setViewportSize({ width: 900, height: 588 })
    await tab.route('**/*', r => new URL(r.request().url()).origin === url.origin ? r.continue() : r.abort())
    await tab.addInitScript(() => {
      const system = {active:false, pending:false, warning:''}
      const panels = []
      const fingerprint='SHA256:'+'A'.repeat(43)
      let linked=false
      window.runtime = {EventsOn:() => () => {}}
      window.go = {main:{Desk:{
        Info:async () => ({os:'darwin', paired_installers:true, version:'1.9.1', arch:'arm64', system}),
        Panels:async () => panels.slice(),
        LocalServers:async () => [
          {id:1,provider:'Test',service_id:'QA-1',name:'One',region:'US',ip:'192.0.2.8',extra_ips:['2001:db8::a'],group:'Lab',traffic_limit:1000,plan:'A',price:10,currency:'USD',cycle:30,expires:'2027-04-06',website:''},
          {id:2,provider:'Test',service_id:'QA-2',name:'Two',region:'KR',ip:'192.0.2.9',plan:'B',price:35,currency:'CNY',cycle:365,expires:'2027-01-03',website:''},
          {id:3,provider:'Test',service_id:'QA-3',name:'Three',region:'DE',ip:'192.0.2.10',plan:'C',price:8,currency:'USD',cycle:30,expires:'2027-04-07',website:''},
        ],
        ChangeLocalServer:async (action,old,value)=>{
          if(action!=='edit'||old.id!==1||value.ip!==old.ip||value.extra_ips[0]!=='2001:db8::a')throw Error('lost billing association')
          window.edited=value
          return (await window.go.main.Desk.LocalServers()).map(n=>n.id===1?value:n)
        },
        FleetMetrics:async (id,seconds)=>{
          const at=Math.floor(Date.now()/60000)*60
          const points=Array.from({length:15},(_,i)=>({
            id:1,time:at-(15-i)*60,cpu:i+4,mem:i+13,disk:42,swap:3,load:.22,processes:64,tcp:42,udp:8,
            down:1024,up:1024*i,recv:555,sent:342,ping:90+i,loss:i===3?50:0,
          }))
          if(id)window.range=seconds
          return {points:window.noProbe?[]:points,traffic:{1:{sent:300,recv:660,period_start:at-86400,next_reset:at+86400}}}
        },
        SaveMonitorCSV:async csv=>{window.exported=csv},
        SSHFingerprint:async (ip,port) => {
          if(ip!=='192.0.2.8'||port!==2222)throw Error('Incorrect SSH endpoint')
          return fingerprint
        },
        ConnectSSH:async req=>{
          if(req.id!==1||!req.install||req.remember||req.fingerprint!==fingerprint||req.password!=='test-only'||req.user!=='reader')throw Error('Incorrect SSH settings')
          if(req.tune!=='off'||!req.public_sub)throw Error('Initial deployment options lost')
          window.lastInstall={tune:req.tune,public_sub:req.public_sub}
          linked=true
          return 1
        },
        Confirm:async message=>{window.installMessage=message;return !!window.allowRetry},
        DeploySSHPanel:async (id,opts)=>{
          if(id!==1||opts.tune!=='off'||opts.public_sub)throw Error('Retry options did not match confirmation')
          window.retried=true
        },
        Fleet:async () => {
          const at=Math.floor(Date.now()/1000)
          const reading={cpu_percent:17,cpu_cores:2,memory:{used:1,total:4},disk:{used:2,total:8},net_rate:{recv:2048,sent:3700}}
          if(window.noProbe)reading.net_rate={recv:0,sent:0}
          return {enabled:!window.noProbe,device:window.noProbe?'':'en0',updated:at,targets:window.noProbe?{}:{1:'192.0.2.8',2:'192.0.2.9',3:'192.0.2.10'},
            rows:[{id:1,ip:'192.0.2.8',samples:[{at,status:'reply',ms:140}]},{id:2,ip:'192.0.2.9',samples:[{at,status:'timeout',ms:0}]},
              {id:3,ip:'192.0.2.10',samples:[{at,status:'reply',ms:71}]}],
            ssh:{1:{port:2222,user:'reader',fingerprint:linked?fingerprint:'',last_install:window.lastInstall,panel:linked?{phase:window.retried?'ready':'error',busy:false}:undefined,sample:{seen:at,reading}},
              3:{port:2022,user:'viewer',fingerprint:'',sample:{seen:0}}},
            receiver:{active:true,agents:{1:{seen:at,reading,ips:['192.0.2.8','2001:db8::a','2001:db8::b'],system:{os:'linux',arch:'x86_64',cores:{xray_running:true},tcp_conns:18,process_count:77}},2:{seen:at-60,reading,ips:['2001:db8::c']}}}}
        },
        Overview:async panel => ({
          servers:panel?[{id:7,name:'Panel guest',online:true,region:'GB',last_seen:Date.now()/1000,report:{cpu_percent:43,memory:{total:4,used:2},ipv4:['192.0.2.44'],ipv6:['2001:db8::44']}}]:[],
          server_time:Date.now()/1000,features:{nodes:true,metric_history:!window.oldPanel},
        }),
        PanelServer:async (id,node)=>{
          if(id!=='test'||node!==7)throw Error('Wrong server')
          return {history:[{time:Math.floor(Date.now()/1000),cpu_percent:43,mem_percent:50}]}
        },
        PanelPorts:async (id,node)=>{
          if(id!=='test'||node!==7)throw Error('Wrong port source')
          return {sampled_at:Date.now()/1000,items:[{tag:'QA HTTPS',id:5,type:'http',port:1234,online:true,supported:true,traffic_used:400,core_type:'sing-box',upload_bytes:50,download_bytes:90,upload_bps:0,download_bps:10}]}
        },
        PanelMetrics:async (id,node,seconds)=>{
          if(window.oldPanel||id!=='test'||node!==7||seconds!==21600)throw Error('Wrong panel history')
          window.panelRange=seconds
          return [{time:Math.floor(Date.now()/1000)-60,cpu:53,mem:68,disk:12,net_sent:1,net_recv:2}]
        },
        Client:async () => ({enabled:false, port:10808}),
        SystemProxy:async action => { if (action !== 'status') throw Error('Unexpected system proxy change'); return system },
        Connect:async (name, url, key, remember) => {
          if (url !== 'https://example.org/prefix/' || key !== 'desktop-test-only' || remember) throw Error('Unexpected binding')
          const panel = {id:'test', name, url, remember}
          panels.push(panel)
          return panel
        },
      }}}
    })
    await tab.goto(url.href)
    const visible = selector => tab.locator(selector).first().waitFor({timeout:4000})
    const view = id => visible('.shell[data-workspace="'+id+'"] .topline')
    const press = key => tab.keyboard.press('Meta+' + key)
    await visible('.local-fleet .host .resources')
    const hosts=tab.locator('.local-fleet .host')
    check(await hosts.count()===3 && (await hosts.first().innerText()).includes('140 ms'),'Missing Mac fleet data')
    check(await hosts.nth(1).locator('.resources').count()===0 && (await hosts.nth(1).innerText()).includes('心跳超时'),'Stale resources shown')
    check(!(await tab.locator('.local-fleet').innerText()).includes('192.0.2.'),'IP exposed in monitoring view')
    const total=()=>tab.locator('.agent-entry strong').innerText().then(s=>s.replace(/\s/g,''))
    check(await total()==='1/2','Unconfigured SSH hints counted as resources')
    const close=async selector=>{
      await tab.keyboard.press('Escape')
      await tab.locator('.v-overlay--active '+selector).waitFor({state:'hidden',timeout:3500})
    }
    const click=name=>tab.getByRole('button',{name,exact:true}).last().click()
    const ui=selector=>tab.locator(selector)
    check((await ui('.local-fleet .topline').innerText()).includes('5 个 IP'),'Address deduplication or stale data')
    check((await hosts.first().innerText()).includes('Xray')&&!(await hosts.first().innerText()).includes('2001:db8::a'),'Extended report or masked addresses')
    await ui('.local-fleet .search input').fill('2001:db8::b')
    check(await hosts.count()===1,'Additional IP search')
    await click('告警中心')
    check(await ui('.local-fleet h1').innerText()==='告警中心' && await ui('.local-fleet .search input').inputValue()==='', 'Alerts must show all hosts across filters')
    check(await ui('.sidebar .alert-count').innerText()===String(await hosts.count()),'Alert badge must count affected hosts')
    await tab.getByLabel('告警类型').selectOption('quota')
    check(await hosts.count()===1&&(await hosts.first().innerText()).includes('One'),'Wrong quota filter')
    await press('1')
    check(await hosts.count()===3 && await ui('.local-fleet h1').innerText()==='服务器监控','Master shortcut must clear alert filters')
    await click('精简列表')
    check(await ui('.server-table tbody tr').count()===3,'List view')
    await click('卡片视图')
    await click('监控设置')
    await visible('.fleet-prefs .flags')
    await close('.fleet-prefs')
    await click('值守大屏')
    await visible('.watch-room .tiles article')
    check(await ui('.watch-room .tiles article').count()>0,'Wall empty')
    await close('.watch-room')
    await ui('.fleet-summary .inspect').click()
    await visible('.replay .metric-list')
    check(await ui('.replay .metric-list button').count()===6,'Replay signals')
    await ui('.replay header button').first().click()
    check(await tab.evaluate(()=>window.exported.startsWith('server,time_utc')&&!/One|192\.0\.2\.|2001:db8/.test(window.exported)),'Export privacy')
    await close('.replay')
    await hosts.first().locator('.inspect-host').click()
    await visible('.probe-settings .server-ips')
    check(await ui('.probe-settings .server-ips button').count()===3,'Missing additional addresses')
    await click('显示完整 IP')
    check((await ui('.probe-settings .server-ips').innerText()).includes('2001:db8::b'),'Masked IP cannot be revealed')
    await click('监控历史')
    await visible('.history .chart-grid')
    await ui('.history .range-bar .v-btn-toggle button').last().click()
    await tab.waitForFunction(()=>window.range===2592000)
    await visible('.history .chart-panel:nth-child(7)')
    await ui('.history .range-bar > button').click()
    check(await tab.evaluate(()=>window.exported.startsWith('time_utc,cpu_pct')&&window.exported.includes('342,555')),'Missing historical traffic')
    await ui('.history .v-tab').last().click()
    await visible('.history .ping-stats')
    check((await ui('.history .ping-stats').innerText()).includes('104 ms'),'P95')
    await close('.history')
    await visible('.probe-settings .server-ips')
    check(!(await ui('.probe-settings .server-ips').innerText()).includes('2001:db8::b'),'Reopened detail should mask IPs')
    await click('续费设置')
    await ui('.billing-form .prices input[type=number]').fill('12.34')
    await ui('.billing-form .v-card-actions button').last().click()
    await tab.waitForFunction(()=>window.edited?.price===12.34)
    await ui('.billing-form').waitFor({state:'hidden'})
    await click('关闭')
    await ui('.v-overlay--active .probe-settings').waitFor({state:'hidden'})
    await tab.getByRole('button',{name:'收起侧边栏'}).click()
    await tab.waitForFunction(()=>document.querySelector('.sidebar')?.offsetWidth===64)
    check(await tab.getByRole('button',{name:'Mac 主控'}).isVisible(),'Collapsed navigation lost its name')
    await tab.reload()
    await visible('.local-fleet .host .resources')
    check(await tab.getByRole('button',{name:'展开侧边栏'}).isVisible(),'Collapsed preference lost')
    await press('b')
    await visible('.brand .panel-logo')
    await tab.getByRole('button',{name:/^仅网络/}).click()
    check(await hosts.count()===1 && (await hosts.first().innerText()).includes('仅网络监控'),'Missing network-only host')
    await tab.getByLabel('地区',{exact:true}).selectOption('DE')
    check(await total()==='未配置' && !await hosts.locator('.resources').count(),'Network replies became live resource samples')
    await tab.locator('.agent-entry button').click()
    await tab.getByRole('button',{name:'通过 SSH 接入',exact:true}).click()
    await tab.waitForFunction(()=>document.querySelector('.ssh-connect input[type=number]')?.value==='2022')
    await press('b')
    check(!await tab.locator('.shell.collapsed').count(),'Modal did not block sidebar shortcut')
    await tab.keyboard.press('Escape')
    await tab.getByLabel('地区',{exact:true}).selectOption('')
    await tab.getByRole('button',{name:/^全部 \d/}).click()
    await hosts.first().locator('.inspect-host').click()
    await tab.getByRole('button',{name:'通过 SSH 接入',exact:true}).click({timeout:3000})
    await tab.waitForFunction(()=>document.querySelector('.ssh-connect input[type=number]')?.value==='2222',undefined,{timeout:3000})
    await tab.getByRole('button',{name:'读取主机指纹'}).click()
    const connect=tab.getByRole('button',{name:'连接并安装'})
    await visible('.ssh-fingerprint')
    check(await connect.isDisabled(),'SSH host key confirmation skipped')
    const auto=tab.locator('.install-choice input')
    check(await auto.isChecked(),'SSH add should offer automatic installation by default')
    await auto.uncheck()
    check(await tab.getByRole('button',{name:'连接并监控'}).isVisible(),'Missing read-only option')
    await auto.check()
    await tab.getByLabel('网络加速调优',{exact:true}).selectOption('off')
    await tab.locator('.deploy-opts input[type=checkbox]').check()
    await tab.locator('.ssh-fingerprint input').check()
    check(await connect.isDisabled(),'SSH submission enabled without credentials')
    await tab.locator('.ssh-connect input[type=password]').fill('test-only')
    await connect.click()
    const retry=tab.getByRole('button',{name:'重新检查并部署'})
    await retry.waitFor()
    const publicSub=tab.locator('.deploy-inline input[type=checkbox]')
    check(await tab.getByLabel('一键部署网络调优').inputValue()==='off'&&await publicSub.isChecked(),'Retry reset the original options')
    await retry.click()
    check(await tab.evaluate(()=>!window.retried&&window.installMessage.includes('暂不调整网络')&&window.installMessage.includes('开放 2096')),'Cancelled retry or options mismatch')
    await publicSub.uncheck()
    await tab.evaluate(()=>{window.allowRetry=true})
    await retry.click()
    check(await tab.evaluate(()=>window.retried&&window.installMessage.includes('仅本机可用')),'Private subscription setting ignored')
    await tab.locator('.ssh-panel').getByText(/^1S-UI [\d.]+(?:-preview\.\d+)? 安装成功$/).waitFor({timeout:4000})
    check(await tab.locator('.ssh-panel').getByText('打开面板').isVisible(),'Missing SSH panel access')
    await tab.keyboard.press('Escape')
    await tab.locator('.v-overlay--active .ssh-panel').waitFor({state:'hidden',timeout:3000})
    await hosts.first().getByText('SSH 在线').waitFor({timeout:3000})
    check(await hosts.count()===3&&await total()==='1/2','Duplicate resource count')
    check(!await tab.evaluate(()=>JSON.stringify(localStorage).includes('test-only')),'SSH credential persisted in browser')
    await visible('[data-metric="network"][data-state="active"]')
    await tab.evaluate(()=>{window.noProbe=true})
    await click('立即检测')
    await hosts.first().locator('.health').getByText('SSH 在线').waitFor()
    check((await hosts.first().innerText()).includes('探测未开启'),'Probe permission confused with SSH status')
    await visible('[data-metric="bandwidth"][data-state="active"]')
    await ui('[data-metric="load"]').click()
    await tab.evaluate(()=>{window.noProbe=false})
    await click('立即检测')
    await hosts.first().locator('.health').getByText('已应答').waitFor()
    await visible('[data-metric="load"][data-state="active"]')
    await tab.locator('.local-fleet .topline').getByText('管理服务器').click()
    await view('servers')
    const rows = tab.locator('.inventory tbody tr')
    check(await rows.count() === 3 && (await rows.first().innerText()).includes('Two'), 'Inventory missing or sort order incorrect')
    check(!(await tab.locator('.inventory').innerText()).includes('192.0.2.'), 'Inventory exposed addresses by default')
    await tab.locator('.inventory .search input').fill('2001:db8::a')
    check(await rows.count()===1,'Supplemental IP absent in inventory')
    await click('编辑 One')
    await ui('.server-form details summary').click()
    check(await ui('.server-form details input').first().inputValue()==='Lab','Group lost')
    await ui('.server-form textarea').fill('2001:db8::a, 192.0.2.77')
    await ui('.server-form button[type=submit]').click()
    await tab.waitForFunction(()=>window.edited?.extra_ips?.length===2)
    await tab.locator('.inventory .search input').fill('192.0.2.8')
    check(await rows.count() === 1 && (await rows.first().innerText()).includes('One'), 'IP search did not find the masked entry')
    await tab.locator('.panel-list button').filter({hasText:'本机'}).click()
    await view('monitor')
    await press('2')
    await view('tuning')
    await click('主控大屏')
    await visible('.watch-room .tiles article')
    await close('.watch-room')
    await visible('.local-fleet .host')
    await press(',')
    await view('settings')
    check((await ui('.desk-settings').innerText()).includes('ARM64 配套包'),'Paired installers not indicated')
    await tab.locator('.topline button').click()
    const key = tab.locator('.bind-panel input[type=password]')
    const addr = tab.locator('.bind-panel input[inputmode=url]')
    const submit = tab.locator('.bind-panel button[type=submit]')
    await tab.waitForFunction(() => document.activeElement?.type === 'password', undefined, {timeout:3000})
    await press('1')
    check(await tab.locator('.desk-settings').isVisible(), 'Modal did not block navigation')
    const httpCode = await tab.evaluate(() => '1sui-monitor:' + btoa(JSON.stringify({
      v:1, url:'http://192.0.2.10:2095/app/', key:'desktop-http-test-only',
    })).replaceAll('+','-').replaceAll('/','_').replace(/=+$/, ''))
    await key.fill(httpCode)
    check(await addr.inputValue() === 'http://192.0.2.10:2095/', 'HTTP bind code did not autofill')
    check(await submit.isDisabled(), 'HTTP key submission allowed without consent')
    await tab.locator('.bind-panel .v-alert input[type=checkbox]').check()
    check(await submit.isEnabled(), 'Explicit HTTP consent ignored')
    await addr.fill('http://192.0.2.11:2095/')
    check(!await tab.locator('.bind-panel .v-alert input[type=checkbox]').isChecked(), 'Consent carried to another host')
    const code = await tab.evaluate(() => '1sui-monitor:' + btoa(JSON.stringify({
      v:1, url:'https://example.org/prefix/app/', key:'desktop-test-only',
    })).replaceAll('+','-').replaceAll('/','_').replace(/=+$/, ''))
    await key.fill(code)
    check(await addr.inputValue() === 'https://example.org/prefix/', 'Address did not autofill')
    await addr.fill('https://another.example.org/')
    check(await key.inputValue() === '' && await submit.isDisabled(), 'Key carried to a different host')
    await key.fill('1sui-monitor:invalid')
    check(await submit.isDisabled(), 'Invalid code accepted')
    await key.fill(code)
    await tab.locator('.bind-panel input[maxlength="64"]').fill('Desktop QA')
    await submit.click()
    await view('monitor')
    await visible('.selection input')
    const search = tab.locator('.selection input')
    await search.fill('test')
    await press('b')
    check(!await tab.locator('.shell.collapsed').count(),'Sidebar shortcut interfered with input')
    await press('2')
    check(await search.isVisible(), 'Navigation stole focus from search')
    await search.press('Escape')
    check(await search.inputValue() === '', 'Escape did not reset search')
    check(await tab.locator('.work-area').evaluate(el => el.scrollWidth <= el.clientWidth), 'Window overflows')
    check(!await tab.evaluate(() => JSON.stringify(localStorage).includes('desktop-test-only')), 'Secret was persisted')
    const panelHistory=async()=>{
      await ui('.machine .jump').first().click()
      check(await ui('.machine-dialog .server-ips button').count()===2,'missing VPS secondary IP')
      await click('监控历史与端口流量')
      await visible('.history .chart-grid')
    }
    await panelHistory()
    await ui('.history .v-btn-toggle button').nth(2).click()
    await tab.waitForFunction(()=>window.panelRange===21600)
    await ui('.history .v-tab').last().click()
    await ui('.history .port-traffic').getByText('QA HTTPS',{exact:true}).first().waitFor()
    check(await ui('.history .port-traffic a, .history .port-traffic button[aria-label*="重置"]').count()===0,'Remote port traffic must be read-only')
    await close('.history')
    await ui('.machine-dialog').getByText('关闭',{exact:true}).click()
    await tab.evaluate(()=>window.oldPanel=true)
    await click('刷新')
    await panelHistory()
    check(await ui('.history .v-btn-toggle button').count()===1,'Unavailable history was offered')
    await close('.history')
    await ui('.machine-dialog').getByText('关闭',{exact:true}).click()
    await press('1')
    await visible('.local-fleet .host')
    await tab.addInitScript(()=>{window.noProbe=true})
    await tab.reload()
    await visible('[data-metric="bandwidth"][data-state="active"]')
    const ticks=await ui('.fleet-summary .graph svg > g > g text').allTextContents()
    check(ticks.length>=2&&new Set(ticks).size===ticks.length,'Duplicate labels on a zero-traffic chart')
    check(!errors.length,errors.join(' / '))
    return 'Desktop charts, IPs, renewal, replay, sidebar, monitoring sources, SSH, binding, secret clearing and search passed'
  } finally {
    await tab.close()
  }
}
