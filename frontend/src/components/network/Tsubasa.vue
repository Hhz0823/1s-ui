<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import {useI18n} from 'vue-i18n'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import Data from '@/store/modules/data'
import QrcodeVue from 'qrcode.vue'
import {copyText} from '@/utils/clipboard'
import {downloadBlob,fetchBackendObject} from '@/utils/backend'

type Server = {host:string,bind:string,port:number,count:number,address:string,rate:number,fec:boolean,harq:boolean,gateway:boolean}
type Peer = {id:number,name:string,ip:string,disabled:boolean}
type Status = {revision:number,server:Server,peers:Peer[],enabled:boolean,running:boolean,installed:boolean,linux:boolean,tun:boolean,next_ip:string}
type Result = Status & {uri?:string,client_config?:string,server_config?:string,peers_config?:string}
const {locale}=useI18n()
const text=(cn:string,en:string)=>locale.value.startsWith('zh')?cn:en
const props=defineProps<{refresh:number}>()
const emit=defineEmits<{busy:[value:boolean]}>()
const state=ref<Status>(), form=ref<Server>()
const action=ref(''),error=ref(''),notice=ref('')
const files=ref<{name:string,link?:string,client?:string,server?:string,peers?:string}>()
const adding=ref(false),qr=ref(false)
const peer=ref({name:'',ip:'',password:''})
const dirty=computed(()=>JSON.stringify(state.value?.server)!==JSON.stringify(form.value))
const locked=computed(()=>!!action.value||!!state.value?.enabled||!!state.value?.running)
const active=computed(()=>state.value?.peers.filter(p=>!p.disabled).length||0)
const canStart=computed(()=>state.value?.installed&&state.value.linux&&state.value.tun&&active.value>0&&!dirty.value)
const ports=computed(()=>form.value?form.value.port+(form.value.count>1?'–'+(Number(form.value.port)+Number(form.value.count)-1):''):'—')
const bindItems=computed(()=>[
 {title:text('仅本机 · 127.0.0.1','Loopback · 127.0.0.1'),value:'127.0.0.1'},
 {title:text('所有 IPv4 · 0.0.0.0','All IPv4 · 0.0.0.0'),value:'0.0.0.0'},
 {title:text('所有 IPv6 · ::','All IPv6 · ::'),value:'::'}
])
const advancedValid=computed(()=>{
 const f=form.value
 return !!f && Number.isInteger(f.rate) && f.rate>=0 && f.rate<=100000 && !!f.address?.trim()
})
const valid=computed(()=>{
 const f=form.value
 return f && !!f.host.trim() && [f.port,f.count].every(v=>Number.isInteger(v))
  && f.port>=1024 && f.count>=1 && f.count<=64 && f.port+f.count-1<=65535
  && advancedValid.value
})
const path='api/network-center/tsubasa'
const readiness=computed(()=>!state.value?.linux?text('托管服务端需要 Linux。这里可以生成配置和分享链接。','Hosting requires Linux. You can export profiles here.')
 :!state.value.installed?text('未检测到 tsubasa-tun。把上游程序放入 1S-UI 的 bin 目录后刷新。','Place tsubasa-tun in the panel bin directory and refresh.')
 :!state.value.tun?text('缺少 /dev/net/tun，请检查主机或容器权限。','Check access to /dev/net/tun on this host.'):'')
