<template>
  <v-app class="app-root desktop">
    <div class="shell" :class="{collapsed}" :data-workspace="page">
      <SciFiField />
      <aside id="desktop-sidebar" class="sidebar" aria-label="侧边栏">
        <div class="brand">
          <template v-if="!collapsed">
            <PanelBrand/><span>1S-UI<small v-if="info?.version">v{{info.version.replace('-preview.',' P')}}</small></span>
          </template>
          <Button variant="ghost" size="icon-sm" :aria-label="sidebarAction" :title="sidebarAction+' ('+modKey+'B)'"
            :aria-keyshortcuts="shortcutKey+'B'" :aria-expanded="!collapsed" aria-controls="desktop-sidebar" @click="collapsed=!collapsed">
            <PanelLeftOpen v-if="collapsed"/><PanelLeftClose v-else/>
          </Button>
        </div>
        <nav aria-label="监控工作区">
          <Button variant="ghost" aria-label="服务器监控" :title="collapsed?('服务器监控 ('+modKey+'1)'):undefined"
            :aria-current="page==='monitor'&&!alerts?'page':undefined" :aria-keyshortcuts="shortcutKey+'1'" @click="openMonitor">
            <Icons.Activity/><span>服务器监控</span><Kbd aria-hidden="true">{{modKey}}1</Kbd>
          </Button>
          <Button v-if="servers.length||source.id" variant="ghost" aria-label="告警中心" :title="alertTitle" :aria-description="alertTitle"
            :aria-current="alerts?'page':undefined" @click="openAlerts">
            <Icons.TriangleAlert/><span>告警中心</span>
            <Badge v-if="activeAlerts" class="alert-count cn:ms-auto" variant="secondary">{{activeAlerts}}</Badge>
          </Button>
          <Button v-if="servers.length||source.id" variant="ghost" aria-label="主控大屏" :title="collapsed?'主控大屏':undefined" @click="openWall">
            <Icons.LayoutDashboard/><span>主控大屏</span>
          </Button>
          <Button variant="ghost" :aria-current="page==='servers'?'page':undefined" @click="show('servers')"
            :aria-label="'本地服务器 '+servers.length" :title="collapsed?'本地服务器 · '+servers.length:undefined">
            <Icons.Server/><span>本地服务器</span><Badge variant="secondary" class="cn:ms-auto">{{servers.length}}</Badge>
          </Button>
        </nav>
        <div class="panel-list">
          <div class="group-title">
            <span>监控来源 · {{sources.length+(hasFleet?1:0)}}</span>
            <Button variant="ghost" size="icon-sm" aria-label="连接主控" title="连接主控" @click="edit()"><Icons.Plus/></Button>
          </div>
          <Button v-if="hasFleet" variant="ghost" :aria-pressed="page==='monitor'&&fleet" @click="use('controller')"
            :aria-label="controllerName" :title="collapsed?controllerName:undefined">
            <Icons.Network/><span>{{controllerName}}</span><Badge v-if="!collapsed" variant="secondary" aria-hidden="true">{{servers.length}}</Badge><Icons.Check v-if="page==='monitor'&&fleet"/>
          </Button>
          <Button v-for="node in sources" :key="node.id" :title="node.name" :aria-label="node.name" variant="ghost"
            :aria-pressed="page!=='servers' && selected===node.id" @click="use(node.id)">
            <Icons.Server v-if="node.id"/><Icons.Monitor v-else/>
            <span>{{node.name}}</span><Icons.Check v-if="page!=='servers' && selected===node.id"/>
          </Button>
        </div>
        <nav class="utilities" aria-label="工具与设置">
          <Button v-for="(entry,i) in tools" :key="entry.id" variant="ghost"
            :title="entry.id==='proxy'?engineTitle:collapsed?entry.title+' ('+modKey+(i+2)+')':undefined" :aria-label="entry.title"
            :aria-description="entry.id==='proxy'?engineTitle:undefined"
            :aria-current="page===entry.id?'page':undefined" :aria-keyshortcuts="shortcutKey+(i+2)" @click="show(entry.id)">
            <component :is="entry.icon"/><span>{{entry.title}}</span>
            <i v-if="(entry.id==='proxy'&&local.enabled)||(entry.id==='mcp'&&mcpRunning)" class="signal on" aria-hidden="true"/>
            <Kbd aria-hidden="true">{{modKey}}{{i+2}}</Kbd>
          </Button>
        </nav>
        <div class="dock">
          <Button variant="ghost" size="icon-sm" :aria-label="dark?'切换为浅色':'切换为深色'" :title="dark?'切换为浅色':'切换为深色'" @click="toggleTheme"><Sun v-if="dark"/><Moon v-else/></Button>
          <Button variant="ghost" size="icon-sm" :aria-label="mac?'隐藏到菜单栏':'最小化或隐藏到托盘'" :title="mac?'隐藏到菜单栏':'最小化或隐藏到托盘'" @click="desk().Hide()"><Minus/></Button>
          <Button variant="ghost" size="icon-sm" aria-label="退出应用" title="退出应用" @click="quit"><Power/></Button>
        </div>
      </aside>
      <main class="work-area">
        <v-alert v-if="warning" class="mb-3" type="warning" density="compact" variant="tonal" closable @click:close="warning=''">{{warning}}</v-alert>
        <v-alert v-if="system.pending" class="mb-3" type="warning" variant="tonal" density="compact">
          {{system.warning}}
          <v-btn variant="text" size="small" @click="setSystem('restore')">恢复原设置</v-btn>
          <v-btn variant="text" size="small" @click="setSystem('detach')">解除接管</v-btn>
        </v-alert>
        <LocalServers v-if="page==='servers'" v-model="servers" :controller="controllerName" @monitor="use('controller')" @ssh="openSSH"/>
        <MacFleet v-if="monitoring" ref="fleetView" v-model:filter="fleetFilter" v-model:wall="wall" @attention="alertCount=$event"
          v-model:focus="sshFocus" :mac="mac" v-model:servers="servers" @inventory="show('servers')" @ssh="openSSH" @bind="edit()"/>
        <DesktopMonitor v-if="info" ref="remoteView" :active="page==='monitor'&&!fleet" :fleet-count="hasFleet?servers.length:0" @fleet="use('controller')" @attention="remoteAlertCount=$event" :key="selected" :source="source" @bind="edit()" @adjust="edit(source)" @tuning="openTuning"/>
        <DesktopTuning v-if="page==='tuning'" :key="source.id" :source="source" :panels="panels" :initial-target="testTarget" @select="use($event)" @bind="edit()" @adjust="edit(source)"/>
        <DesktopMCP v-if="page==='mcp'" @status="mcpRunning=$event"/>
        <section v-if="page==='proxy'" class="proxy-page">
          <header class="topline">
            <div><h1>本机代理</h1><p>1S-Core · sing-box 与 Xray · 仅作用于本机</p></div>
            <Button variant="outline" @click="reloadClient"><Icons.RefreshCw/>刷新</Button>
          </header>
          <Card class="port-strip">
            <div><span>HTTP + SOCKS5</span>
              <button type="button" class="copy-port" @click="copyPort" title="复制端口地址">127.0.0.1:{{local.port}} <Copy :size="14"/></button>
            </div>
            <div><span>当前节点</span><strong :title="local.current">{{ local.current || '未选择' }}</strong></div>
            <div><span>系统代理</span><strong>{{system.active?'已接管':system.pending?'等待恢复':'保持原设置'}}</strong></div>
            <Button :aria-busy="switching" :disabled="switching||(!system.active&&!system.pending&&(!local.enabled||local.auth))"
              @click="setSystem(system.active||system.pending?'restore':'enable')">
              {{switching?'切换中…':system.active||system.pending?'恢复系统代理':'启用系统代理'}}
            </Button>
          </Card>
          <p v-if="!system.active&&(!local.enabled||local.auth)" class="proxy-help"><v-icon icon="mdi-information-outline" size="16"/> {{local.auth?'设置了端口认证，不能直接接管系统代理。':'导入并选择节点后开启本机代理，即可使用上方端口。'}}</p>
          <ProxyClient ref="proxy" :desktop="call" :ask="ask" @status="onStatus"/>
        </section>
        <section v-if="page==='settings'" class="desk-settings">
          <header class="topline">
            <div><h1>主控与设置</h1><p>管理监控来源、外观和桌面更新</p></div>
            <Button @click="edit()"><Icons.Plus/>连接主控</Button>
          </header>
          <Card as="article" class="source-settings">
            <h2><Icons.Network/>{{controllerName}} <Badge variant="secondary">默认主控</Badge></h2>
            <div class="bound">
              <div><b>本机管理 {{servers.length}} 台服务器</b><small>无需连接其他主控，资源采集按服务器授权。</small></div>
              <Button variant="outline" size="sm" @click="use('controller')">查看监控</Button>
            </div>
            <h2 class="mt-5"><Icons.Server/>其他主控 <Badge variant="secondary">{{panels.length}}</Badge></h2>
            <p v-if="!panels.length">可用监控密钥连接其他主控。</p>
            <div class="bound" v-for="item in panels" :key="item.id">
              <div><b>{{item.name}}</b><small>{{onlyHost(item.url)}} · {{item.remember?'已记住密钥':'仅本次连接'}}</small></div>
              <Button size="sm" variant="outline" @click="use(item.id)">查看</Button>
              <Button size="sm" variant="ghost" @click="edit(item)">更新密钥</Button>
              <Button size="sm" variant="ghost" class="cn:text-destructive" @click="forget(item)">移除</Button>
            </div>
          </Card>
          <Card as="article">
            <h2><Icons.Palette/>界面外观</h2>
            <ChoiceField :model-value="appearance.theme" label="主题"
              :options="[{value:'system',title:'跟随系统'},{value:'ops',title:'白色'},{value:'opsDark',title:'深色'}]"
              @update:model-value="setAppearance('theme',$event)"/>
            <ChoiceField :model-value="appearance.motion" :label="$t('fleet.motion.title')"
              :options="['auto','vivid','static'].map(value=>({value,title:$t('fleet.motion.'+value)}))"
              @update:model-value="setAppearance('motion',$event)"/>
          </Card>
          <Card as="article">
            <h2><Icons.Download/>版本与更新</h2>
            <p>1S-UI {{info?.version}}　·　1S-Core {{info?.core}}　·　Xray {{info?.xray}}　·　{{mac?'macOS':'Windows'}} / {{info?.arch==='amd64'?'x64':info?.arch}}</p>
            <p v-if="info?.paired_installers">SSH 新装优先使用应用内的 Linux x86_64、ARM64 配套包。其他架构使用经校验的官方发布包。</p>
            <ReleaseTrack ref="releaseTrack" v-model="track" :disabled="checking" :fetch-branches="loadBranches"/>
            <div class="updates">
              <Button variant="outline" :aria-busy="checking" :disabled="checking||releaseTrack?.valid===false" @click="checkUpdate">
                <Icons.RefreshCw/>{{checking?'检查中…':'保存渠道并检查'}}
              </Button>
              <span v-if="release?.latest">最新发布 {{release.latest}}{{release.prerelease?' · 预览':''}}</span>
              <span v-else-if="release">该渠道暂无可用发布</span>
              <a v-if="release?.release_url" :href="release.release_url" @click.prevent="desk().OpenWebsite(release.release_url)">查看发布包 ↗</a>
            </div>
            <p>桌面端只检查发布信息。请从发布页选择对应系统的桌面包，退出应用后替换。</p>
          </Card>
          <Card as="article" class="runtime-settings">
            <h2><Icons.Monitor/>本机运行</h2>
            <p>{{mac?'关闭窗口后，点击菜单栏的「1S」可重新打开。':'关闭窗口后应用会留在托盘，托盘不可用时会退出。'}}退出应用时会停止本机代理，并尝试恢复原系统代理。再次打开时只恢复上次启用的本机端口。</p>
            <p>使用已安装的 v2rayN 前，请停止本机代理并恢复系统代理。两款应用的配置彼此独立。</p>
            <Button variant="outline" :disabled="local.enabled||system.active||system.pending" @click="openV2rayN"><Icons.ArrowUpRight/>打开 v2rayN</Button>
          </Card>
        </section>
      </main>
    </div>
    <v-dialog v-model="binding" max-width="472" :persistent="saving" scrollable aria-labelledby="bind-title" @after-enter="keyField?.focus()">
      <v-card tag="form" class="bind-panel" @submit.prevent="connect">
        <v-card-title id="bind-title"><Icons.KeyRound :size="18"/> {{form.id?'更新监控密钥':'连接主控'}}</v-card-title>
        <v-card-text>
          <p>在主控「设置 → 监控与桌面」复制绑定码。粘贴后会自动填写地址，核对后再连接。</p>
          <label>监控密钥或绑定码
            <Input ref="keyField" :model-value="form.key" @update:model-value="changeKey" type="password" autocomplete="new-password"
              maxlength="4096" :disabled="saving" placeholder="粘贴绑定码或单独输入密钥" required/>
          </label>
          <label>主控地址
            <Input :model-value="form.url" @update:model-value="changeAddress" placeholder="https://panel.example.org/ 或 IP:端口"
              :readonly="!!form.id" :disabled="saving" inputmode="url" spellcheck="false" autocomplete="off" required/>
          </label>
          <v-alert v-if="insecure" type="warning" density="compact" variant="tonal">
            远程 HTTP 会明文发送监控密钥，无法使用调优授权码。建议使用 HTTPS 或本机 SSH 隧道。
            <label class="remember"><input v-model="confirmHTTP" type="checkbox" :disabled="saving"/>我确认向此地址明文发送监控密钥</label>
          </v-alert>
          <label>主控名称（选填）
            <Input v-model.trim="form.name" maxlength="64" :disabled="saving" placeholder="例如 东京集群" autocomplete="off"/>
          </label>
          <label class="remember">
            <input v-model="form.remember" type="checkbox" :disabled="saving"/>
            {{mac?'用 macOS 钥匙串记住密钥':'用 Windows 当前用户凭据保护密钥'}}
          </label>
          <v-alert v-if="bindError" type="error" density="compact" variant="tonal">{{bindError}}</v-alert>
        </v-card-text>
        <v-card-actions>
          <v-spacer/><Button variant="outline" @click="binding=false" :disabled="saving">取消</Button>
          <Button type="submit" :aria-busy="saving" :disabled="saving||!form.key||!form.url||(insecure&&!confirmHTTP)">{{saving?'验证中…':'验证并连接'}}</Button>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <SSHConnect v-if="adding" :mac="mac" :paired="info?.paired_installers" :servers="servers" :target="sshTarget" @close="adding=false" @connected="connectedSSH"/>
    <v-snackbar v-if="exportError" :model-value="true" :timeout="4800" @update:model-value="!$event&&(exportError='')">{{exportError}}</v-snackbar>
    <v-snackbar v-model="sshNotice" timeout="3000">SSH 已连接，正在采集资源</v-snackbar>
    <v-snackbar v-model="toast"  timeout="2200">端口地址已复制</v-snackbar>
  </v-app>
