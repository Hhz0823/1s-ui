<template>
  <v-app class="app-root desktop">
    <div class="shell" :data-workspace="page">
      <aside class="sidebar">
        <div class="brand"><PanelBrand/><div>1S-UI<small>{{info?.version ? 'v'+info.version.replace('-preview.',' P') : 'DESKTOP'}}</small></div></div>
        <nav aria-label="工作区">
          <button v-for="entry in sections" :key="entry.id" type="button" :aria-pressed="page===entry.id" @click="show(entry.id)">
            <v-icon :icon="entry.icon" size="19"/>{{entry.title}}
            <i v-if="entry.id==='proxy'" class="signal" :class="{on:local.enabled}"/>
          </button>
        </nav>
        <div class="panel-list">
          <div class="group-title"><span>监控来源 · {{sources.length}}</span><v-btn size="x-small" icon="mdi-plus" variant="text" aria-label="连接主控" @click="edit()"/></div>
          <button v-for="node in sources" :key="node.id" :title="node.name" type="button" :aria-pressed="selected===node.id" @click="use(node.id)">
            <v-icon :icon="node.id?'mdi-server-outline':'mdi-laptop'" size="17"/>
            <span>{{node.name}}</span><v-icon v-if="selected===node.id" icon="mdi-check" size="15"/>
          </button>
        </div>
        <button type="button" class="engine" @click="show('proxy')" aria-label="查看本机代理">
          <b><v-icon icon="mdi-layers-triple-outline" size="18"/>1S-Core<v-icon icon="mdi-chevron-right" size="15"/></b>
          <small>v{{info?.core || '—'}}</small>
          <span><i class="signal" :class="{on:local.enabled}"/>{{local.enabled?'本机代理运行中':'本机代理已停止'}}</span>
          <small v-if="local.enabled">127.0.0.1:{{local.port}}</small>
        </button>
        <div class="dock">
          <v-btn variant="text" size="small" :icon="dark?'mdi-white-balance-sunny':'mdi-weather-night'" aria-label="切换明暗" title="切换明暗" @click="toggleTheme"/>
          <v-btn variant="text" size="small" icon="mdi-window-minimize" aria-label="最小化或隐藏到托盘" title="最小化或隐藏到托盘" @click="desk().Hide()"/>
          <v-btn variant="text" size="small" icon="mdi-power" aria-label="退出应用" title="退出应用" @click="quit"/>
        </div>
      </aside>
      <main class="work-area">
        <v-alert v-if="warning" class="mb-3" type="warning" density="compact" variant="tonal" closable @click:close="warning=''">{{warning}}</v-alert>
        <v-alert v-if="system.pending" class="mb-3" type="warning" variant="tonal" density="compact">
          {{system.warning}}
          <v-btn variant="text" size="small" @click="setSystem('restore')">恢复原设置</v-btn>
          <v-btn variant="text" size="small" @click="setSystem('detach')">解除接管</v-btn>
        </v-alert>
        <DesktopMonitor v-if="info" :active="page==='monitor'" :key="selected" :source="source" @bind="edit()" @adjust="edit(source)" @tuning="openTuning"/>
        <DesktopTuning v-if="page==='tuning'" :key="source.id" :source="source" :initial-target="testTarget" @bind="edit()" @adjust="edit(source)"/>
        <section v-if="page==='proxy'" class="proxy-page">
          <header class="topline"><div><h1><v-icon icon="mdi-swap-horizontal"/>本机代理</h1><p>1S-Core · sing-box 与 Xray · 仅作用于本机</p></div>
            <v-btn variant="tonal" prepend-icon="mdi-refresh" @click="reloadClient">刷新</v-btn>
          </header>
          <div class="port-strip">
            <div><span class="overline">HTTP + SOCKS5</span><button type="button" @click="copyPort" :title="'复制端口地址'">127.0.0.1:{{local.port}} <v-icon icon="mdi-content-copy" size="14"/></button></div>
            <div><span class="overline">当前节点</span><strong>{{ local.current || '未选择' }}</strong></div>
            <div><span class="overline">系统代理</span><strong>{{system.active?'已接管':system.pending?'等待恢复':'保持原设置'}}</strong></div>
            <v-btn :loading="switching" :disabled="!system.active&&!system.pending&&(!local.enabled||local.auth)" variant="flat" color="primary" @click="setSystem(system.active||system.pending?'restore':'enable')">{{system.active||system.pending?'恢复系统代理':'启用系统代理'}}</v-btn>
          </div>
          <p v-if="!system.active&&(!local.enabled||local.auth)" class="proxy-help"><v-icon icon="mdi-information-outline" size="16"/> {{local.auth?'设置了端口认证，不能直接接管系统代理。':'导入并选择节点后开启本机代理，即可使用上方端口。'}}</p>
          <ProxyClient ref="proxy" :desktop="call" :ask="ask" @status="onStatus"/>
        </section>
        <section v-if="page==='settings'" class="desk-settings">
          <header class="topline"><div><h1><v-icon icon="mdi-cog-outline"/>主控与设置</h1><p>管理监控来源、版本更新和本机运行方式</p></div>
            <v-btn variant="flat" color="primary" prepend-icon="mdi-plus" @click="edit()">连接主控</v-btn></header>
          <article class="source-settings">
            <h2><v-icon icon="mdi-server-network"/>已连接主控 <small>{{panels.length}}</small></h2>
            <p v-if="!panels.length">现在只显示本机资源。使用主控的监控密钥添加服务器列表。</p>
            <div class="bound" v-for="item in panels" :key="item.id">
              <div><b>{{item.name}}</b><small>{{onlyHost(item.url)}} · {{item.remember?'已记住密钥':'仅本次连接'}}</small></div>
              <v-btn size="small" variant="tonal" color="primary" @click="use(item.id)">查看</v-btn>
              <v-btn size="small" variant="text" @click="edit(item)">更新密钥</v-btn>
              <v-btn size="small" variant="text" color="error" @click="forget(item)">移除</v-btn>
            </div>
          </article>
          <article>
            <h2><v-icon icon="mdi-palette-outline"/>界面外观</h2>
            <ChoiceField :model-value="appearance.theme" label="主题"
              :options="[{value:'system',title:'跟随系统'},{value:'ops',title:'白色'},{value:'opsDark',title:'深色'}]"
              @update:model-value="setAppearance('theme',$event)"/>
            <ChoiceField :model-value="appearance.motion" :label="$t('fleet.motion.title')"
              :options="['auto','vivid','static'].map(value=>({value,title:$t('fleet.motion.'+value)}))"
              @update:model-value="setAppearance('motion',$event)"/>
          </article>
          <article>
            <h2><v-icon icon="mdi-update"/>版本与更新</h2>
            <p>1S-UI {{info?.version}}　·　1S-Core {{info?.core}}　·　Xray {{info?.xray}}　·　{{info?.os}} / {{info?.arch}}</p>
            <ReleaseTrack ref="releaseTrack" v-model="track" :disabled="checking" :fetch-branches="loadBranches"/>
            <div class="updates">
              <v-btn variant="tonal" color="primary" :loading="checking" :disabled="releaseTrack?.valid===false" @click="checkUpdate">保存渠道并检查</v-btn>
              <span v-if="release?.latest">最新发布 {{release.latest}}{{release.prerelease?' · 预览':''}}</span>
              <span v-else-if="release">该渠道暂无可用发布</span>
              <a v-if="release?.release_url" :href="release.release_url" @click.prevent="desk().OpenWebsite(release.release_url)">查看发布包 ↗</a>
            </div>
            <p>桌面端只检查发布信息。请从发布页选择对应系统的桌面包，退出应用后替换。</p>
          </article>
          <article class="runtime-settings"><h2><v-icon icon="mdi-laptop"/>本机运行</h2>
            <p>托盘或菜单栏可用时，关闭窗口后继续运行。Windows 无托盘时，关闭窗口会退出。退出应用会停止本机代理，并尝试恢复接管前的系统设置。再次打开时只恢复上次启用的本机端口。</p>
            <p>也可使用已安装的 v2rayN。请先停止本机代理并恢复系统设置。两款应用的配置彼此独立。</p>
            <v-btn class="mt-3" prepend-icon="mdi-open-in-new" variant="tonal" :disabled="local.enabled||system.active||system.pending" @click="openV2rayN">打开 v2rayN</v-btn>
          </article>
        </section>
      </main>
    </div>
    <v-dialog v-model="binding" max-width="502" :persistent="saving" scrollable>
      <v-card class="bind-panel">
        <v-card-title><v-icon icon="mdi-link-variant" size="20" color="primary"/> {{form.id?'更新监控密钥':'连接主控'}}</v-card-title>
        <v-card-text>
          <p>在主控「设置 → 手机与桌面监控」复制绑定码，粘贴到下方密钥栏，核对地址后连接。也可以分别填写地址和监控密钥。</p>
          <v-text-field v-model.trim="form.name" maxlength="64" label="主控名称（选填）" hide-details placeholder="例如 东京集群"/>
          <v-text-field :model-value="form.url" @update:model-value="changeAddress" label="主控地址" placeholder="https://panel.example.org/" :readonly="!!form.id" hide-details autocomplete="off"/>
          <v-text-field :model-value="form.key" @update:model-value="changeKey" label="监控密钥或绑定码" type="password" autocomplete="new-password" maxlength="4096" hide-details @keydown.enter="connect"/>
          <v-checkbox v-model="form.remember" :label="info?.os==='darwin'?'用 macOS 钥匙串记住密钥':'用 Windows 当前用户凭据保护密钥'" hide-details density="compact"/>
          <v-alert v-if="bindError" type="error" density="compact" variant="tonal">{{bindError}}</v-alert>
        </v-card-text>
        <v-card-actions><v-spacer/><v-btn @click="binding=false" :disabled="saving">取消</v-btn><v-btn variant="flat" color="primary" :loading="saving" :disabled="!form.key||!form.url" @click="connect">验证并连接</v-btn></v-card-actions>
      </v-card>
    </v-dialog>
    <v-snackbar v-model="toast" timeout="2200">端口地址已复制</v-snackbar>
  </v-app>
