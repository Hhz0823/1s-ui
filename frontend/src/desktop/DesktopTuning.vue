<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,ref,watch} from 'vue'
import { Button } from '@/components/ui/button'
import { Icons } from '@/components/ui/icons'
import HostTuning from '@/components/network/HostTuning.vue'
import {remoteHTTP,remoteTuner,tuningPage,type TuneRequest} from '@/utils/tuning'
import {desk,message,type Panel,type Overview,type LineReport,type Probe} from './native'

const props=defineProps<{source:Panel,panels?:Panel[],initialTarget:number}>()
const emit=defineEmits<{bind:[],adjust:[],select:[id:string]}>()
const overview=ref<Overview>()
const target=ref(props.initialTarget)
const nodes=computed(()=>overview.value?.servers??[])
const node=computed(()=>nodes.value.find(n=>n.id===target.value))
const tuner=computed(()=>{
  const n=node.value
  if(!n||!overview.value?.features?.host_tuning)return
  return n.id===0?{id:0,name:props.source.name+' · 主控本机',available:true}:remoteTuner(n)
})
const host=ref<InstanceType<typeof HostTuning>>()
const grant=ref(''),bandwidth=ref(false)
const authorized=computed(()=>!remoteHTTP(props.source.url)&&/^1sui-tune:[\w-]{43}$/.test(grant.value))
const loading=ref(false),working=ref(false),checking=ref(false),error=ref(''),failure=ref('')
const busy=computed(()=>loading.value||working.value||checking.value)
const grantPage=computed(()=>tuningPage(props.source.url,overview.value?.web_path,target.value))
const canTest=computed(()=>!!(node.value?.online&&overview.value?.features?.speedtest))
type Sample={line:LineReport,time:string,again:boolean}
const sample=ref<Sample>(),previous=ref<Sample>()
const channels=computed(()=>[{name:'TCP',now:sample.value?.line.tcp,before:previous.value?.line.tcp},
  {name:'UDP',now:sample.value?.line.udp,before:previous.value?.line.udp}])