</template>
<script setup lang="ts">
import { Copy, Minus, Moon, PanelLeftClose, PanelLeftOpen, Power, Sun } from '@lucide/vue'
import { useLocalStorage } from '@vueuse/core'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Kbd } from '@/components/ui/kbd'
import { Input } from '@/components/ui/input'
import { Icons } from '@/components/ui/icons'
import { hasOpenOverlay } from '@/layouts/default/menu'
import {computed,defineAsyncComponent,useTemplateRef,onMounted,onBeforeUnmount,nextTick,reactive,ref,watch} from 'vue'
import {useTheme} from 'vuetify'
import ChoiceField from '@/components/ChoiceField.vue'
import SciFiField from '@/components/SciFiField.vue'
import {appearance,setAppearance,setupAppearance} from '@/plugins/themes'
import PanelBrand from '@/components/PanelBrand.vue'
import ReleaseTrack from '@/components/ReleaseTrack.vue'
import {decodeBindCode} from '@/utils/monitor'
import {remoteHTTP} from '@/utils/tuning'
import {copyText} from '@/utils/clipboard'
import DesktopMonitor from './DesktopMonitor.vue'
import {exportError,desk,message,sessionBills,type LocalServer,type Panel,type Info,type SystemState,type Version} from './native'

const ProxyClient = defineAsyncComponent(() => import('@/views/ProxyClient.vue'))
const SSHConnect = defineAsyncComponent(() => import('./SSHConnect.vue'))
const MacFleet = defineAsyncComponent(() => import('./MacFleet.vue'))
const LocalServers = defineAsyncComponent(() => import('./LocalServers.vue'))
const DesktopTuning = defineAsyncComponent(() => import('./DesktopTuning.vue'))
const DesktopMCP = defineAsyncComponent(() => import('./DesktopMCP.vue'))