</template>
<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import {computed,onMounted,onBeforeUnmount,nextTick,reactive,ref,watch} from 'vue'
import {useTheme} from 'vuetify'
import ChoiceField from '@/components/ChoiceField.vue'
import {appearance,setAppearance,setupAppearance} from '@/plugins/themes'
import PanelBrand from '@/components/PanelBrand.vue'
import ReleaseTrack from '@/components/ReleaseTrack.vue'
import {decodeBindCode} from '@/utils/monitor'
import {copyText} from '@/utils/clipboard'
import DesktopMonitor from './DesktopMonitor.vue'
import {desk,message,sessionBills,type Panel,type Info,type SystemState,type Version} from './native'

const ProxyClient = defineAsyncComponent(() => import('@/views/ProxyClient.vue'))
const DesktopTuning = defineAsyncComponent(() => import('./DesktopTuning.vue'))


const theme=useTheme()
setupAppearance(theme)
const dark=computed(()=>theme.global.current.value.dark)
const toggleTheme=()=>setAppearance('theme',dark.value?'ops':'opsDark')
const sections=[{id:'monitor',title:'服务器监控',icon:'mdi-monitor-dashboard'},{id:'tuning',title:'线路与调优',icon:'mdi-tune-variant'},{id:'proxy',title:'本机代理',icon:'mdi-swap-horizontal'},{id:'settings',title:'主控与设置',icon:'mdi-cog-outline'}] as const
type Page=typeof sections[number]['id']
const page=ref<Page>('monitor')
const info=ref<Info>(),warning=ref(''),panels=ref<Panel[]>([]),selected=ref('')
const local=reactive({enabled:false,port:10808,auth:false,current:''})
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
watch(binding,open=>{if(!open)form.key=''})
async function show(id:Page){
  page.value=id
  await nextTick()
  document.querySelector('.work-area')?.scrollTo({top:0})
}
function use(id:string){
  selected.value=id
  localStorage.setItem('activePanel',id)
  testTarget.value=0
  void show(page.value==='tuning'?'tuning':'monitor')
}
function edit(panel?:Panel){
  Object.assign(form,{id:'',name:'',url:'',remember:false},panel??{},{key:''})
  bindError.value=''
  binding.value=true
}
function changeAddress(url:string){
 const next=(url||'').trim()
 if(form.url&&next!==form.url)form.key=''
 form.url=next
}
function changeKey(text:string){
 bindError.value=''
 const input=(text||'').trim()
 if(!input.startsWith('1sui-monitor:')){form.key=input;return}
 const item=decodeBindCode(input)
 if(!item || (form.id && form.url!==item.url)){
   bindError.value=item?'绑定码属于其他主控，请添加新主控。':'绑定码无效。远程主控需要 HTTPS，地址中不能包含登录凭据。'
   form.key=''
   return
 }
 Object.assign(form,item)
}
async function connect(){
 if(saving.value||!form.key||!form.url)return
 saving.value=true
 try{
  const panel=await desk().Connect(form.name,form.url,form.key,form.remember)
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
 try{
  const [data,list]=await Promise.all([desk().Info(),desk().Panels()])
  panels.value=list||[]
  const id=localStorage.getItem('activePanel')||''
  if(panels.value.some(item=>item.id===id))selected.value=id
  track.value=data.source||'stable'
  system.value=data.system
  warning.value=data.notice
  info.value=data
  await reloadClient()
  cancel=window.runtime.EventsOn('tray',async(target,err)=>{
   warning.value=err
   await show(target)
   await reloadClient()
  })
 }catch(e){warning.value=message(e)}
})
onBeforeUnmount(()=>cancel?.())
</script>
