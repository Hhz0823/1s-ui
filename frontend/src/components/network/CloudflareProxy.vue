<script setup lang="ts">
import { computed,onBeforeUnmount,ref,watch } from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute} from 'vue-router'
import {cfDomain,cfProblem,httpsPorts,proxyFile,type CFEntry,type ProxyType} from '@/utils/cloudflare'
import {copyText} from '@/utils/clipboard'
import {downloadBlob,fetchBackendObject} from '@/utils/backend'
import {compatibleCores,preferredCore,type QuickAddResponse,type QuickAddCreatedItem} from '@/utils/quickAddDraft'
import Data from '@/store/modules/data'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import EntryQr from '@/components/EntryQr.vue'

const props=defineProps<{entries:CFEntry[],xray:boolean,canCreate:boolean}>()
const emit=defineEmits<{created:[id:number],busy:[value:boolean]}>()
const route=useRoute()
const {t}=useI18n()
const tr=(k:string)=>t('networkCenter.'+k)
const choices=computed(()=>[
  ...props.entries.map(e=>({title:e.tag?e.tag+' · '+e.domain:tr(e.kind),value:String(e.id??e.kind)})),
  ...(props.canCreate?[{title:tr('newOrigin'),value:'new'}]:[]),
])
const selected=ref('panel')
const form=ref<CFEntry>({kind:'node',domain:'',listen_port:28080,port:443,path:'/ws',proxy:'nginx',transport:'ws',loopback:true,usable:true})
const fresh=computed(()=>selected.value==='new')
const advanced=ref(false)
const transportPaths={grpc:'Stream',ws:'/ws'}
const node=computed(()=>form.value.kind==='node')
const proto=ref('vless'),engine=ref('sing-box'),tunnel=ref('')
const cores=computed(()=>compatibleCores(proto.value,props.xray?['sing-box','xray']:['sing-box']))
const engines=computed(()=>cores.value.map(c=>c.value))
watch([proto,engines],()=>{engine.value=preferredCore(proto.value,Data().nodeCores,engines.value)??'sing-box'},{immediate:true})
const proxies:{value:ProxyType,title:string}[]=[{value:'nginx',title:'Nginx'},{value:'caddy',title:'Caddy'},{value:'tunnel',title:'Tunnel'}]
const label=computed(()=>form.value.proxy==='tunnel'?'config.yml':form.value.proxy==='caddy'?'Caddyfile':(cfDomain(form.value.domain)||'origin')+'.conf')
const problem=computed(()=>{
  const issue=cfProblem(form.value,tunnel.value)
  if(issue)return issue
  if(fresh.value&&!created.value&&props.entries.some(e=>cfDomain(e.domain)===cfDomain(form.value.domain)&&form.value.port===e.port))return 'duplicateOrigin'
  if(fresh.value&&!created.value&&props.entries.some(e=>form.value.listen_port===e.listen_port))return 'duplicatePort'
  return ''
})
const file=computed(()=>problem.value?'':proxyFile(form.value,tunnel.value))
const message=ref(''),error=ref(''),saving=ref(false),created=ref<QuickAddCreatedItem>()
const qr=ref(false)
watch(file,()=>{error.value='';message.value=''})
function loadEntry(){
  advanced.value=false
  transportPaths.grpc='Stream'
  transportPaths.ws='/ws'
  const item=props.entries.find(e=>String(e.id??e.kind)===selected.value)
  if(item) form.value={...item,proxy:item.proxy||'nginx'}
  else{
    const used=props.entries.map(e=>e.listen_port)
    let port=28080
    while(used.includes(port))port++
    form.value={kind:'node',domain:'',listen_port:port,port:443,path:'/ws',proxy:'nginx',transport:'ws',loopback:true,usable:true}
  }
  error.value=''
  message.value=''
}
watch(()=>route.query.entry,value=>{
  selected.value=choices.value.some(c=>c.value===value)?String(value):'panel'
},{immediate:true})
watch(selected,()=>{created.value=undefined;loadEntry()},{immediate:true})
function setProxy(key:ProxyType){
  form.value.proxy=key
  if(key==='tunnel')form.value.port=443
}
function setTransport(value:CFEntry['transport']){
  if(!value||form.value.transport===value)return
  if(form.value.transport)transportPaths[form.value.transport]=form.value.path
  form.value.transport=value
  form.value.path=transportPaths[value]
  if(value==='grpc'){
    if(form.value.proxy==='tunnel')setProxy('nginx')
    form.value.port=443
  }
}
onBeforeUnmount(()=>{if(saving.value)emit('busy',false)})
function download(){if(file.value)downloadBlob(new Blob([file.value],{type:'text/plain'}),label.value)}
async function copy(){
  try{await copyText(file.value);message.value=tr('copied')}
  catch{message.value=tr('copyManually')}
}
async function create(){
  if(saving.value||!props.canCreate||!fresh.value||!file.value||created.value)return
  const {port,domain,transport,proxy,path,listen_port}=form.value
  saving.value=true
  emit('busy',true)
  try{
    const result=await fetchBackendObject<QuickAddResponse>('api/inbounds/quick-add',{method:'POST',
      body:JSON.stringify({core_type:engine.value,protocol:proto.value,tag:'cf-'+proto.value+'-'+listen_port,count:1,port:listen_port,
        cloudflare:{domain:cfDomain(domain),port,transport,proxy,path}})})
    const item=result.created?.[0]
    if(!item)throw new Error(result.partial_error||tr('incompatible'))
    created.value=item
    if(result.partial_error)error.value=result.partial_error
    emit('created',item.id)
  }catch(e){error.value=String(e)}
  finally{saving.value=false;emit('busy',false)}
}
</script>