function reset(){if(state.value)form.value={...state.value.server}}
function closeFiles(){files.value=undefined;qr.value=false}
function closeAdd(){adding.value=false;peer.value={name:'',ip:'',password:''}}
function add(){
 closeAdd()
 peer.value.ip=state.value?.next_ip||''
 adding.value=true
}
function saveFile(data:string|undefined,name:string){
 if(data)downloadBlob(new Blob([data],{type:'application/toml;charset=utf-8'}),name)
}
async function copy(){
 try{await copyText(files.value?.link||'');notice.value=text('分享链接已复制，请妥善保管。','Link copied. Keep it private.')}
 catch{error.value=text('无法复制，请下载客户端配置。','Copy unavailable. Download the client profile.')}
}
async function run(op='status',item?:Peer){
 if(action.value)return
 const confirmText:Record<string,string>={
  start:text('启动会创建 TUN 网卡并监听 UDP 端口，面板重启后自动恢复。','Starting creates a TUN adapter, opens UDP ports and enables automatic startup with the panel.')+
    (form.value?.gateway?text(' 网关模式还会更改主机转发和 NAT 规则。',' Gateway mode also modifies forwarding and NAT.'):''),
  stop:text('停止将断开当前 Tsubasa 连接。','Stop Tsubasa and disconnect clients?'),
  remove:text('删除这个客户端？原链接将失效。','Remove this client and revoke its link?'),
  rotate:text('轮换密码后，设备需要重新导入新链接。','Rotate the password and invalidate the old link?'),
  export:text('服务端配置包含所有已启用客户端的密码。请只在可信设备保存。','The server export contains passwords for all enabled clients. Save only on a trusted device.')
 }
 const prompt=confirmText[op]
 if(prompt&&!window.confirm(prompt))return
 error.value='';notice.value='';action.value=op;emit('busy',true)
 try{
  const payload={action:op,revision:state.value?.revision,id:item?.id,confirm:!!prompt,
    ...(op==='save'?{server:form.value}:op==='add'?peer.value:{})}
  const {uri,client_config,server_config,peers_config,...report}=await fetchBackendObject<Result>(path,
    op==='status'?{cache:'no-store'}:{method:'POST',cache:'no-store',body:JSON.stringify(payload)})
  const keep=op==='status'&&dirty.value
  if(keep && report.revision!==state.value?.revision){
    error.value=text('服务器配置已更改，请先撤销本地编辑再刷新。','Server settings changed. Undo local edits and refresh.')
    return
  }
  state.value=report
  if(!keep)reset()
  if(op==='add')closeAdd()
  if(op==='share')files.value={name:item!.name,link:uri,client:client_config}
  else if(op==='export')files.value={name:text('服务端配置','Server profiles'),server:server_config,peers:peers_config}
  else if(op!=='status'){
   notice.value=text('操作已完成','Done')
   void Data().loadData()
  }
 }catch(e){error.value=e instanceof Error?e.message:String(e)}
 finally{action.value='';emit('busy',false)}
}
let timer:number
onMounted(()=>{
 void run()
 timer=window.setInterval(()=>{
  if(state.value?.enabled && !document.hidden && !action.value && !files.value)void run()
 },15000)
})
watch(()=>props.refresh,()=>run())
onBeforeUnmount(()=>{window.clearInterval(timer);closeFiles();closeAdd()})
</script>

