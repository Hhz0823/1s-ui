<script setup lang="ts">
import {computed,nextTick,onBeforeUnmount,onMounted,reactive,ref,watch} from 'vue'
import {onBeforeRouteLeave} from 'vue-router'
import {useI18n} from 'vue-i18n'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import {downloadBlob,fetchBackendObject} from '@/utils/backend'
import Data from '@/store/modules/data'
import {copyText} from '@/utils/clipboard'

type Entry={id:number,tag:string,engine:string,type:string,networks:string[]}
type Traffic={plain:number,framed:number,compressed:number,raw:number,padding:number,s2:number,zstd:number}
type Link={entry:number,tag:string,network:string,carrier:string,listen:string,compression:string,padding:number,padding_mode?:string,expires:number,expired:boolean,
  state:'running'|'stopped'|'paused',target_state:'online'|'offline'|'changing',bind:string,host?:string,client_port?:number,port:number,max_sessions:number,
  stats:{active:number,errors:number,drops:number,tx:Traffic,rx:Traffic,quic:number,tls:number,wss:number,probes:number,last_probe:number,last_data:number}}
type Inventory={sing_running?:boolean,xray_running?:boolean,revision:number,version:string,integrated:boolean,entries:Entry[],links:Link[],client?:unknown}
const props=defineProps<{refresh:number}>()
const emit=defineEmits<{busy:[value:boolean]}>()
const {locale}=useI18n()
const zh=computed(()=>locale.value.startsWith('zh'))
const word=(cn:string,en:string)=>zh.value?cn:en
const path='api/network-center/onecore'
const inventory=Data()
const bridges=computed(()=>[
  {entry:'Xray',exit:'sing-box',engine:'xray',items:inventory.outbounds.filter(o=>inventory.routing?.bridges?.includes(o.id))},
  {entry:'sing-box',exit:'Xray',engine:'sing-box',items:inventory.outbounds.filter(o=>o.type==='xray')},
])
const data=ref<Inventory>(),loading=ref(false),busy=ref(false),problem=ref(''),clientFile=ref(''),clientName=ref('')
const online=computed(()=>data.value?.links.filter(l=>l.state==='running')||[])
const setup=ref<HTMLElement>(),editing=ref<{entry:number,revision:number}>(),confirm=ref(false)
const stale=computed(()=>!!editing.value && editing.value.revision!==data.value?.revision)
const entries=computed(()=>data.value?.entries.filter(e=>editing.value?e.id===editing.value.entry:!data.value?.links.some(l=>l.entry===e.id))||[])
const defaults=()=>({entry:null as number|null,host:'',bind:'127.0.0.1',port:19443,client_port:19090,carrier:'tls',network:'tcp',compression:'off',padding:0,padding_mode:'bucket',max_sessions:64,expose:false})
const form=reactive(defaults())
const selected=computed(()=>entries.value.find(e=>e.id===form.entry))
const paired=ref<{entry:Entry,form:typeof form}>()
const diagram=computed(()=>paired.value||{entry:selected.value,form})
function savedFile(){
  feedback.value=''
  paired.value=undefined
  clientFile.value=''
  emit('busy',false)
}
const shared=computed(()=>form.bind!=='127.0.0.1')
const sessionLimitOK=computed(()=>Number.isInteger(form.max_sessions) && form.max_sessions>=1 && form.max_sessions<=512)
const canPair=computed(()=>!!selected.value && selected.value.networks.includes(form.network) && !stale.value && (!editing.value||confirm.value) &&
  sessionLimitOK.value && [form.port,form.client_port].every(p=>Number.isInteger(p)&&p>=1024&&p<=65535) &&
  (!shared.value || form.expose && !!form.host.trim()) && !clientFile.value && !busy.value)
const options=computed(()=>entries.value.map(e=>({title:e.tag+' · '+e.engine+' / '+e.type,value:e.id})))
const codecs=computed(()=>[
  {title:word('关闭 · 仅加密','Off · encrypt only'),value:'off'},{title:word('自动 · 按块选择','Automatic'),value:'auto'},
  {title:word('S2 · 低开销','S2 · low CPU'),value:'s2'},{title:'Zstandard',value:'zstd'}
])
const addresses=computed(()=>[{title:word('仅本机','Loopback')+' · 127.0.0.1',value:'127.0.0.1'},
 {title:word('所有 IPv4 接口','All IPv4 interfaces'),value:'0.0.0.0'},{title:word('所有接口 · IPv6 双栈依系统而定','All interfaces · IPv6 / dual stack'),value:'::'}])