<template>
  <div class="cf-proxy">
    <section class="nc-card">
      <div><h2>{{tr('originSettings')}}</h2><p>{{tr('originHint')}}</p></div>
      <v-select v-model="selected" :menu-props="{transition:false}" :items="choices" :label="tr('publish')" :disabled="saving" hide-details/>
      <fieldset class="nc-options" :disabled="saving||!!created">
        <button v-for="p in proxies" :key="p.value" :aria-pressed="form.proxy===p.value" type="button" :disabled="p.value==='tunnel'&&(form.transport==='grpc'||!!form.id && form.port!==443)" @click="setProxy(p.value)">{{p.title}}</button>
      </fieldset>
      <div class="cf-fields" v-if="fresh">
        <v-select v-model="proto" :items="['vless','vmess','trojan'].map(value=>({value,title:value==='vless'?'VLESS':value==='vmess'?'VMess':'Trojan'}))" :label="tr('protocol')" hide-details :disabled="saving||!!created"/>
        <v-select v-model="engine" :items="cores" :label="t('nodeCore.core')" hide-details :disabled="cores.length<2||saving||!!created"/>
      </div>
      <v-text-field v-model.trim="form.domain" :readonly="!!form.id||!!created||saving" placeholder="panel.example.com" :label="tr('hostname')" dir="ltr" hide-details/>
      <div class="cf-fields">
        <v-text-field v-if="form.id||created" :model-value="String(form.port)" :label="tr('publicPort')" readonly hide-details/>
        <v-select v-else v-model="form.port" :label="tr('publicPort')" :items="httpsPorts" :disabled="form.transport==='grpc'||form.proxy==='tunnel'||saving" hide-details/>
        <v-text-field v-model.number="form.listen_port" :label="tr('originPort')" type="number" min="1024" max="65535" :readonly="!fresh||saving||!!created" hide-details/>
      </div>
      <AdvancedOptions v-if="node" v-model="advanced"
        :hint="tr('cfTransport')" :invalid="['serviceInvalid','pathInvalid','grpcPort'].includes(problem)">
        <div class="cf-fields">
          <v-text-field v-if="!fresh||created" :model-value="form.transport==='grpc'?'gRPC':'WebSocket'" :label="tr('transport')" readonly hide-details/>
          <v-select v-else :model-value="form.transport" :items="[{title:'WebSocket',value:'ws'},{title:'gRPC',value:'grpc'}]" :label="tr('transport')" :disabled="saving" hide-details @update:model-value="setTransport"/>
          <v-text-field v-model.trim="form.path" :label="form.transport==='grpc'?tr('serviceName'):tr('wsPath')" :readonly="!fresh||saving||!!created" dir="ltr" hide-details/>
        </div>
      </AdvancedOptions>
      <v-text-field v-if="form.proxy==='tunnel'" v-model.trim="tunnel" :label="tr('tunnelUUID')" :readonly="saving||!!created" dir="ltr" :hint="tr('noToken')" persistent-hint/>
      <p v-if="!form.loopback" class="nc-warning">{{tr('nonLocalBind')}}</p>
      <p v-if="problem && form.domain" class="nc-warning" role="alert">{{tr(problem)}}</p>
      <p v-if="fresh" class="nc-foot">{{tr('localOnly')}}</p>
      <v-btn v-if="fresh&&!created" color="primary" :disabled="!file" :loading="saving" prepend-icon="mdi-plus" @click="create">{{tr('createOrigin')}}</v-btn>
      <div v-if="created" class="nc-line"><span class="nc-good">{{tr('created')}} · {{created.tag}}</span><v-btn size="small" prepend-icon="mdi-qrcode" variant="tonal" @click="qr=true">{{t('topo.nodeQr')}}</v-btn></div>
      <router-link v-if="form.id||created" class="nc-link" :to="{path:'/network-center',query:{tab:'edge',entry:String(form.id??created?.id)}}"><v-icon icon="mdi-access-point-network" size="17"/> {{tr('goEdge')}} ↗</router-link>
      <p class="nc-warning" v-if="error" role="alert">{{error}}</p>
    </section>
    <div class="cf-output">
      <section class="nc-card steps">
        <h2>{{tr('route')}}</h2>
        <div class="flow">
          <span><v-icon icon="mdi-web" size="22"/>{{tr('browser')}}<small dir="ltr">TLS · {{form.port}}</small></span>
          <v-icon icon="mdi-chevron-right"/>
          <span><v-icon icon="mdi-cloud-outline" size="24" color="#ea8b22"/>Cloudflare<small>{{form.proxy==='tunnel'?'Tunnel':'Full (strict)'}}</small></span>
          <v-icon icon="mdi-chevron-right"/>
          <span><v-icon icon="mdi-server-outline" size="22"/>{{tr('origin')}}<small dir="ltr">{{form.transport==='grpc'?'h2c':form.tls?'HTTPS':'HTTP'}} · {{form.listen_port}}</small></span>
        </div>
        <p>{{tr(form.proxy==='tunnel'?'tunnelHint':'strictHint')}}</p>
        <p>{{tr(form.transport==='grpc'?'grpcHint':form.kind==='subscription'?'subHint':'socketHint')}}</p>
        <p v-if="form.proxy==='nginx'">{{tr('nginxHint')}}</p>
      </section>
      <section class="config">
        <header><b><v-icon icon="mdi-file-code-outline" size="18"/> {{label}}</b><div>
          <v-btn size="small" :disabled="!file" variant="text" prepend-icon="mdi-content-copy" @click="copy">{{tr('copyConfig')}}</v-btn>
          <v-btn size="small" :disabled="!file" variant="text" prepend-icon="mdi-download-outline" @click="download">{{tr('download')}}</v-btn>
        </div></header>
        <pre tabindex="0" dir="ltr" :aria-label="label">{{file||tr(problem)}}</pre>
        <footer role="status">{{message||({tunnel:'cloudflared tunnel ingress validate',nginx:'nginx -t',caddy:'caddy validate --config Caddyfile'})[form.proxy]}}</footer>
      </section>
    </div>
  </div>
  <EntryQr v-if="qr&&created" :items="[{link:created.link,entry:created.id,user:created.client_id,tag:created.tag}]" @close="qr=false"/>
