<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useIntervalFn, useNow } from '@vueuse/core'
import { CalendarClock, Eye, EyeOff, Wallet } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Icons } from '@/components/ui/icons'
import PanelSearch from '@/components/PanelSearch.vue'
import RegionFlag from '@/components/RegionFlag.vue'
import { billingCycles, cycleKey, regionName } from '@/utils/monitor'
import ServerIPs from './ServerIPs.vue'
import { desk, message, website, serverIPs, type LocalServer, type LocalFleet } from './native'

const servers = defineModel<LocalServer[]>({required:true})
defineProps<{controller:string}>()
const fleet=shallowRef<LocalFleet>()
const extras=ref('')
async function readIPs(){
  const current=servers.value
  try{
    const state=await desk().Fleet('status','')
    if(servers.value===current)fleet.value=state
  }catch{if(servers.value===current)fleet.value=undefined}
}
watch(servers,()=>{fleet.value=undefined;void readIPs()},{immediate:true})
useIntervalFn(()=>{if(!document.hidden)void readIPs()},30000)
const emit = defineEmits<{monitor:[],ssh:[server?:LocalServer]}>()
const {t} = useI18n()
const query = ref(''), provider = ref(''), dueOnly = ref(false), reveal = ref(false)
const notice = ref(''), error = ref(''), busy = ref(false)
const editing = ref(false), original = ref<LocalServer>()
const empty:LocalServer = {id:0,provider:'',service_id:'',name:'',ip:'',region:'',plan:'',price:0,currency:'CNY',cycle:30,expires:'',website:''}
const serverForm=(s:LocalServer)=>({...s,group:s.group||'',tags:s.tags||'',remark:s.remark||'',traffic_reset_day:s.traffic_reset_day||1,traffic_limit_type:s.traffic_limit_type||'sum'})
const form=ref(serverForm(empty))
const gib=1024**3
const quota=computed({
  get:()=>form.value.traffic_limit?form.value.traffic_limit/gib:'',
  set:(value:number|string)=>{form.value.traffic_limit=Math.round(Number(value)*gib)},
})
const now = useNow({interval:5000})
const providers = computed(()=>[...new Set(servers.value.map(s=>s.provider))].sort())
const cycle = (days:number) => days===30?'月付':days===365?'年付':t('monitor.cycle.' + cycleKey(days))
const amount = (currency:string,value:number) => (currency==='CNY'?'¥':currency==='USD'?'$':currency+' ')+value.toFixed(2)
const totals = computed(()=>[30,365].map(period=>{
  const costs = new Map<string,number>()
  for (const s of servers.value) if (s.cycle===period&&s.price>0) costs.set(s.currency,(costs.get(s.currency)??0)+Math.round(s.price*100))
  return {period,sums:[...costs].sort(([a],[b])=>a.localeCompare(b)).map(([code,cents])=>amount(code,cents/100))}
}))
const sorted = computed(()=>{
  // Provider dates are calendar dates, with no time zone or assumed billing hour.
  const d=now.value
  const today=Date.UTC(d.getFullYear(),d.getMonth(),d.getDate())
  return servers.value.map(s=>{
    const ips=serverIPs(s,fleet.value,Math.floor(d.getTime()/1000))
    return {s,ips,days:s.expires?(Date.parse(s.expires)-today)/86400000:Infinity}
  })
    .sort((a,b)=>a.days-b.days || a.s.id-b.s.id)
})
const addressCount=computed(()=>sorted.value.reduce((n,r)=>n+r.ips.length,0))
const upcoming = computed(()=>sorted.value.filter(row=>row.days<=30))
const visible = computed(()=>{
  const text=query.value.trim().toLowerCase()
  return (dueOnly.value?upcoming.value:sorted.value).filter(({s,ips})=>
    (!provider.value||s.provider===provider.value) &&
    (!text||[s.provider,s.name,s.service_id,...ips,s.plan,s.group,s.tags,s.remark,s.region,regionName(s.region,'zhHans')].some(v=>v?.toLowerCase().includes(text))))
})
async function refresh(){
  if (busy.value) return
  busy.value=true
  try{
    servers.value=await desk().LocalServers()
    if (!providers.value.includes(provider.value))provider.value=''
    notice.value='已重新读取本地清单'
  }catch(e){notice.value=message(e)}
  finally{busy.value=false}
}
function reset(){
  query.value=''
  provider.value=''
  dueOnly.value=false
}
function edit(s?:LocalServer){
  original.value=s
  form.value=serverForm(s??empty)
  extras.value=s?.extra_ips?.join('\n')||''
  error.value=''
  editing.value=true
}
async function save(remove=false){
  if(busy.value)return
  busy.value=true
  error.value=''
  try{
    const before=original.value
    if(remove&&(!before||!await desk().Confirm('从本机移除「'+before.name+'」？将删除本机监控历史并解除 SSH 和 Agent 授权，不会取消服务商的订单。')))return
    const extra_ips=extras.value.split(/[\s,，;；、]+/).filter(Boolean)
    const next={...form.value,traffic_reset_day:Number(form.value.traffic_reset_day||0),extra_ips,region:form.value.region.toUpperCase(),currency:form.value.currency.toUpperCase(),price:Number(form.value.price)}
    if(!remove&&before&&(before.provider!==next.provider||before.ip!==next.ip||before.service_id!==next.service_id)
      &&!await desk().Confirm('修改服务商、实例编号或主 IP 会清除该实例的监控历史并解除 SSH 和 Agent 授权，是否继续？'))return
    servers.value=await desk().ChangeLocalServer(remove?'remove':before?'edit':'add',before??empty,remove?empty:next)
    if(!before||(provider.value&&!providers.value.includes(provider.value)))reset()
    editing.value=false
    notice.value=remove?'已从本机移除':'已保存到本机'
  }catch(e){error.value=message(e)}
  finally{busy.value=false}
}
async function visit(url:string){
  try{await website(url)}catch(e){notice.value=message(e)}
}
</script>