watch(()=>form.bind,()=>form.expose=false)
watch(()=>form.entry,()=>{if(!editing.value)form.network=selected.value?.networks[0]||'tcp'})
async function replace(link:Link){
  if(busy.value||!data.value||clientFile.value)return
  editing.value={entry:link.entry,revision:data.value.revision}
  confirm.value=false
  Object.assign(form,defaults(),{entry:link.entry,host:link.host||'',bind:link.bind,port:link.port,client_port:link.client_port||19090,
    network:link.network,carrier:link.carrier,compression:link.compression,padding:link.padding,padding_mode:link.padding_mode||'bucket',max_sessions:link.max_sessions||64})
  await nextTick()
  setup.value?.scrollIntoView({block:'start'})
  setup.value?.focus({preventScroll:true})
}
function cancelEdit(){
  editing.value=undefined
  confirm.value=false
  Object.assign(form,defaults(),{entry:entries.value[0]?.id??null,network:entries.value[0]?.networks[0]||'tcp'})
}
const directions=['rx','tx'] as const
const clock=(v:number)=>v?new Date(v*1000).toLocaleString():word('暂无','None')
const carrierName=(s:string)=>s==='auto'?word('自动','Auto'):s==='tls'?'TLS 1.3':s.toUpperCase()
const targetState=(link:Link)=>({online:word('入站就绪','Entry ready'),offline:word('入站未启动','Entry offline'),changing:word('内核调整中','Updating')})[link.target_state]
const saving=(v:Traffic)=>v.plain?((1-v.framed/v.plain)*100).toFixed(1)+'%':'—'
const expirySoon=(l:Link)=>l.expires*1000-Date.now()<30*86400000
const bytes=(v:number)=>{
  const i=Math.min(4,Math.max(0,Math.floor(Math.log2(Math.max(v,1))/10)))
  return (v/1024**i).toFixed(i?1:0)+'\u00a0'+['B','KiB','MiB','GiB','TiB'][i]
}
function savings(l:Link){
  const {rx,tx}=l.stats,plain=rx.plain+tx.plain
  if(!plain)return '—'
  return ((1-(rx.framed+tx.framed)/plain)*100).toFixed(1)+'%'
}
const stateText=(v:Link['state'])=>({running:word('运行中','Running'),stopped:word('未启动','Stopped'),paused:word('已暂停','Paused')})[v]
const command=computed(()=>'./1s-link run -c '+clientName.value+' -stats 30s')
const probe=computed(()=>'./1s-link probe -c '+clientName.value)
const feedback=ref('')
async function copyCommand(value:string){
  try{await copyText(value);feedback.value=word('命令已复制','Command copied')}
  catch{feedback.value=word('请手动复制命令','Select the command and copy it manually')}
}
let timer:number,controller:AbortController|undefined
function update(next:Inventory){
  data.value=next
  if(!editing.value && !selected.value)form.entry=entries.value[0]?.id??null
}
async function read(silent=false){
  if(busy.value||loading.value||silent&&document.hidden)return
  loading.value=true
  controller=new AbortController()
  const {signal}=controller
  try{
    const report=await fetchBackendObject<Inventory>(path,{signal})
    if(!signal.aborted){update(report);if(!silent)problem.value=''}
  }catch(err){if(!signal.aborted)problem.value=err instanceof Error?err.message:String(err)}
  finally{loading.value=false}
}
function download(){
  if(clientFile.value)downloadBlob(new Blob([clientFile.value],{type:'application/json'}),clientName.value)
}
async function change(action:'create'|'replace'|'pause'|'resume'|'delete',id:number){
  if(!data.value||busy.value)return
  const issuing=action==='create'||action==='replace'
  if(issuing&&(!canPair.value || selected.value?.id!==id))return
  if(action==='replace'&&(!confirm.value||editing.value?.entry!==id||stale.value))return
  if(action==='delete'&&!window.confirm(word('移除配对后，原客户端证书会失效。确定继续吗？','Remove the pairing and invalidate this client?')))return
  if(action==='pause'&&!window.confirm(word('暂停会断开此配对的现有连接。确定继续吗？','Pause and disconnect active sessions for this link?')))return
  const chosen=selected.value
  const requested={...form}
  controller?.abort()
  busy.value=true;emit('busy',true);problem.value=''
  try{
    const body={action,revision:editing.value?.revision??data.value.revision,entry:id,...(issuing?{...form,confirm:confirm.value,host:shared.value?form.host.trim():'127.0.0.1'}:{})}
    const {client,...rest}=await fetchBackendObject<Inventory>(path,{method:'POST',body:JSON.stringify(body)})
    update(rest)
    if(action==='replace')cancelEdit()
    if(client&&chosen){
      paired.value={entry:chosen,form:requested}
      clientFile.value=JSON.stringify(client,null,2)
      clientName.value='1s-link-'+id+'-r'+rest.revision+'.json'
      download()
      form.expose=false
    }
    if(action==='delete' && paired.value?.entry.id===id)savedFile()
    await Data().loadData()
  }catch(err){problem.value=err instanceof Error?err.message:String(err)}
  finally{busy.value=false;emit('busy',!!clientFile.value)}
}
const leave=()=>!busy.value && (!clientFile.value || window.confirm(word('客户端配置只提供一次，确认已妥善保存？','Have you saved the one-time client file?')))
function unload(e:BeforeUnloadEvent){if(busy.value||clientFile.value){e.preventDefault();e.returnValue=true}}
onBeforeRouteLeave(leave)
onMounted(()=>{window.addEventListener('beforeunload',unload);void read();timer=window.setInterval(()=>void read(true),10000)})
watch(()=>props.refresh,()=>void read())
onBeforeUnmount(()=>{window.removeEventListener('beforeunload',unload);controller?.abort();clearInterval(timer);savedFile()})
</script>
<template>
  <section class="onecore">
    <v-alert v-if="problem" type="error" variant="tonal" closable @click:close="problem=''">{{problem}}</v-alert>
    <v-progress-linear v-if="loading&&!data" indeterminate/>
    <template v-if="data">
      <section class="nc-card core-info">
        <div class="core-heading">
          <div class="core-badge"><v-icon icon="mdi-layers-triple-outline" size="25"/></div>
          <div>
            <h2>1S-Core <small dir="ltr">{{data.version}}</small></h2>
            <p>{{data.integrated?word('sing-box 与 Xray 内置于同一进程','sing-box and Xray in one process'):word('使用外置 Xray','External Xray selected')}}</p>
          </div>
          <v-chip size="small" :color="online.length?'success':'primary'">{{online.length}} / {{data.links.length}} {{word('配对运行中','active links')}}</v-chip>
        </div>
        <nav v-if="data.integrated && inventory.routing?.shared" class="bridge-desk" :aria-label="word('跨内核路由','Cross-engine routes')">
          <div class="bridge-actions">
            <h3>{{word('跨内核路由','Cross-engine routes')}}</h3>
            <span v-for="(running,engine) in {'sing-box':data.sing_running,'Xray':data.xray_running}" :key="engine" :class="{running}">
              <i/>{{engine}} · {{running?word('运行中','Running'):word('未运行','Stopped')}}
            </span>
            <router-link to="/network-center?tab=cores">{{word('协议支持表','Protocol matrix')}} ↗</router-link>
          </div>
          <router-link v-for="b in bridges" :key="b.engine" class="handoff"
            :to="b.items.length ? {path:'/rules',query:{engine:b.engine,add:'1'}} : {path:'/outbounds',query:{create:b.engine==='sing-box'?'xray':'proxy'}}">
            <strong dir="ltr">{{b.entry}} <v-icon icon="mdi-arrow-right" size="18"/> {{b.exit}}</strong>
            <span v-if="b.items.length">{{b.items.length}} {{word('个已配置出站','configured exits')}} · {{word('添加分流','Add route')}}</span>
            <span v-else>{{word('添加','Add')}} {{b.exit}} {{word('出站','exit')}}</span>
            <v-icon icon="mdi-chevron-right" size="18"/>
          </router-link>
          <small v-if="!data.sing_running || !data.xray_running">{{word('请先启动两个内核再使用跨内核路由。','Start both engines before using these routes.')}}</small>
        </nav>
        <div v-if="diagram.entry" class="diagram-title">{{paired?word('刚刚签发','Issued now'):editing?word('换证预览','Replacement preview'):word('新配对预览','New pairing preview')}}</div>
        <div v-if="diagram.entry" class="core-diagram" :aria-label="word('收发路径','Transfer path')">
          <div><v-icon icon="mdi-laptop" size="21"/><strong>1S-Link</strong><small dir="ltr">127.0.0.1:{{diagram.form.client_port}}</small></div>
          <svg viewBox="0 0 110 44" preserveAspectRatio="none" aria-hidden="true">
            <path v-for="n in 5" :key="n" :d="'M0 '+(n*9-5)+' H20 C44 '+(n*9-5)+',60 '+(n*3+13)+',80 '+(n*3+13)+' H110'"/>
          </svg>
          <div><v-icon icon="mdi-shield-lock-outline" size="21"/><strong>{{carrierName(diagram.form.carrier)}}</strong><small>{{diagram.form.compression==='off'?word('仅加密','Encrypted'):diagram.form.compression.toUpperCase()}} · mTLS</small></div>
          <svg viewBox="0 0 110 44" preserveAspectRatio="none" aria-hidden="true" class="mirror">
            <path v-for="n in 5" :key="n" :d="'M0 '+(n*9-5)+' H20 C44 '+(n*9-5)+',60 '+(n*3+13)+',80 '+(n*3+13)+' H110'"/>
          </svg>
          <div><v-icon icon="mdi-server-outline" size="21"/><strong>{{diagram.entry?.tag||word('本机入站','Local entry')}}</strong><small>{{diagram.entry?.engine||'1S-Core'}} · {{diagram.form.network.toUpperCase()}}</small></div>
        </div>
      </section>
      <section v-if="clientFile" class="nc-card receipt" role="status">
        <h2>{{word('已配对，请保管客户端文件','Paired · keep the client file private')}}</h2>
        <p>{{word('文件含客户端私钥。只交给配对设备，离开页面后无法再次下载。遗失时请删除配对后重新创建。','This file contains a private key. Send only to the paired device. After leaving, a lost file requires a new pairing.')}}</p>
        <p>{{word('先验证对端证书与所选链路，再启动本机端口。自检不会访问业务入站。','Verify the peer before starting the local listener. Probing does not dial the application.')}}</p>
        <div class="command"><code dir="ltr">{{probe}}</code><v-btn variant="tonal" size="small" @click="copyCommand(probe)">{{word('复制自检命令','Copy probe')}}</v-btn></div>
        <div class="command"><code dir="ltr">{{command}}</code><v-btn variant="tonal" size="small" @click="copyCommand(command)">{{word('复制启动命令','Copy launch')}}</v-btn></div>
        <small v-if="feedback" aria-live="polite">{{feedback}}</small>
        <div class="core-actions">
          <v-btn color="primary" variant="outlined" prepend-icon="mdi-download" @click="download">{{word('重新下载','Download again')}}</v-btn>
          <v-btn color="primary" @click="savedFile">{{word('我已保存','Saved safely')}}</v-btn>
        </div>
      </section>
      <section v-if="data.links.length" class="nc-card">
        <div class="links-title">
          <h2>{{word('配对链路','Paired links')}}</h2>
          <small>{{word('按压缩帧计算节省率，不含外层网络开销','Savings on framed bytes, excluding network overhead')}}</small>
        </div>
        <article v-for="l in data.links" :key="l.entry" class="link-record">
          <div class="identity">
            <b>{{l.tag}}</b>
            <v-chip size="x-small" label :color="l.state==='running'?'success':'warning'">{{l.expired?word('证书已到期','Expired'):stateText(l.state)}}</v-chip>
            <small :class="l.target_state==='offline'?'nc-warning':''">{{targetState(l)}} · <span dir="ltr">{{l.listen}}</span></small>
            <small>{{carrierName(l.carrier)}} / {{l.network.toUpperCase()}} · {{l.compression}} · {{l.padding && l.padding_mode==='random'?'< ':''}}{{l.padding}} B</small>
          </div>
          <div class="measure"><small>{{word('原始收 / 发','Raw RX / TX')}}</small><b>{{bytes(l.stats.rx.plain)}} / {{bytes(l.stats.tx.plain)}}</b></div>
          <div class="measure"><small>{{word('节省','Saved')}}</small><b>{{savings(l)}}</b></div>
          <div class="measure"><small>{{word('连接 / 上限','Active / limit')}}</small><b>{{l.stats.active}} / {{l.max_sessions||64}}</b></div>
          <div class="core-actions">
            <v-btn v-if="!l.expired" size="small" color="primary" variant="tonal" :disabled="busy||!!editing||!!clientFile" @click="change(l.state==='running'?'pause':'resume',l.entry)">{{l.state==='running'?word('暂停','Pause'):word('启动','Start')}}</v-btn>
            <v-btn size="small" variant="outlined" :disabled="busy||!!editing||!!clientFile" @click="replace(l)">{{word('编辑并换证','Edit & rotate')}}</v-btn>
            <v-btn size="small" color="error" variant="text" :disabled="busy||!!editing||!!clientFile" @click="change('delete',l.entry)">{{word('移除','Remove')}}</v-btn>
          </div>
          <details class="transfer">
            <summary>
              <b>{{word('传输明细','Transfer details')}}</b>
              <span :class="l.stats.errors||l.stats.drops?'nc-warning':''">{{word('错误 / 丢弃','Errors / drops')}} {{l.stats.errors}} / {{l.stats.drops}}</span>
              <span :class="expirySoon(l)?'nc-warning':''">{{word('证书到期','Expires')}} {{new Date(l.expires*1000).toLocaleDateString()}}</span>
            </summary>
            <div class="directions">
              <div v-for="d in directions" :key="d">
                <div class="spread"><b>{{d==='rx'?word('接收','Received'):word('发送','Sent')}}</b><span>{{word('节省','Saved')}} {{saving(l.stats[d])}}</span></div>
                <small>{{word('原始 / 分帧','Plain / framed')}}　{{bytes(l.stats[d].plain)}} / {{bytes(l.stats[d].framed)}}</small>
                <div class="block-ratio" aria-hidden="true"><i :style="{flexGrow:l.stats[d].s2}"/><i :style="{flexGrow:l.stats[d].zstd}"/><i :style="{flexGrow:l.stats[d].raw}"/></div>
                <div class="codecs"><span>S2 {{l.stats[d].s2||0}}</span><span>Zstd {{l.stats[d].zstd||0}}</span><span>{{word('原样','Raw')}} {{l.stats[d].raw||0}}</span></div>
                <small>{{word('填充','Padding')}} {{bytes(l.stats[d].padding||0)}} · {{word('压缩块','Compressed blocks')}} {{l.stats[d].compressed||0}}</small>
              </div>
            </div>
            <div class="transfer-meta">
              <small>{{word('累计会话','Sessions')}}　QUIC {{l.stats.quic||0}} · TLS {{l.stats.tls||0}} · WSS {{l.stats.wss||0}}</small>
              <small>{{word('最近传输','Last transfer')}}　{{clock(l.stats.last_data)}}</small>
              <small>{{word('自检通过','Probes')}} {{l.stats.probes||0}} · {{clock(l.stats.last_probe)}}</small>
            </div>
            <p>{{word('按本次监听统计，色条显示两种压缩块和原样块的数量占比。客户端运行以下命令可单独验证配对。','Counts since listener start. Bars show the share of blocks by codec. Check pairing on the client.')}}</p>
            <code dir="ltr">./1s-link probe -c client.json</code>
          </details>
        </article>
      </section>
      <div v-if="!clientFile" class="pair-grid">
        <section class="nc-card setup" ref="setup" tabindex="-1">
          <div class="spread">
            <h2>{{editing?word('编辑配对并换证','Edit pairing and rotate keys'):word('新建配对','New pairing')}}</h2>
            <v-btn v-if="editing" size="small" variant="text" :disabled="busy" @click="cancelEdit">{{word('取消编辑','Cancel edit')}}</v-btn>
          </div>
          <p v-if="stale" class="nc-warning" role="alert">{{word('配置已更新，请取消编辑后重新选择配对。','Configuration changed. Cancel editing and select the link again.')}}</p>
          <div v-if="!entries.length">
            <p>{{word('没有未配对且兼容的本机入站。仅支持监听回环或通配地址、未启用跳端口与 IP 数量限制的普通入站。','No eligible local entry. Use a loopback or wildcard listener without port hopping or client IP limits.')}}</p>
            <v-btn class="mt-3" variant="outlined" to="/inbounds" prepend-icon="mdi-login">{{word('入站管理','Inbounds')}}</v-btn>
          </div>
          <template v-else>
            <div class="core-fields">
              <v-select v-model="form.entry" :readonly="!!editing" :items="options" :label="word('服务端入站','Server entry')" hide-details/>
              <v-select v-model="form.network" :items="selected?.networks??[]" :disabled="(selected?.networks.length??0)<2" :label="word('应用协议','Network')" hide-details/>
              <v-select v-model="form.bind" :items="addresses" :label="word('监听范围','Server bind')" hide-details/>
              <v-text-field v-model.number="form.port" type="number" min="1024" max="65535" :label="word('服务端端口','Server port')" hide-details/>
              <v-text-field v-if="shared" v-model.trim="form.host" class="span" :label="word('客户端连接的域名或 IP','Host reached by the client')" placeholder="example.org" autocomplete="off" hide-details/>
              <v-text-field v-model.number="form.client_port" type="number" min="1024" max="65535" :label="word('客户端本地端口','Client port')" hide-details/>
            </div>
            <AdvancedOptions :invalid="!sessionLimitOK" :hint="word('传输、压缩和并发限制','Transport, compression and session limits')">
              <div class="core-fields">
                <v-select v-model="form.carrier" :items="[{title:word('自动 · QUIC 优先','Auto · prefer QUIC'),value:'auto'},{title:'TLS 1.3 / TCP',value:'tls'},{title:'QUIC / UDP',value:'quic'},{title:'WebSocket / TLS',value:'wss'}]" :label="word('加密传输','Carrier')" hide-details/>
                <v-select v-model="form.compression" :items="codecs" :label="word('按块压缩','Compression')" hide-details/>
                <v-select v-model="form.padding" :items="[0,128,512,1024,4096]" :label="word('长度填充 · 字节','Padding · bytes')" hide-details/>
                <v-text-field v-model.number="form.max_sessions" type="number" min="1" max="512" :error-messages="sessionLimitOK?[]:[word('请输入 1 到 512 的整数。','Use a whole number from 1 to 512.')]" :label="word('并发上限 · 1–512','Session limit · 1–512')" hide-details="auto"/>
                <v-select v-if="form.padding" v-model="form.padding_mode" :label="word('填充方式','Padding mode')"
                  :items="[{value:'bucket',title:word('对齐到指定长度的整数倍','Align to a multiple')},{value:'random',title:word('随机增加小于上限的字节数','Random below the selected limit')}]" hide-details/>
              </div>
            </AdvancedOptions>
            <p v-if="form.carrier==='auto'" class="auto-note">{{word('同时占用同号 UDP 和 TCP 端口。新连接先试 QUIC，网络超时后改用双向 TLS，30 秒后再试 QUIC。不会重放已发送的数据。','Uses UDP and TCP on the same port. New sessions try QUIC, use mutual TLS if unreachable, then retry QUIC after 30 seconds. Sent data is not replayed.')}}</p>
            <v-checkbox v-if="shared" v-model="form.expose" color="warning" :label="word('允许此端口对外监听，只有配对证书才能接入','Allow external listening on this port for paired clients')" hide-details/>
            <p v-else>{{word('默认仅供本机试用。跨设备连接需要选择对外监听地址。','Loopback is for local testing. Select a network listener to connect another device.')}}</p>
            <v-checkbox v-if="editing" v-model="confirm" color="warning" :label="word('确认换证并断开当前连接。旧文件将失效，暂停状态会保留。','Disconnect current sessions and revoke the old file. Paused links remain paused.')" hide-details/>
            <v-btn color="primary" :prepend-icon="editing?'mdi-key-change':'mdi-link-variant-plus'" :disabled="!canPair" :loading="busy" @click="change(editing?'replace':'create',selected!.id)">{{editing?word('换证并下载新配置','Rotate and download'):word('创建并下载客户端配置','Create and download client file')}}</v-btn>
          </template>
        </section>
        <aside class="nc-card">
          <h2>{{word('选择适合的数据','When to compress')}}</h2>
          <p>{{word('日志和重复文本收益更高。视频、压缩包、已加密流量通常收益很低。自动模式会跳过压不小的数据块，传输始终加密。','Logs and repetitive text compress well. Video, archives and encrypted tunnels often do not. Auto can skip compression while keeping the connection encrypted.')}}</p>
          <p>{{word('请在原始数据加密前压缩。敏感内容与外部输入混合时，建议保持关闭。长度填充会增加字节数，不能消除所有长度泄露。','Compress before application encryption. Keep compression off when secrets mix with untrusted data. Padding adds bytes and does not remove all length leakage.')}}</p>
          <h3>{{word('在本机测一遍','Run a local check')}}</h3>
          <code dir="ltr">./1s-link bench -sample alternating -mbps 10 -source-mbps 100</code>
          <p>{{word('将 sample.log 换成你自己的文件。试压只读取开头 4 MiB，不上传文件。','Replace sample.log with a local file. Only the first 4 MiB are sampled. Nothing is uploaded.')}}</p>
          <code dir="ltr">./1s-link estimate -file sample.log -mbps 10</code>
          <p>{{word('10 Mbps 下行需要约 10∶1 的实际压缩比才能接近 100 Mbps 原始吞吐。压缩占用 CPU，可靠流传递 UDP 时丢包可能增加延迟。','A 10 Mbps link needs roughly 10:1 compression to approach 100 Mbps of useful data. Compression costs CPU. Loss can delay UDP over reliable streams.')}}</p>
          <h3>{{word('连接方式','Connecting')}}</h3>
          <p>{{word('在配对设备启动 1S-Link，再把应用端的目标改为本机端口。原入站认证仍需保留。入站看到的是本机地址。普通 HTTP 反向代理不能直接终止这层双向 TLS。','Run 1S-Link on the peer and point the app to the local port. Preserve the original authentication. The entry sees a loopback source. An HTTP proxy cannot terminate the paired TLS session.')}}</p>
        </aside>
      </div>
    </template>
  </section>