<template>
 <section class="ts" aria-label="Tsubasa">
  <v-alert v-if="error && !adding && !files" type="error" variant="tonal" role="alert" density="compact">{{error}}</v-alert>
  <v-progress-linear v-if="!state && action" indeterminate/>
  <template v-if="form && state">
   <header class="nc-card ts-top">
    <div class="nc-line">
     <div class="ts-brand"><span class="ts-symbol"><v-icon icon="mdi-send" size="22"/></span><div><h2>Tsubasa</h2><p>UDP · Streams · Yamabiko</p></div></div>
     <div class="ts-actions">
      <span class="ts-status" :class="{on:state.running}">{{state.running?text('运行中','Running'):state.enabled?text('异常停止','Interrupted'):text('未运行','Stopped')}}</span>
      <v-btn v-if="state.enabled||state.running" color="error" variant="tonal" :loading="action==='stop'" @click="run('stop')">{{text('停止服务','Stop')}}</v-btn>
      <v-btn v-else color="primary" prepend-icon="mdi-play" :disabled="!canStart||locked" :loading="action==='start'" @click="run('start')">{{text('启动服务','Start')}}</v-btn>
     </div>
    </div>
    <div class="ts-route">
     <div><small>{{text('隧道地址','Tunnel address')}}</small><bdi>{{form.address||'—'}}</bdi></div>
     <div><small>{{text('UDP 端口','UDP ports')}}</small><bdi>{{ports}}</bdi></div>
     <div><small>{{text('已启用设备','Enabled devices')}}</small><bdi>{{active}} / 64</bdi></div>
     <div><small>{{text('共享上限','Shared limit')}}</small><bdi>{{form.rate?form.rate+' Mbps':text('不限速','Unlimited')}}</bdi></div>
    </div>
    <p v-if="state.enabled && !state.running" class="ts-warn">{{text('服务已中断。请先停止服务，检查端口和权限后再启动。','Service interrupted. Stop it, check ports and permissions, then start it again.')}}</p>
    <p v-if="readiness" class="ts-warn"><v-icon icon="mdi-information-outline" size="16"/> {{readiness}}</p>
   </header>
   <div class="ts-grid">
    <article class="nc-card">
     <div class="nc-line"><h2>{{text('服务端设置','Server settings')}}</h2>
      <div class="ts-actions">
       <v-btn v-if="dirty" variant="text" :disabled="locked" @click="reset">{{text('撤销','Undo')}}</v-btn>
       <v-btn color="primary" variant="flat" :disabled="locked||!dirty||!valid" :loading="action==='save'" @click="run('save')">{{text('保存设置','Save settings')}}</v-btn>
      </div>
     </div>
     <v-text-field v-model.trim="form.host" :label="text('客户端连接地址','Public hostname or IP')" placeholder="vpn.example.org" :disabled="locked" persistent-placeholder hide-details/>
     <v-select v-model="form.bind" :items="bindItems" :disabled="locked" :label="text('监听范围','Listen address')" hide-details/>
     <div class="ts-pair">
      <v-text-field v-model.number="form.port" :disabled="locked" type="number" min="1024" max="65535" :label="text('起始端口','First port')" hide-details/>
      <v-text-field v-model.number="form.count" :disabled="locked" type="number" min="1" max="64" :label="text('连续端口数','Port count')" hide-details/>
     </div>
     <AdvancedOptions :invalid="!advancedValid" :hint="text('隧道、带宽、纠错和网关','Tunnel, bandwidth, recovery and gateway')">
      <div class="ts-fields">
       <v-text-field v-model.trim="form.address" :disabled="locked" :label="text('服务器隧道地址 / 前缀','Server address / prefix')" placeholder="10.9.0.1/24" hide-details/>
       <v-text-field v-model.number="form.rate" :disabled="locked" type="number" min="0" max="100000" :label="text('共享带宽 · 0 不限','Shared bandwidth · 0 unlimited')" suffix="Mbps" hide-details/>
       <div class="ts-flags">
        <v-switch v-model="form.fec" @update:model-value="v=>{if(!v && form)form.harq=false}" :disabled="locked" label="FEC" density="compact" hide-details color="primary"/>
        <v-switch v-model="form.harq" :disabled="locked||!form.fec" label="HARQ" density="compact" hide-details color="primary"/>
        <v-switch v-model="form.gateway" :disabled="locked" :label="text('网关模式','Gateway')" density="compact" hide-details color="primary"/>
       </div>
       <p v-if="!advancedValid" class="ts-warn">{{ text('请填写隧道地址，带宽须为 0 到 100000 的整数。','Enter the tunnel address and a whole bandwidth value from 0 to 100000.') }}</p>
      </div>
     </AdvancedOptions>
     <p v-if="form.gateway" class="ts-warn">{{text('启动时会调整主机转发及 NAT，请先检查现有网关规则。','Starting changes forwarding and NAT. Review existing gateway rules first.')}}</p>
     <p v-if="form.bind==='127.0.0.1'">{{text('当前只允许本机连接。远程设备接入时需选择外部监听范围。','Loopback only. Choose an external listener for remote devices.')}}</p>
    </article>
    <article class="nc-card">
     <div class="nc-line"><h2>{{text('客户端','Clients')}} <small>{{state.peers.length}}</small></h2>
      <v-btn color="primary" variant="tonal" prepend-icon="mdi-plus" :disabled="locked||dirty||!state.server.host||!state.next_ip||state.peers.length>=64" @click="add">{{text('添加设备','Add device')}}</v-btn>
     </div>
     <div v-if="!state.peers.length" class="ts-empty">
      <v-icon icon="mdi-devices" size="34"/>
      <b>{{text('为每台设备分配独立地址','One address per device')}}</b>
      <p>{{text('先保存连接地址，再添加设备。系统会分配隧道 IP 和随机密码。','Save the server address, then add a device. It gets a tunnel IP and a random password.')}}</p>
     </div>
     <div v-for="p in state.peers" :key="p.id" class="ts-peer">
      <div><strong>{{p.name}}</strong><p><bdi>{{p.ip}}</bdi> · {{p.disabled?text('已停用','Disabled'):text('已启用','Enabled')}}</p></div>
      <div class="ts-actions">
       <v-btn size="small" variant="tonal" color="primary" prepend-icon="mdi-qrcode" :disabled="dirty||p.disabled||!!action" @click="run('share',p)">{{text('分享','Share')}}</v-btn>
       <v-menu>
        <template #activator="{props:menu}"><v-btn v-bind="menu" icon="mdi-dots-horizontal" size="small" variant="text" :aria-label="p.name" :disabled="locked||dirty"/></template>
        <v-list density="compact">
         <v-list-item @click="run(p.disabled?'enable':'disable',p)">{{p.disabled?text('启用','Enable'):text('停用','Disable')}}</v-list-item>
         <v-list-item @click="run('rotate',p)">{{text('轮换密码','Rotate password')}}</v-list-item>
         <v-list-item class="text-error" @click="run('remove',p)">{{text('删除设备','Remove')}}</v-list-item>
        </v-list>
       </v-menu>
      </div>
     </div>
     <p v-if="state.peers.length && !state.next_ip" class="ts-warn">{{text('该隧道网段已无可用地址。','No addresses left in this subnet.')}}</p>
     <p v-if="locked && !action">{{text('修改配置或设备前，请先停止服务。','Stop the service to edit devices or settings.')}}</p>
     <div class="nc-foot ts-actions">
      <v-btn variant="outlined" prepend-icon="mdi-download" :disabled="!active||dirty||!!action" @click="run('export')">{{text('导出服务端配置','Export server files')}}</v-btn>
     </div>
     <p>{{text('将分享链接导入「客户端代理」或「出站」即可使用。上游组件需单独安装，请先阅读非商业许可。','Import the link under Proxy Client or Outbounds. Install the companion programs separately and review the noncommercial license.')}}</p>
     <div class="ts-links"><a href="https://github.com/AFK-in-RL/tsubasa/releases" target="_blank" rel="noopener noreferrer">tsubasa-tun ↗</a><a href="https://github.com/AFK-in-RL/yamabiko/releases" target="_blank" rel="noopener noreferrer">Yamabiko ↗</a></div>
    </article>
   </div>
  </template>
  <v-dialog :model-value="adding" max-width="460" :persistent="!!action" @update:model-value="!$event && closeAdd()">
   <v-card><v-card-title>{{text('添加设备','Add device')}}</v-card-title>
    <v-card-text class="ts-fields">
     <v-alert v-if="error" type="error" variant="tonal" density="compact">{{error}}</v-alert>
     <v-text-field v-model.trim="peer.name" autofocus :label="text('设备名称','Device name')" maxlength="48" hide-details/>
     <v-text-field v-model.trim="peer.ip" :label="text('隧道 IPv4','Tunnel IPv4')" hide-details/>
     <v-text-field v-model="peer.password" type="password" autocomplete="new-password" :label="text('密码 · 留空自动生成','Password · blank for random')" :hint="text('自定义密码至少 16 字节，每台设备必须不同。','Use a different password of at least 16 bytes per device.')" persistent-hint/>
    </v-card-text>
    <v-card-actions><v-spacer/><v-btn :disabled="!!action" @click="closeAdd">{{text('取消','Cancel')}}</v-btn><v-btn color="primary" variant="flat" :loading="!!action" :disabled="!peer.name" @click="run('add')">{{text('添加','Add')}}</v-btn></v-card-actions>
   </v-card>
  </v-dialog>
  <v-dialog :model-value="!!files" max-width="470" @update:model-value="!$event && closeFiles()">
   <v-card v-if="files">
    <v-card-title>{{files.name}}</v-card-title>
    <v-card-text class="ts-fields">
     <v-alert type="warning" density="compact" variant="tonal">{{text('链接、二维码和文件均含密码，请仅发送给可信设备。','Links, QR codes and profiles contain passwords. Share only with trusted devices.')}}</v-alert>
     <v-alert v-if="error" type="error" variant="tonal">{{error}}</v-alert>
     <template v-if="files.link">
      <div v-if="qr" class="ts-code"><QrcodeVue :value="files.link" :size="200" level="M"/></div>
      <v-btn variant="outlined" prepend-icon="mdi-qrcode" @click="qr=!qr">{{qr?text('隐藏二维码','Hide QR code'):text('显示二维码','Show QR code')}}</v-btn>
      <v-btn color="primary" prepend-icon="mdi-content-copy" @click="copy">{{text('复制分享链接','Copy link')}}</v-btn>
      <v-btn variant="tonal" prepend-icon="mdi-download" @click="saveFile(files.client,'yamabiko.toml')">yamabiko.toml</v-btn>
      <small>SOCKS5 / HTTP · 127.0.0.1:10818</small>
     </template>
     <template v-else>
      <v-btn prepend-icon="mdi-download" variant="tonal" @click="saveFile(files.server,'exit.toml')">exit.toml</v-btn>
      <v-btn prepend-icon="mdi-download" variant="tonal" @click="saveFile(files.peers,'peers.toml')">peers.toml</v-btn>
     </template>
    </v-card-text>
    <v-card-actions><v-spacer/><v-btn @click="closeFiles">{{text('关闭','Close')}}</v-btn></v-card-actions>
   </v-card>
  </v-dialog>
  <v-snackbar :model-value="!!notice" timeout="2300" @update:model-value="notice=''">{{notice}}</v-snackbar>
 </section>