<template>
  <section class="inventory">
    <header class="topline">
      <div><h1>本地服务器</h1><p>{{controller}} · {{servers.length}} 台 · {{addressCount}} 个 IP · 账期仅存本机</p></div>
      <div class="top-tools">
        <Button variant="outline" @click="emit('monitor')"><Icons.Activity/>查看监控</Button>
        <Button variant="outline" @click="emit('ssh')"><Icons.Plus/>SSH 添加</Button>
        <Button :disabled="busy" @click="edit()"><Icons.Plus/>添加服务器</Button>
      </div>
    </header>
    <div class="summary">
      <Card><span>服务器<Icons.Server/></span><strong>{{servers.length}}<small>{{providers.length}} 家服务商</small></strong></Card>
      <Card><span>到期提醒<CalendarClock/></span><strong>{{upcoming.length}}<small>{{upcoming[0]?.days<0?'含已到期':'未来 30 天'}}</small></strong></Card>
      <Card v-for="item in totals" :key="item.period">
        <span>{{cycle(item.period)}}合计<Wallet/></span>
        <strong v-if="item.sums.length"><bdi v-for="sum in item.sums" :key="sum">{{sum}}</bdi></strong>
        <strong v-else>—</strong>
      </Card>
    </div>
    <div class="filters">
      <div class="switches" role="group" aria-label="到期筛选">
        <button type="button" :aria-pressed="!dueOnly" @click="dueOnly=false">全部 <b>{{servers.length}}</b></button>
        <button type="button" :aria-pressed="dueOnly" @click="dueOnly=true">到期提醒 <b>{{upcoming.length}}</b></button>
      </div>
      <div class="sort-order">
        <select v-model="provider" aria-label="筛选服务商">
          <option value="">全部服务商</option><option v-for="name in providers" :key="name" :value="name">{{name}}</option>
        </select>
        <Icons.ChevronDown :size="15" aria-hidden="true"/>
      </div>
      <PanelSearch v-model="query" class="search" label="搜索实例、IP 或套餐"/>
      <Button variant="outline" size="icon" aria-label="重新读取本地清单" title="重新读取本地清单" :disabled="busy" @click="refresh"><Icons.RefreshCw/></Button>
      <Button variant="outline" size="icon" :title="reveal?'隐藏 IP':'显示完整 IP'" :aria-label="reveal?'隐藏 IP':'显示完整 IP'" @click="reveal=!reveal">
        <EyeOff v-if="reveal"/><Eye v-else/>
      </Button>
    </div>
    <Card class="ledger">
      <table aria-label="本地服务器清单">
        <thead><tr><th>实例 / 套餐</th><th class="vendor">服务商</th><th class="address">IP 地址</th><th class="cost">续费价</th><th class="date" aria-sort="ascending">到期日 ↑</th><th class="actions">操作</th></tr></thead>
        <tbody><tr v-for="{s,ips,days} in visible" :key="s.id">
          <td>
            <button type="button" :disabled="busy" class="instance" :title="s.name+' · '+s.service_id" @click="edit(s)">
              <RegionFlag :region="s.region"/><bdi>{{s.name}}</bdi>
            </button>
            <small :title="s.plan"><span class="inline-provider">{{s.provider}} · </span>{{s.plan||s.service_id||'—'}}</small>
          </td>
          <td class="vendor"><bdi>{{s.provider}}</bdi><small>{{s.service_id}}</small></td>
          <td><ServerIPs :server="s" :ips="ips" :reveal="reveal" compact/></td>
          <td v-if="s.provider==='SSH'&&s.cycle===-1&&s.price===0" class="muted">未设置</td>
          <td v-else><bdi>{{s.price===-1?'免费':amount(s.currency,s.price)}}</bdi><small>{{cycle(s.cycle)}}</small></td>
          <td><bdi>{{s.expires||'—'}}</bdi>
            <small v-if="s.expires" :class="{late:days<0,soon:days>=0&&days<=7}">{{days<0?'已过期':days===0?'今天到期':'还有 '+days+' 天'}}</small>
          </td>
          <td><div class="row-actions">
            <Button v-if="s.website" variant="ghost" size="sm" :title="'打开 '+s.provider+' 管理页'" @click="visit(s.website)">管理<Icons.ArrowUpRight/></Button>
            <Button variant="ghost" size="icon-sm" :disabled="busy" :aria-label="'编辑 '+s.name" title="编辑服务器" @click="edit(s)"><Icons.Pencil/></Button>
          </div></td>
        </tr></tbody>
      </table>
      <p v-if="!visible.length" class="empty">
        {{servers.length?'没有匹配的服务器':'尚未添加服务器'}}
        <Button v-if="servers.length" variant="link" @click="reset">清除筛选</Button>
        <Button v-else variant="link" @click="edit()">添加第一台</Button>
      </p>
    </Card>
    <p class="note">点击 IP 可复制完整地址。「管理」打开服务商详情页。续费和到期日以服务商为准，不会自动扣款。</p>
    <v-dialog v-model="editing" max-width="600" :persistent="busy" scrollable aria-labelledby="server-title">
      <v-card v-if="editing" tag="form" class="server-form" @submit.prevent="save()">
        <v-card-title id="server-title">{{original?'编辑本地服务器':'添加本地服务器'}}</v-card-title>
        <v-card-text>
          <label>实例名称<Input v-model.trim="form.name" required maxlength="100" autocomplete="off"/></label>
          <label>主 IP 地址<Input v-model.trim="form.ip" required maxlength="45" placeholder="IPv4 或 IPv6" spellcheck="false"/></label>
          <label class="full">附加 IP（选填）
            <textarea v-model="extras" rows="2" maxlength="12288" spellcheck="false" autocomplete="off" placeholder="IPv4 或 IPv6，用空格、逗号或换行分隔"/>
            <small>附加地址用于显示和搜索。SSH 和直连探测仍使用主 IP。</small>
          </label>
          <label>服务商<Input v-model.trim="form.provider" required maxlength="100"/></label>
          <label>实例编号<Input v-model.trim="form.service_id" maxlength="128"/></label>
          <label>套餐<Input v-model.trim="form.plan" maxlength="256"/></label>
          <label>地区代码<Input v-model.trim="form.region" placeholder="例如 US" maxlength="2"/></label>
          <label>到期日<Input v-model="form.expires" type="date"/></label>
          <label>计费周期<select v-model="form.cycle"><option v-for="period in billingCycles" :value="period" :key="period">{{cycle(period)}}</option></select></label>
          <label>续费金额<Input v-model.number="form.price" type="number" min="-1" title="-1 表示免费" step="0.01" required/></label>
          <label>币种<Input v-model.trim="form.currency" placeholder="CNY 或 USD" maxlength="3" required/></label>
          <label class="full">服务商管理页<Input v-model.trim="form.website" type="url" placeholder="HTTPS 详情页，不要填写带密码或密钥的链接" autocomplete="off" maxlength="2048"/></label>
          <details class="full">
            <summary>分组、标签与周期流量</summary>
            <div class="metadata">
              <label>分组<Input v-model.trim="form.group" :placeholder="form.provider||'默认按服务商分组'" maxlength="100"/></label>
              <label>标签<Input v-model.trim="form.tags" maxlength="256" placeholder="多个标签用逗号分隔"/></label>
              <label class="full">备注<Input v-model.trim="form.remark" maxlength="256"/></label>
              <label>流量限额（GiB）<Input v-model.number="quota" placeholder="不限" type="number" min="0" max="8388607" step="any"/></label>
              <label>统计方式<select v-model="form.traffic_limit_type">
                <option v-for="kind in ['sum','max','min','up','down']" :key="kind" :value="kind">{{t('monitor.limit.'+kind)}}</option>
              </select></label>
              <label>每月重置日<Input v-model.number="form.traffic_reset_day" type="number" min="1" max="31" step="1" placeholder="1"/></label>
              <small>本机按当地时间统计，短月按月底重置。仅记录连续采样的流量增量。</small>
            </div>
          </details>
          <v-alert v-if="error" density="compact" variant="tonal" type="error" class="full">{{error}}</v-alert>
        </v-card-text>
        <v-card-actions>
          <Button v-if="original" variant="ghost" class="cn:text-destructive" :disabled="busy" @click="save(true)">从本机移除</Button>
          <Button v-if="original" variant="outline" :disabled="busy||JSON.stringify(form)!==JSON.stringify(serverForm(original))||extras!==(original.extra_ips||[]).join('\n')" @click="editing=false;emit('ssh',original)">SSH 接入</Button>
          <v-spacer/><Button variant="outline" :disabled="busy" @click="editing=false">取消</Button>
          <Button type="submit" :disabled="busy">保存</Button>
        </v-card-actions>
      </v-card>
    </v-dialog>
    <v-snackbar :model-value="!!notice" :timeout="2000" @update:model-value="!$event&&(notice='')">{{notice}}</v-snackbar>
  </section>