const ms=(v:Probe|undefined,k:'avg_ms'|'jitter_ms'='avg_ms')=>v?.received?v[k].toFixed(1)+' ms':'—'
const mbps=(n?:number)=>n===undefined?'—':(n/1e6).toFixed(2)+' Mbps'
let closed=false
function reset(){
  grant.value=''
  sample.value=previous.value=undefined
  failure.value=''
  bandwidth.value=false
}
async function load(){
  if(!props.source.id||busy.value)return
  loading.value=true
  error.value=''
  try{
    overview.value=await desk().Overview(props.source.id)
    if(!tuner.value?.available)grant.value=''
  }catch(e){error.value=message(e);overview.value=undefined;reset()}
  finally{loading.value=false}
}
async function measure(again=false){
  if(!canTest.value||checking.value||closed)return
  checking.value=true
  failure.value=''
  const id=target.value
  const transfer=!again&&bandwidth.value
  try{
    const line=await desk().TestLine(props.source.id,id,transfer)
    if(closed||id!==target.value)return
    previous.value=sample.value
    sample.value={line,time:new Date().toLocaleTimeString(),again}
  }catch(e){failure.value=message(e)}
  finally{checking.value=false}
}
function test(){
  if(busy.value)return
  void measure()
  void host.value?.refresh()
}
function request(id:number,req:TuneRequest){
  return desk().Tune(props.source.id,id,req,req.action==='status'?'':grant.value)
}
watch(target,reset)
watch(grant,(_,old)=>{if(old)host.value?.invalidate()})
onMounted(load)
onBeforeUnmount(()=>{closed=true;reset()})
</script>
<template>
  <section class="line-page">
    <header class="topline">
      <div><h1>线路与调优</h1><p>{{source.id?source.name+' · 从此电脑直测目标服务器':'连接主控，检测电脑到服务器的实际线路'}}</p></div>
      <Button v-if="source.id" variant="outline" :aria-busy="loading" :disabled="busy" @click="load"><Icons.RefreshCw/>{{loading?'刷新中…':'刷新列表'}}</Button>
    </header>
    <div v-if="!source.id" class="line-card setup">
      <Icons.Network :size="32" aria-hidden="true"/>
      <h2>{{panels?.length?'选择一个已连接的主控开始测试':'选择左侧主控或添加新连接'}}</h2>
      <p>线路测速与内核调优通过已绑定主控发起。在主控「设置 → 监控与桌面」生成绑定码并允许测速，只查看参数无需调优授权。</p>
      <div class="setup-picks">
        <Button v-for="p in panels||[]" :key="p.id" variant="outline" @click="emit('select',p.id)"><Icons.Server/>{{p.name}}</Button>
        <Button @click="emit('bind')"><Icons.Plus/>连接主控</Button>
      </div>
    </div>
    <v-alert v-else-if="error" type="warning" variant="tonal">{{error}} <v-btn variant="text" size="small" @click="emit('adjust')">更新密钥</v-btn></v-alert>
    <template v-else-if="overview">
      <section class="line-card line-target">
        <div class="line-path">
          <span><v-icon icon="mdi-laptop" size="19"/>本机</span>
          <i :class="{testing:checking}"/>
          <span><v-icon icon="mdi-server-outline" size="19"/>{{node ? (node.id===0 ? source.name : node.name) : '未选择'}}</span>
          <b v-if="node" :class="{online:node.online}">{{node.online?'在线':'离线'}}</b>
        </div>
        <div class="line-controls">
          <v-select :model-value="node?.id" label="目标服务器" :disabled="busy" hide-details
            :items="nodes.map(n=>({value:n.id,title:(n.id===0?source.name+' · 主控本机':n.name)+(n.online?'':' · 离线')}))" @update:model-value="target=$event"/>
          <label><input type="checkbox" v-model="bandwidth" :disabled="!canTest||busy"/>实测带宽</label>
          <Button :disabled="busy||!canTest" :aria-busy="checking" @click="test"><Icons.Gauge/>{{checking?'测试中…':'一键测试'}}</Button>
        </div>
        <p v-if="!node">服务器列表已改变，请重新选择。</p>
        <p v-else-if="!node.online">该服务器当前离线。</p>
        <p v-else-if="!canTest">测速未开启。请在主控「设置 → 监控与桌面」允许测速，并确认测速端口可达。</p>
        <p v-else-if="bandwidth">本次额外进行 2 秒单连接下载和 2 秒上传，可能产生较多流量。调优后的自动复测仅检查延迟和丢包。</p>
        <p v-else>轻量检测发送 6 次 TCP 和 10 次 UDP 探测。调优成功后自动复测，保留上次数据对照。</p>
        <v-progress-linear v-if="checking" color="primary" indeterminate/>
        <p v-if="failure" class="text-error" role="alert">{{failure}}</p>
        <div v-if="sample" class="measurement" aria-live="polite">
          <div class="report-title"><b>{{sample.again?'调优后复测':'最近一次测试'}} · {{sample.time}}</b><span>端口 {{sample.line.port}}</span></div>
          <div class="line-table">
            <div><span>协议</span><span>平均延迟</span><span>抖动</span><span>丢包</span><span>已收 / 发送</span></div>
            <div v-for="c in channels" :key="c.name">
              <strong>{{c.name}}</strong>
              <b>{{ms(c.now)}}<small v-if="c.before">上次 {{ms(c.before)}}</small></b>
              <span>{{ms(c.now,'jitter_ms')}}</span>
              <span>{{c.now?.sent?c.now.loss_pct.toFixed(1)+'%':'—'}}</span><span>{{c.now?c.now.received+' / '+c.now.sent:'—'}}</span>
            </div>
          </div>
          <div v-if="sample.line.down||sample.line.up" class="throughput">
            <span>下载 <b>{{mbps(sample.line.down?.bits_per_second)}}</b></span>
            <span>上传 <b>{{mbps(sample.line.up?.bits_per_second)}}</b></span>
          </div>
          <p v-for="issue in sample.line.warnings" :key="issue" class="text-warning">{{issue}}</p>
        </div>
      </section>
      <template v-if="tuner?.available">
        <p v-if="remoteHTTP(source.url)" class="line-card">远程 HTTP 仅可查看调优状态。请通过 HTTPS 或本机 SSH 隧道绑定后再授权。</p>
        <div v-else class="line-card permit">
          <div><h2>调优权限 <a v-if="grantPage" :href="grantPage" target="_blank" rel="noopener noreferrer">打开主控授权页 ↗</a></h2>
            <p>在主控「设置 → 网络调优」为此服务器生成 15 分钟授权码。离开此页即清除本地输入。</p></div>
          <v-text-field type="password" autocomplete="one-time-code" label="授权码（可选）" :model-value="grant" hide-details
            :disabled="busy" clearable @update:model-value="grant=($event||'').trim()"/>
          <p v-if="grant&&!authorized" class="text-error">请粘贴完整的桌面调优授权码。</p>
        </div>
        <HostTuning :key="target" ref="host" :servers="[tuner]" :can-write="authorized" :request="request" :locked="checking||loading"
          @busy="working=$event" @applied="measure(true)"/>
      </template>
      <p v-else-if="node" class="line-card">{{overview.features?.host_tuning?'子服务器需在线、已受管、使用加密连接，并支持网络调优。':'该主控未提供桌面调优。请检查版本和主控授权。'}}</p>
    </template>
  </section>