</template>

<style scoped>
.ts,.ts-fields{display:grid;gap:16px;min-width:0}
.ts-grid{display:grid;grid-template-columns:minmax(330px, .9fr) minmax(320px,1.1fr);align-items:start;gap:16px}
.ts-top{position:relative;overflow:hidden}
.ts-brand,.ts-actions,.ts-flags,.ts-links{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.ts-symbol{width:44px;height:44px;display:grid;place-items:center;border-radius:14px;color:var(--ui-link);background:rgba(var(--v-theme-primary),.1)}
.ts-status{display:inline-flex;gap:7px;align-items:center;color:var(--ui-secondary);font-size:.85rem}
.ts-status:before{content:'';height:7px;width:7px;border-radius:50%;background:currentColor}
.ts-status.on{color:rgb(var(--v-theme-success))}
.ts-route{display:grid;grid-template-columns:1.3fr repeat(3,1fr);background:var(--ui-control);border-radius:12px;padding:13px 0;row-gap:14px}
.ts-route>div{display:grid;gap:5px;min-width:0;padding-inline:18px;border-inline-start:1px solid var(--ui-separator)}
.ts-route>div:first-child{border-inline-start:0}
.ts-route small,.ts-empty>i,.ts-code+small,.ts h2 small{color:var(--ui-secondary);font-weight:450}
.ts-route bdi{font-size:1.02rem;font-weight:600;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
.ts-pair{display:grid;gap:12px;grid-template-columns:repeat(2,minmax(0,1fr))}
.ts-flags{justify-content:space-between}
.ts-flags :deep(.v-switch){flex:0 1 auto}
.ts-peer{border-top:1px solid var(--ui-separator);display:flex;align-items:center;gap:10px;justify-content:space-between;flex-wrap:wrap;padding-top:14px;overflow-wrap:anywhere}
.ts-empty{display:grid;justify-items:center;gap:12px;text-align:center;padding:34px 15px}
.ts-empty p{max-width:32em}
.ts .ts-warn{display:flex;gap:8px;align-items:center}
.ts-links a{font-weight:500;color:var(--ui-link);font-size:.87rem}
.ts-code{display:grid;place-items:center;padding:13px;justify-self:center;background:white;border-radius:8px}
@media(max-width:1020px){.ts-grid{grid-template-columns:1fr}}
@media(max-width:740px){
 .ts-route{grid-template-columns:repeat(2,minmax(0,1fr))}
 .ts-route>div:nth-child(3){border-inline-start:0}
 .ts-route>div{padding-inline:12px}
 .ts .ts-grid{grid-template-columns:minmax(0,1fr)}
}
</style>