</template>

<style scoped>
.cf-proxy{display:grid;grid-template-columns:minmax(330px,.87fr) minmax(0,1.35fr);gap:16px;align-items:start}
.cf-proxy .advanced-options{margin-top:0}
.cf-fields,.cf-output{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;min-width:0}
.cf-output{grid-template-columns:minmax(0,1fr);gap:16px}
.cf-proxy :deep(.v-input){flex:none;min-width:0}
.cf-proxy .nc-options{display:grid;padding:4px;grid-template-columns:repeat(3,1fr)}
.flow,.flow span,.config header,.config header b{display:flex;align-items:center}
.flow{min-width:0;overflow-wrap:anywhere;justify-content:space-around;gap:2px;background:var(--ui-control);border-radius:10px;padding:15px 8px}
.flow span{flex:1;flex-direction:column;gap:4px;color:var(--ui-label);font-weight:560;font-size:.86rem;min-width:0;text-align:center}
.flow .v-icon{color:var(--ui-link)}
.flow>.v-icon{font-size:17px;opacity:.6}
.flow small{font-size:.73rem;color:var(--ui-secondary);font-weight:490}
.config{background:#101d36;color:#ecf3ff;border-radius:var(--ui-radius-card);overflow:hidden;min-width:0}
.config header{justify-content:space-between;flex-wrap:wrap;padding:10px 14px 10px 20px;font-size:.85rem;gap:9px;border-bottom:1px solid #e4eeff28}
.config header b{gap:7px;min-width:0;max-width:100%;overflow-wrap:anywhere}
.config pre,.config footer{padding:16px 20px;font:12px/1.7 ui-monospace,SFMono-Regular,monospace;color:#bfd9ff;overflow:auto;white-space:pre;max-height:330px}
.config footer{border-top:1px solid #e4eeff28;color:#7de6ce;padding-block:10px;white-space:normal;overflow-wrap:anywhere}
@media(max-width:900px){.cf-proxy{grid-template-columns:minmax(0,1fr)}}
@media(max-width:430px){.cf-fields{gap:8px}.flow span{font-size:.72rem}.flow small{font-size:.64rem}.config header{padding-inline:10px}.config header .v-btn{padding-inline:8px}}
@media(max-width:365px){.cf-fields{grid-template-columns:minmax(0,1fr)}.flow .v-icon{font-size:14px}.flow{padding-inline:2px}}
</style>