</template>
<style scoped>
.onecore{display:grid;grid-template-columns:minmax(0,1fr);gap:16px;container-type:inline-size}
.core-info{background:linear-gradient(117deg,rgba(var(--v-theme-primary),.05),transparent 67%),var(--ui-surface)!important}
.core-heading,.links-title,.identity,.core-actions{display:flex;align-items:center;gap:8px 12px;flex-wrap:wrap;min-width:0}
.core-badge{display:grid;place-items:center;width:46px;height:46px;border-radius:14px;background:var(--ui-action);color:var(--ui-on-action)}
.bridge-desk {display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px 12px}
.bridge-actions,.handoff,.bridge-actions span,.handoff strong {display:flex;align-items:center}
.bridge-actions,.bridge-desk>small {grid-column:1/-1}
.bridge-actions {gap:7px 16px;flex-wrap:wrap}
.bridge-actions span,.bridge-actions a,.handoff span {color:var(--ui-secondary);font-size:.8rem;gap:6px}
.bridge-actions a,.handoff span {color:var(--ui-link)}
.bridge-actions a {margin-inline-start:auto}
.bridge-actions i {width:7px;height:7px;border-radius:50%;background:#c28735}
.bridge-actions .running i {background:#0cba8d}
.handoff {position:relative;flex-wrap:wrap;gap:6px 15px;justify-content:space-between;padding:15px 36px 15px 15px;text-decoration:none;color:inherit;border-radius:12px;border:1px solid var(--ui-separator);background:var(--ui-surface)}
.handoff strong {font-size:.94rem;gap:10px;letter-spacing:-.01em}
.handoff .v-icon {color:var(--ui-link)}
.handoff>.v-icon {position:absolute;inset-inline-end:11px}
.handoff:hover {border-color:var(--ui-link)}
@container(max-width:660px){.bridge-desk{grid-template-columns:minmax(0,1fr)}.bridge-actions h3{width:100%}.bridge-actions{gap:6px 10px}.handoff {padding-block:11px}}
.core-heading h2{font-size:1.25rem;letter-spacing:-.015em}
.core-heading .v-chip,.links-title small{margin-inline-start:auto}
.onecore small{font-size:.78rem;font-weight:450;color:var(--ui-secondary)}
.diagram-title{display:flex;align-items:center;gap:12px;color:var(--ui-secondary);font-weight:550;font-size:.78rem}
.diagram-title:after{content:"";height:1px;flex:1;background:var(--ui-separator)}
.command{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.command code{flex:1 1 280px;min-width:0}
.core-diagram{display:grid;grid-template-columns:minmax(0,1fr) 15% minmax(0,1fr) 15% minmax(0,1fr);align-items:center;padding-block:8px}
.core-diagram>div{display:grid;justify-items:center;gap:4px;text-align:center;min-width:0;overflow-wrap:anywhere}
.core-diagram .v-icon{color:var(--ui-link)}
.core-diagram strong{font-size:.95rem;font-weight:620}
.core-diagram svg{width:100%;height:44px;stroke:var(--ui-accent);stroke-width:1.1;fill:none;opacity:.55}
.mirror{transform:scaleX(-1)}
.pair-grid{display:grid;align-items:start;gap:16px;grid-template-columns:minmax(0,1.5fr) minmax(0,1fr)}
.core-fields{display:grid;gap:14px;grid-template-columns:repeat(2,minmax(0,1fr))}
.core-fields .span,.identity small{grid-column:1/-1;flex-basis:100%}
.onecore code{display:block;overflow-wrap:anywhere;padding:11px 13px;background:var(--ui-control);border-radius:9px;font-size:.84rem}
.onecore h3{font-size:.92rem;font-weight:600}
.link-record{display:grid;align-items:center;gap:16px;grid-template-columns:minmax(0,1.45fr) minmax(0,1fr) minmax(0,.55fr) minmax(0,1fr) auto;overflow-wrap:anywhere;padding-top:14px;border-top:1px solid var(--ui-separator)}
.measure{display:grid;gap:4px;font-size:.91rem}
.identity{gap:3px 8px;font-size:.93rem}
.setup{scroll-margin-block-start:86px}
.spread,.transfer-meta,.codecs{display:flex;align-items:center;flex-wrap:wrap;gap:6px 16px;justify-content:space-between}
.auto-note{border-inline-start:3px solid var(--ui-accent);padding-inline-start:12px}
.transfer{grid-column:1/-1;min-width:0;font-size:.84rem}
.transfer summary{cursor:pointer;color:var(--ui-link);line-height:1.9;padding:3px 0}
.transfer summary span{display:inline-block;color:var(--ui-secondary);margin-inline-start:18px;font-size:.78rem}
.directions{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px;margin-block:12px}
.directions>div{display:grid;gap:8px;background:var(--ui-control);border-radius:12px;padding:14px}
.directions .spread span{font-size:.82rem}
.block-ratio{display:flex;background:var(--ui-separator);height:7px;border-radius:7px;overflow:hidden}
.transfer{--s2:#4879ed;--zs:#129b89;--raw:#94a2ba}
.block-ratio i,.codecs span:before{background:var(--s2)}
.block-ratio i:nth-child(2),.codecs span:nth-child(2):before{background:var(--zs)}
.block-ratio i:nth-child(3),.codecs span:nth-child(3):before{background:var(--raw)}
.codecs{font-size:.78rem;justify-content:flex-start}
.codecs span:before{content:"";display:inline-block;width:8px;height:8px;border-radius:50%;margin-inline-end:6px}
.transfer-meta{margin-block:10px}
.transfer code{margin-top:8px}
.receipt{border-inline-start:3px solid rgb(var(--v-theme-success))!important}
@container(max-width:974px){.pair-grid{grid-template-columns:minmax(0,1fr)}.link-record{grid-template-columns:repeat(3,minmax(0,1fr))}.identity,.core-actions{grid-column:1/-1}.links-title small{margin:0}}
@container(max-width:610px){.directions{grid-template-columns:minmax(0,1fr)}.transfer summary span{display:block;margin-inline-start:0}.link-record{grid-template-columns:repeat(2,minmax(0,1fr));gap:12px}.identity+.measure{grid-column:1/-1;display:flex;flex-wrap:wrap;justify-content:space-between;align-items:center}.core-fields{grid-template-columns:minmax(0,1fr)}.core-diagram{grid-template-columns:minmax(0,1fr) 7% minmax(0,1fr) 7% minmax(0,1fr)}.core-heading .v-chip{margin-inline-start:0}.core-diagram small{font-size:.7rem}.core-diagram svg{height:24px}.core-diagram strong{font-size:.84rem}}
</style>