const theme=useTheme()
setupAppearance(theme)
const dark=computed(()=>theme.global.current.value.dark)
const toggleTheme=()=>setAppearance('theme',dark.value?'ops':'opsDark')
const tools=[
  {id:'tuning',title:'线路与调优',icon:Icons.Gauge},
  {id:'proxy',title:'本机代理',icon:Icons.ArrowRightLeft},
  {id:'mcp',title:'AI MCP',icon:Icons.Cpu},
  {id:'settings',title:'主控与设置',icon:Icons.Settings2},
] as const
type Page=typeof tools[number]['id']|'monitor'|'servers'
const servers=ref<LocalServer[]>([])
const mcpRunning=ref(false)
const page=ref<Page>('monitor')
const info=ref<Info>(),warning=ref(''),panels=ref<Panel[]>([]),selected=ref('')
const mac=computed(()=>info.value?.os==='darwin')
const modKey=computed(()=>mac.value?'⌘':'^')
const shortcutKey=computed(()=>mac.value?'Meta+':'Control+')
const controllerName=computed(()=>mac.value?'Mac 主控':'本机主控')
const collapsed=useLocalStorage('desktop.sidebarCollapsed',false,{writeDefaults:false})
const sidebarAction=computed(()=>collapsed.value?'展开侧边栏':'收起侧边栏')
const hasFleet=computed(()=>!!info.value)
const adding=ref(false),sshTarget=ref<LocalServer>(),sshNotice=ref(false)
function openSSH(server?:LocalServer){
  sshTarget.value=server
  adding.value=true
}
const sshFocus=ref<number>()
async function connectedSSH(id:number,install:boolean){
  adding.value=false
  try{
    servers.value=await desk().LocalServers()
    sshFocus.value=install?id:undefined
    if(page.value!=='monitor'||!fleet.value)use('controller')
    sshNotice.value=!install
  }catch(e){warning.value=message(e)}
}
const fleet=computed(()=>hasFleet.value&&selected.value==='controller')
const fleetView=useTemplateRef('fleetView')
const remoteView=ref<InstanceType<typeof DesktopMonitor>>()
const monitoring=computed(()=>page.value==='monitor'&&fleet.value)
const fleetFilter=ref('all'),wall=ref(false),alertCount=ref(0),remoteAlertCount=ref(0)
const remoteActive=computed(()=>page.value==='monitor'&&!fleet.value&&!!source.value.id)
const activeAlerts=computed(()=>remoteActive.value?remoteAlertCount.value:alertCount.value)
const alerts=computed(()=>(monitoring.value&&fleetFilter.value==='attention')||(remoteActive.value&&remoteView.value?.inAlerts===true))
const alertTitle=computed(()=>`${remoteActive.value?source.value.name:controllerName.value} · 告警中心`+(activeAlerts.value?` · ${activeAlerts.value} 台需关注`:''))
const keyField=useTemplateRef('keyField')
const local=reactive({enabled:false,port:10808,auth:false,current:''})
const proxyStatus=computed(()=>local.enabled?'本机代理运行中':'本机代理已停止')
const engineTitle=computed(()=>[proxyStatus.value,local.enabled&&'127.0.0.1:'+local.port,info.value?.core&&'1S-Core v'+info.value.core].filter(Boolean).join(' · '))
const system=ref<SystemState>({active:false,pending:false,warning:''}),switching=ref(false),toast=ref(false)
const proxy=ref<InstanceType<typeof ProxyClient>>()
const sources=computed(()=>[{id:'',name:'本机',url:'',remember:false},...panels.value])
const testTarget=ref(0)
function openTuning(id:number){
  testTarget.value=id
  void show('tuning')
}
const source=computed(()=>sources.value.find(p=>p.id===selected.value)||sources.value[0])
const binding=ref(false),saving=ref(false),bindError=ref('')
const form=reactive({id:'',name:'',url:'',key:'',remember:false})
const track=ref('stable'),checking=ref(false),release=ref<Version>()
const releaseTrack=ref<InstanceType<typeof ReleaseTrack>>()
const loadBranches=()=>desk().Branches()
const onlyHost=(url:string)=>{try{return new URL(url).host}catch{return '地址无效'}}
watch(track,()=>release.value=undefined)
const insecure = computed(() => remoteHTTP(form.url))
const confirmHTTP = ref(false)
watch(() => form.url, () => { confirmHTTP.value = false })
watch(binding,open=>{if(!open){form.key='';confirmHTTP.value=false}})
async function show(id:Page){
  page.value=id
  if(!monitoring.value)wall.value=false
  await nextTick()
  document.querySelector('.work-area')?.scrollTo({top:0})
}
function openMonitor(){
  if(remoteActive.value)remoteView.value?.clearAlerts()
  use('controller')
}
function openAlerts(){
  if(remoteActive.value){remoteView.value?.openAlerts();return}
  use('controller','attention')
}
function openWall(){
  if(remoteActive.value){remoteView.value?.openWall();return}
  use('controller','wall')
}
function shortcut(event:KeyboardEvent){
  const primary=mac.value?(event.metaKey&&!event.ctrlKey):(event.ctrlKey&&!event.metaKey)
  if(!primary || event.altKey || event.shiftKey ||
    event.isComposing || event.keyCode===229 || event.repeat || event.defaultPrevented)return
  const toggle=event.key.toLowerCase()==='b'
  const id=event.key===','?'settings':event.key==='1'?'monitor':tools[Number(event.key)-2]?.id
  const target=event.target
  if((!id&&!toggle) || hasOpenOverlay() || (target instanceof HTMLElement &&
    (target.isContentEditable || target.closest('input,textarea,select,[role="textbox"]'))))return
  event.preventDefault()
  if(toggle)collapsed.value=!collapsed.value
  else if(id==='monitor')use('controller')
  else if(id)void show(id)
}
function use(id:string,view:'all'|'attention'|'wall'='all'){
  if(id==='controller'){
    if(view!=='wall')fleetView.value?.clear()
    fleetFilter.value=view==='attention'?'attention':'all'
    wall.value=view==='wall'
  }
  selected.value=id
  testTarget.value=0
  void show(id!=='controller'&&page.value==='tuning'?'tuning':'monitor')
}
function edit(panel?:Panel){
  Object.assign(form,{id:'',name:'',url:'',remember:false},panel??{},{key:''})
  bindError.value=''
  binding.value=true
}
function changeAddress(url:string){
 const next=(url||'').trim()
 if(next.startsWith('1sui-monitor:')){changeKey(next);return}
 if(form.url&&next!==form.url)form.key=''
 form.url=next
}
function changeKey(text:string){
 bindError.value=''
 const input=(text||'').trim()
 if(!input.startsWith('1sui-monitor:')){form.key=input;return}
 const item=decodeBindCode(input)
 if(!item || (form.id && form.url!==item.url)){
   bindError.value=item?'绑定码属于其他主控，请添加新主控。':'绑定码无效。请检查主控地址（支持 HTTP / HTTPS，不可包含登录凭据）。'
   form.key=''
   return
 }
 Object.assign(form,item)
}
async function connect(){
 if(saving.value||!form.key||!form.url||(insecure.value&&!confirmHTTP.value))return
 saving.value=true
 try{
  const panel=await desk().Connect(form.name,form.url,form.key,form.remember,insecure.value && confirmHTTP.value)
  const k='billing:'+panel.id
  if(panel.remember && sessionBills.has(panel.id)){
    localStorage.setItem(k,JSON.stringify(sessionBills.get(panel.id)))
    sessionBills.delete(panel.id)
  }else if(!panel.remember && localStorage.getItem(k)){
    try{sessionBills.set(panel.id,JSON.parse(localStorage.getItem(k)!))}finally{localStorage.removeItem(k)}
  }
  panels.value=await desk().Panels()
  binding.value=false
  use(panel.id)
  await nextTick()
  window.dispatchEvent(new Event('panel-connected'))
 }catch(e){bindError.value=message(e)}finally{saving.value=false}
}
const ask=(message:string)=>desk().Confirm(message)
async function openV2rayN(){
 try{await desk().OpenV2rayN()}catch(e){warning.value=message(e)}
}
async function forget(p:Panel){
 if(!await ask('移除「'+p.name+'」及保存在本机的监控密钥与账单标注？'))return
 try{
  await desk().Forget(p.id)
  panels.value=await desk().Panels()
  sessionBills.delete(p.id)
  localStorage.removeItem('billing:'+p.id)
  if(selected.value===p.id)use('')
 }catch(e){warning.value=message(e)}
}
async function checkUpdate(){
 checking.value=true
 try{release.value=await desk().CheckUpdate(track.value)}
 catch(e){warning.value=message(e)}finally{checking.value=false}
}
function onStatus(enabled:boolean,port:number,auth:boolean,current:string){
 Object.assign(local,{enabled,port,auth,current})
}
async function call(action:string,data:string){
 try{return await desk().Client(action,data)}
 finally{if(action!=='state')system.value=await desk().SystemProxy('status')}
}
async function reloadClient(){
 try{
  if(proxy.value)await proxy.value.load()
  else{
   const v=await desk().Client('summary','{}')
   onStatus(v.enabled,v.port,v.auth,'')
  }
  system.value=await desk().SystemProxy('status')
 }catch(e){warning.value=message(e)}
}
async function setSystem(action:string){
 if(switching.value)return
 if(action==='enable'&&!await ask('将系统代理指向本机 '+local.port+' 端口？已存在的系统代理将被暂时替换，退出应用时恢复。'))return
 if(action==='detach'&&!await ask('保留其他应用当前的设置，并移除 1S-UI 保存的旧代理备份？'))return
 switching.value=true
 try{system.value=await desk().SystemProxy(action);warning.value=''}
 catch(e){warning.value=message(e);system.value=await desk().SystemProxy('status')}finally{switching.value=false}
}
async function copyPort(){
 try{await copyText('127.0.0.1:'+local.port);toast.value=true}catch{warning.value='复制失败，请手动复制端口。'}
}
async function quit(){
 if(system.value.active)await setSystem('restore')
 if(!system.value.active)await desk().Quit()
}
let cancel:undefined|(()=>void)
onMounted(async()=>{
 window.addEventListener('keydown',shortcut)
 try{
  const [data,list,inventory]=await Promise.all([
    desk().Info(),desk().Panels(),desk().LocalServers().catch(e=>{warning.value=message(e);return []}),
  ])
  servers.value=inventory
  panels.value=list||[]
  selected.value='controller'
  track.value=data.source||'stable'
  system.value=data.system
  if(data.notice)warning.value=data.notice
  info.value=data
  await reloadClient()
  void desk().MCPStatus?.().then(s=>{mcpRunning.value=!!s?.running}).catch(()=>{})
  cancel=window.runtime.EventsOn('tray',async(target,err)=>{
   warning.value=err
   await show(target)
   await reloadClient()
  })
 }catch(e){warning.value=message(e)}
})
onBeforeUnmount(()=>{
  window.removeEventListener('keydown',shortcut)
  cancel?.()
})
</script>