</template>

<style scoped>
.summary{display:grid;grid-template-columns:1fr 1fr 1.25fr 1.25fr;gap:13px}
.summary>[data-slot]{gap:7px;padding:15px 17px;min-width:0;box-shadow:var(--ui-shadow)}
.summary span,.filters,.instance,.row-actions{display:flex;align-items:center;gap:8px}
.summary span{font-size:.8rem;color:var(--ui-secondary);justify-content:space-between}
.summary span svg{width:16px;height:16px}
.summary strong{display:flex;gap:4px 10px;flex-wrap:wrap;align-items:baseline;font-size:1.4rem;letter-spacing:-.025em;font-weight:590;line-height:1.3;overflow-wrap:anywhere}
.summary small,.summary bdi+bdi{color:var(--ui-secondary);font-weight:500;letter-spacing:0;font-size:.8rem}
.filters{flex-wrap:wrap}
.filters .sort-order{margin-inline-start:auto}
.sort-order select{max-width:155px;text-overflow:ellipsis}
.search{flex:1 1 175px;max-width:258px}
.ledger{display:block;min-width:0;overflow-x:auto;padding:0;box-shadow:var(--ui-shadow)}
table{width:100%;min-width:640px;table-layout:fixed;border-collapse:collapse;text-align:left}
th,td{padding:10px 12px;line-height:1.4;font-size:.845rem;font-weight:500}
th{background:var(--ui-control);color:var(--ui-secondary);font-size:.775rem}
th:first-child,td:first-child{padding-left:17px}
td{border-top:1px solid var(--ui-separator);padding-block:7px}
tr:hover td{background:rgba(var(--v-theme-on-surface),.023)}
.vendor{width:16%}
.address{width:169px}
.cost{width:115px}
.date{width:122px}
.actions{width:127px;text-align:right;padding-right:21px}
.row-actions{justify-content:flex-end;gap:0}
td small,td bdi{display:block;overflow:hidden;white-space:nowrap;text-overflow:ellipsis}
td small,.note{font-size:.75rem;color:var(--ui-secondary);font-weight:400;margin-top:3px}
td small.late{color:rgb(var(--v-theme-error))}
td small.soon{color:var(--ui-link)}
.instance{max-width:100%;line-height:1.4;font-weight:615}
.instance :deep(img){flex:none}
.instance:hover{color:var(--ui-link)}
.inline-provider{display:none}
.note{margin:0}
.server-form summary{cursor:pointer;color:var(--ui-link);font-size:.86rem}
.server-form .metadata{margin-top:14px;align-items:center}
.server-form .metadata,.server-form .v-card-text{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px}
.server-form label{display:grid;gap:6px;min-width:0;font-size:.85rem}
.server-form textarea{padding:7px 10px;min-height:50px;max-height:150px;resize:vertical;background:var(--ui-surface);color:var(--ui-label);border:1px solid var(--ui-separator);border-radius:var(--ui-radius-control)}
.server-form textarea:focus-visible{outline:2px solid var(--ui-link)}
.server-form label small{color:var(--ui-secondary);font-size:.76rem}
.server-form select{appearance:auto;padding-inline:10px;background:var(--ui-surface);color:var(--ui-label);height:36px;border:1px solid var(--ui-separator);border-radius:var(--ui-radius-control)}
.server-form .full{grid-column:1/-1}
@media(max-width:1160px){
  .vendor{display:none}
  .inline-provider{display:inline}
  th,td{padding-inline:7px}
  .address{width:152px}
  .cost{width:94px}
  .date{width:103px}
  .actions{width:114px}
  .filters .search{flex-basis:155px}
  .summary{gap:9px}
  .summary>[data-slot]{padding:12px}
  .summary strong{font-size:1.16rem;gap:3px 7px}
  .summary bdi+bdi,.summary small{font-size:.74rem}
}
@media(max-height:670px){
  .server-form .v-card-text{gap:8px 14px;padding-block:12px}
  .server-form label{gap:3px}
  .server-form input,.server-form select{height:32px}
}
</style>