</template>
<style scoped>
.line-page{display:grid;grid-template-columns:minmax(0,1fr);gap:16px;margin-inline:auto;max-width:1200px}
.line-page .topline{margin:0}
.line-card{padding:19px 21px;background:var(--ui-surface);border:1px solid var(--panel-edge);border-radius:var(--ui-radius-card);box-shadow:var(--ui-shadow);display:grid;gap:10px;min-width:0}
.line-path,.line-path span { display:flex; align-items:center; gap:9px; min-width:0; }
.line-path { margin-bottom:17px; gap:15px; font-size:.88rem; }
.line-path span { overflow-wrap:anywhere; }
.line-path span .v-icon { color:var(--ui-link); }
.line-path > i { flex:1; min-width:42px; height:2px; background:linear-gradient(90deg,rgba(var(--v-theme-primary),.5),rgba(var(--v-theme-info),.6)); position:relative; }
.line-path b { font-size:.75rem; font-weight:550; flex:none; }
.line-path .online { color:var(--mint); }
@media(prefers-reduced-motion:no-preference) {
 :root:not([data-motion=static]) .line-path .testing::after { content:''; position:absolute; top:-2px; width:6px; height:6px; background:var(--ui-link); box-shadow:0 0 12px currentColor; border-radius:50%; animation:travel 1s ease-in-out infinite alternate; }
}
@keyframes travel { from{left:0} to{left:calc(100% - 6px)} }
.line-card h2{font-size:1rem;font-weight:630;line-height:1.5}
.line-card p,.line-table>div:first-child,.report-title span,.line-table small{font-size:.8rem;line-height:1.65;color:var(--ui-secondary);margin:0;overflow-wrap:anywhere}
.setup{justify-items:center;text-align:center;padding:56px 22px;gap:14px}
.setup-picks{display:flex;flex-wrap:wrap;justify-content:center;gap:8px;margin-top:4px}
.permit,.line-controls,.line-controls label,.report-title,.throughput{display:flex;align-items:center;gap:15px;flex-wrap:wrap}
.line-controls .v-input,.permit>div:first-child{min-width:0;flex:1 1 240px}
.permit a{display:inline-block;color:var(--ui-link);font-size:.82rem;font-weight:540;margin-inline-start:8px}
.permit .v-input{min-width:0;flex:0 1 230px}
.line-controls label{gap:7px;font-size:.87rem;cursor:pointer}
.line-controls input{width:16px;height:16px;accent-color:var(--ui-accent)}
.report-title{justify-content:space-between;margin:4px 0 10px;font-size:.9rem}
.line-table{border-radius:12px;background:var(--ui-control);padding:3px 15px;overflow-x:auto}
.line-table>div{display:grid;grid-template-columns:.8fr 1.4fr 1fr .9fr 1fr;min-width:480px;gap:6px;font-size:.88rem;align-items:center;padding:10px 0;font-variant-numeric:tabular-nums}
.line-table>div+div{border-top:1px solid var(--panel-edge)}
.line-table b{color:var(--ui-link)}
.line-table small{display:block;font-weight:400}
.throughput{margin-top:10px;font-size:.9rem}
</style>
