<template>
<section class="network-desk" aria-labelledby="network-heading">
 <DeleteConfirm v-model="removal.visible" :title="$t('sdwan.remove')" :message="$t('panelUX.removeHint')" :target="removal.name" :loading="busy==='remove-'+removal.id" @confirm="removeMember"/>
 <header class="desk-header" :class="{'desk-header--single':section==='domains'}"><div><h1 id="network-heading">{{ $t(section==='domains'?'dnsSteer.title':section==='landings'?'dnsSteer.gateway':'net.'+section) }}</h1><p>{{ $t(section==='domains'?'dnsSteer.hint':'net.'+section+'Hint') }}</p></div><div class="page-actions"><v-btn v-if="section==='overview'" to="/inbounds?create=quick" color="primary" variant="flat" prepend-icon="mdi-plus">{{ $t('pages.quickAddNode') }}</v-btn><v-btn v-if="section==='landings'" to="/outbounds" variant="tonal" prepend-icon="mdi-map-marker-outline">{{ $t('net.exits') }}</v-btn>
  <v-btn v-if="section==='landings'" to="/inbounds" variant="text" prepend-icon="mdi-access-point-network">{{ $t('net.entries') }}</v-btn>
  <v-btn v-if="section==='diagnostics'" variant="tonal" prepend-icon="mdi-speedometer" :loading="busy==='test'" :disabled="!state?.active || !!busy || !state.can_control" @click="runTest">{{ $t('sdwan.testNow') }}</v-btn>
  <v-btn variant="text" icon="mdi-refresh" :aria-label="$t('actions.update')" :title="$t('actions.update')" :loading="loading" @click="load(true)"/></div></header>

 <v-alert v-if="loadError" type="warning" variant="tonal" class="mb-3" role="status">{{ $t('net.loadError') }} · {{ loadError }}</v-alert>
 <v-progress-linear v-if="loading && !state" indeterminate :aria-label="$t('actions.update')"/>
 <template v-if="state">
  <v-alert v-for="(warning,i) in warnings" :key="i" type="warning" variant="tonal" density="compact" class="mb-2">{{ warning }}</v-alert>
  <div v-if="!state.can_control" class="role-note"><v-icon icon="mdi-information-outline" size="18"/><span>{{ $t('sdwan.controllerRequired') }}</span><router-link to="/settings?tab=t0">{{ $t('pages.settings') }}</router-link></div>
  <SdwanDomainDNS v-if="['overview','domains'].includes(section) && state.can_control && state.domain_dns" :summary="section==='overview'" :unconfirmed="!!loadError" :snapshot="state.domain_dns" :can-control="state.can_control" :nodes="state.nodes" :exits="state.landing_exits ?? []" @saved="domainSaved"/>
  <v-alert v-if="section==='domains' && state.can_control && !state.domain_dns" type="info" variant="tonal">{{ $t('panelUX.noStatus') }}</v-alert>
  <template v-if="section==='overview' && 'landing_entries' in state">
   <h2 v-if="showGateway" class="gateway-heading">{{ $t('dnsSteer.gateway') }}</h2>
   <NetworkOverview v-if="showGateway" :state="state"/>
   <router-link v-else class="gateway-link" to="/sdwan/landings">{{ $t('dnsSteer.gateway') }} <v-icon icon="mdi-chevron-right" size="16"/></router-link>
  </template>
  <v-alert v-if="!('landing_entries' in state) && ['overview','landings'].includes(section)" type="info" variant="tonal">{{ $t('net.upgrade') }}</v-alert>
  <section v-if="section==='relays'" class="desk-panel">    <div class="section-tools"><h2>{{ $t('sdwan.members') }}</h2><v-btn v-if="state.can_control" to="/agents?join=relay" color="primary" variant="tonal" prepend-icon="mdi-server-plus">{{ $t('agent.enroll') }}</v-btn><v-btn to="/agents" variant="text">{{ $t('net.servers') }}</v-btn>
 <v-btn variant="text" prepend-icon="mdi-sync" :loading="busy==='resync'" :disabled="!state.can_control || !state.members.length || !!busy || jobRunning" @click="resync">{{ $t('sdwan.resync') }}</v-btn></div>
    <v-alert v-if="state.members.length === 0" type="info" variant="tonal" density="compact" class="mb-4">{{ $t('sdwan.noMembers') }}</v-alert>
    <div v-else class="sdwan-grid mb-6">
      <article v-for="member in state.members" :key="member.node_id" class="sdwan-item" :class="{ 'sdwan-item--selected': member.selected }">
        <header>
          <div>
            <strong>
              <span class="sdwan-dot" :class="member.online ? 'sdwan-dot--on' : 'sdwan-dot--off'" />
              {{ member.name }}
            </strong>
            <small dir="ltr">{{ member.server }}</small>
          </div>
          <v-chip v-if="member.selected && state.settings.entry_inbounds?.length && state.settings.enabled" color="success" size="x-small" variant="flat">{{ $t('sdwan.inUse') }}</v-chip>
        </header>
        <ul class="sdwan-paths">
          <li v-for="path in member.paths" :key="path.tag" :class="{ 'sdwan-path--selected': path.selected, 'sdwan-path--disabled': path.disabled }" :title="path.disabled ? pathReason(path) : path.detail">
            <v-chip size="x-small" :color="protocolColor(path.protocol)" variant="tonal" label>{{ protocolName(path.protocol) }}</v-chip>
            <span class="sdwan-path-port" dir="ltr">:{{ path.port }}</span>
            <v-icon v-if="path.selected" icon="mdi-check-circle" color="success" size="x-small" />
            <span class="sdwan-path-delay">{{ pathDelay(path) }}</span>
          </li>
          <li v-if="!member.paths.length" class="sdwan-path--disabled"><span>{{ $t('sdwan.noPaths') }}</span></li>
        </ul>
        <dl>
          <div><dt>{{ $t('sdwan.controlRtt') }}</dt><dd>{{ formatRtt(member) }}</dd></div>
          <div><dt>{{ $t('sdwan.load') }}</dt><dd>CPU {{ member.cpu_percent.toFixed(0) }}% · ↑{{ formatRate(member.net_sent_rate) }} ↓{{ formatRate(member.net_recv_rate) }}</dd></div>
        </dl>
        <p v-if="member.needs_resync" class="sdwan-resync">
          <v-icon icon="mdi-alert" size="x-small" color="warning" /> {{ $t('sdwan.needsResync') }}
        </p>
        <footer>
          <v-btn icon="mdi-refresh" size="small" variant="text" :title="$t('sdwan.redeploy')" :loading="busy === 'add-' + member.node_id" :disabled="!state.can_control || !!busy || jobRunning" @click="addMember(member.node_id)" />
          <v-btn icon="mdi-open-in-new" size="small" variant="text" :title="$t('agent.detail')" @click="router.push(`/agents/${member.node_id}`)" />
          <v-btn icon="mdi-link-variant-remove" size="small" variant="text" color="error" :title="$t('sdwan.remove')" :loading="busy === 'remove-' + member.node_id" :disabled="!state.can_control || !!busy || jobRunning" @click="removal={visible:true,id:member.node_id,name:member.name}" />
        </footer>
      </article>
    </div>

    <h2 class="sdwan-section adaptive-ink">{{ $t('sdwan.addServers') }}</h2>
    <v-alert v-if="candidates.length === 0" type="info" variant="tonal" density="compact">{{ $t('sdwan.noCandidates') }}</v-alert>
    <div v-else class="sdwan-grid">
      <article v-for="node in candidates" :key="node.node_id" class="sdwan-item" :class="{'binding-target':String(node.node_id)===route.query.node}">
        <header>
          <div>
            <strong>
              <span class="sdwan-dot" :class="node.online ? 'sdwan-dot--on' : 'sdwan-dot--off'" />
              {{ node.name }}
            </strong>
            <small dir="ltr">{{ node.public_host || '-' }}</small>
          </div>
        </header>
        <dl>
          <div><dt>{{ $t('sdwan.status') }}</dt><dd>{{ candidateStatus(node) }}</dd></div>
        </dl>
        <footer>
          <v-btn color="primary" variant="text" prepend-icon="mdi-plus" :loading="busy === 'add-' + node.node_id" :disabled="!candidateReady(node) || !!busy || jobRunning" @click="addMember(node.node_id)">{{ $t('sdwan.join') }}</v-btn>
        </footer>
      </article>
    </div>
</section>
  <section v-if="section==='diagnostics'" class="desk-diagnostics"><SdwanTuning :initial-job="state.job" :can-control="state.can_control" @running="tuningRunning=$event" @finished="onJobFinished" /></section>
  <router-link v-if="section==='landings' && state.can_control" class="gateway-link" to="/sdwan/domains">{{ $t('dnsSteer.title') }} <v-icon icon="mdi-chevron-right" size="16"/></router-link>
  <v-card v-if="section==='policy' || (section==='landings' && 'landing_entries' in state)" class="sdwan-settings" variant="outlined">
   <v-card-text><template v-if="section==='policy'">
        <dl class="policy-summary">
          <div><dt>{{ $t('sdwan.group') }}</dt><dd>{{ state.group_tag }}</dd></div>
          <div><dt>{{ $t('sdwan.current') }}</dt><dd>{{ state.selected_name || state.selected || '—' }}</dd></div>
          <div><dt>{{ $t('sdwan.routing') }}</dt><dd>{{ $t(state.settings.enabled && state.active && (state.settings.entry_inbounds?.length || state.settings.landings?.length) ? 'sdwan.routingOn' : 'sdwan.routingOff') }}</dd></div>
        </dl>
        <v-row>
          <v-col cols="12" md="4">
            <v-switch v-model="form.enabled" color="primary" :label="$t('sdwan.enable')" hide-details />
          </v-col>
          <v-col cols="12" md="8">
            <v-select
              v-model="form.entry_inbounds"
              :items="state.inbounds"
              :label="$t('sdwan.entryInbounds')"
              :hint="$t('sdwan.entryInboundsHint')"
              persistent-hint
              multiple
              chips
              closable-chips
            />
          </v-col>
          <v-col cols="12" md="6">
            <v-select v-model="form.mode" :items="modeItems" :label="$t('sdwan.mode')" :hint="modeHint" persistent-hint />
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field
              v-model="form.reality_server"
              :disabled="form.mode !== 'auto' && form.mode !== 'reality'"
              :label="$t('sdwan.realityServer')"
              :placeholder="$t('sdwan.realityAuto')"
              persistent-placeholder
              :hint="$t('sdwan.realityServerHint')"
              persistent-hint
              dir="ltr"
            />
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field v-model="form.test_url" :label="$t('sdwan.testUrl')" dir="ltr" hide-details />
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field v-model="form.speed_test_url" :label="$t('sdwan.speedTestUrl')" dir="ltr" hide-details />
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model.number="form.interval" type="number" min="10" max="1800" :label="$t('sdwan.interval')" :suffix="$t('date.s')" hide-details />
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model.number="form.tolerance" type="number" min="1" max="5000" :label="$t('sdwan.tolerance')" :hint="$t('sdwan.toleranceHint')" persistent-hint suffix="ms" />
          </v-col>
          <v-col cols="12" md="4">
            <v-switch v-model="form.include_direct" color="primary" :label="$t('sdwan.includeDirect')" :hint="$t('sdwan.includeDirectHint')" persistent-hint />
          </v-col>
          <v-col cols="12">
            <v-switch v-model="form.rules_first" color="primary" :label="$t('sdwan.rulesFirst')" :hint="$t('sdwan.rulesFirstHint')" persistent-hint />
          </v-col>
        </v-row>
   </template><template v-else>
    <v-switch v-model="form.enabled" color="primary" :label="$t('sdwan.enable')" hide-details/>
        <section v-if="'landing_entries' in state" class="pt-4">
          <h2 class="text-h6">{{ $t('fixedExit.title') }}</h2>
          <p class="mb-3">{{ $t('fixedExit.hint') }}</p>
          <v-btn v-if="!state.landing_exits?.length" class="mb-3" to="/outbounds" variant="tonal" prepend-icon="mdi-plus">{{ $t('actions.add') }} · {{ $t('fixedExit.exit') }}</v-btn>
          <v-text-field v-model.number="form.relay_limit" type="number" min="1" max="100000" :label="$t('fixedExit.capacity')" style="max-width:28rem" />
          <v-row v-for="(b,i) in form.landings" :key="i" :id="'binding-'+b.inbound_id" :class="{'binding-target':String(b.inbound_id)===route.query.entry}" class="binding-row" dense align="center">
            <v-col cols="12" sm="5"><v-select prepend-inner-icon="mdi-access-point-network" v-model="b.inbound_id" :items="state.landing_entries ?? []" item-title="tag" item-value="id" :label="$t('fixedExit.entry')" hide-details /></v-col>
            <v-col cols="10" sm="5"><v-select prepend-inner-icon="mdi-map-marker-outline" v-model="b.outbound_id" :items="state.landing_exits ?? []" item-title="tag" item-value="id" :label="$t('fixedExit.exit')" hide-details /></v-col>
            <v-col cols="2"><v-btn icon="mdi-delete-outline" variant="text" :aria-label="$t('actions.del')+' · '+(state.landing_entries?.find((e:any)=>e.id===b.inbound_id)?.tag??(i+1))" @click="form.landings.splice(i,1)" /></v-col>
          </v-row>
          <v-btn class="my-3" prepend-icon="mdi-plus" variant="outlined" :disabled="form.landings.length>=32" @click="form.landings.push({inbound_id:null,outbound_id:null})">{{ $t('fixedExit.add') }}</v-btn>
          <div v-for="id in savedExits" :key="id" class="mb-3">
            <strong>{{ state.landing_exits?.find((e:any)=>e.id===id)?.tag ?? ('#'+id) }}</strong>
            <div v-if="!state.landing_paths?.[id]?.length">{{ $t('fixedExit.inactive') }}</div>
            <div v-for="p in state.landing_paths?.[id]" :key="p.tag" class="d-flex flex-wrap align-center ga-2">
              <span>{{ state.members.find((m:any)=>m.node_id===p.relay)?.name ?? ('#'+p.relay) }} · {{ protocolName(p.tag.split('-').at(-1)) }}</span>
              <v-chip size="small">{{ p.rtt_ms == null ? $t('fixedExit.unreachable') : p.rtt_ms+' ms' }}</v-chip>
              <small>{{ $t('fixedExit.active') }} {{ p.active }} / {{ state.settings.relay_limit }}</small>
            </div>
          </div>
        </section>
   </template></v-card-text>
    <v-card-actions class="settings-footer"><span v-if="dirty" role="status">{{ $t('net.unsaved') }}</span><v-spacer/>
     <v-btn color="primary" variant="flat" prepend-icon="mdi-content-save" :loading="busy==='settings'" :disabled="!state.can_control || !!busy || jobRunning || invalidBindings || !dirty" @click="saveSettings">{{ $t('actions.save') }}</v-btn></v-card-actions>
  </v-card>
 </template>
</section>
</template>
<script lang="ts" setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { push } from 'notivue'
import { i18n } from '@/locales'
import { fetchBackendObject as api } from '@/utils/backend'
import SdwanDomainDNS from '@/components/SdwanDomainDNS.vue'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import NetworkOverview from '@/components/NetworkOverview.vue'
import type {DomainState} from '@/utils/domainRouting'
import SdwanTuning from '@/components/SdwanTuning.vue'

interface SdwanSettings {
  enabled: boolean
  relay_limit: number
  landings: {inbound_id:number|null; outbound_id:number|null}[]
  mode: string
  entry_inbounds: string[]
  test_url: string
  speed_test_url: string
  interval: number
  tolerance: number
  reality_server: string
  include_direct: boolean
  rules_first: boolean
}

const router = useRouter(), route=useRoute()
const section=computed(()=>String(route.meta.section??'overview'))
const loadError=ref(''), baseline=ref('')
const dirty=computed(()=>!!baseline.value&&JSON.stringify(form)!==baseline.value)
const canLeave=()=>!dirty.value||window.confirm(i18n.global.t('net.discard'))
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate((to,from)=>to.path===from.path || canLeave())
const loading = ref(false)
const busy = ref('')
const state = ref<any>(null)
const showGateway=computed(()=>!state.value?.domain_dns || !!(state.value?.settings?.landings?.length || state.value?.settings?.entry_inbounds?.length || state.value?.members?.length))
const warnings = ref<string[]>([])
const tuningRunning = ref(false)
const jobRunning = computed(()=>tuningRunning.value || state.value?.job?.status==='running')
const form = reactive<SdwanSettings>({
  enabled: false, relay_limit: 100, landings: [], mode: 'auto', entry_inbounds: [], test_url: '', speed_test_url: '',
  interval: 60, tolerance: 50, reality_server: '', include_direct: false, rules_first: false,
})
let timer: ReturnType<typeof setInterval> | undefined

const protocolNames: Record<string, string> = { reality: 'Reality', hysteria2: 'Hysteria2', hy2:'Hysteria2', shadowsocks: 'SS2022', ss:'SS2022' }
const protocolName = (value: string) => protocolNames[value] ?? value
const protocolColor = (value: string) => value === 'reality' ? 'primary' : value === 'hysteria2' ? 'deep-purple' : 'teal'
const buildProtocols = computed<string[]>(() => state.value?.protocols ?? ['shadowsocks'])
const modeItems = computed(() => ['auto', 'reality', 'hysteria2', 'shadowsocks'].map(value => {
  const available = value === 'auto' || buildProtocols.value.includes(value)
  const key = 'sdwan.mode' + value.charAt(0).toUpperCase() + value.slice(1)
  return {
    title: i18n.global.t(key) + (available ? '' : ` (${i18n.global.t('sdwan.modeUnavailable')})`),
    value,
    props: { disabled: !available },
  }
}))
const modeHint = computed(() => {
  const mode = form.mode || 'auto'
  return i18n.global.t('sdwan.mode' + mode.charAt(0).toUpperCase() + mode.slice(1) + 'Hint')
})
const candidates = computed(() => (state.value?.nodes ?? []).filter((node: any) => !node.member))

const applyState = (next: any, keepForm = false) => {
  state.value = next
  warnings.value = next?.warnings ?? []
  if ((!keepForm || !dirty.value) && next?.settings) { Object.assign(form, { ...next.settings, landings: (next.settings.landings ?? []).map((b:any)=>({...b})), entry_inbounds: [...(next.settings.entry_inbounds ?? [])] }); baseline.value=JSON.stringify(form) }
}

let generation=0
const domainSaved=(s:DomainState)=>{generation++;state.value={...state.value,domain_dns:s};loadError.value=''}
const load = async (keepForm = false) => {
  if (loading.value || busy.value) return
  loading.value = true
  const version=generation
  try {
    const result=await api('api/sdwan')
    // Earlier builds had a separate DNS endpoint. Keep their editor accessible.
    if(result.can_control && !('domain_dns' in result) && ['domains','overview'].includes(section.value)){
      try{result.domain_dns=await api('api/sdwan/dns')}catch{/* older backend */}
    }
    if(version===generation){applyState(result,keepForm);loadError.value=''}
  } catch (error: any) {
    if(version===generation) loadError.value=error?.message || i18n.global.t('failed')
  } finally {
    loading.value = false
  }
}

const run = async (key: string, path: string, body?: unknown) => {
  if (busy.value) return
  generation++
  busy.value = key
  try {
    const next = await api(path, { method: 'POST', body: body === undefined ? undefined : JSON.stringify(body) })
    applyState(next, key !== 'settings')
    push.success({ message: i18n.global.t('success') })
  } catch (error: any) {
    push.error({ message: error?.message || i18n.global.t('failed') })
  } finally {
    busy.value = ''
  }
}

const savedExits=computed(()=>[...new Set<number>((state.value?.settings?.landings??[]).map((b:any)=>b.outbound_id))])
const invalidBindings=computed(()=>!Number.isInteger(form.relay_limit)||form.relay_limit<1||form.relay_limit>100000||form.landings.some((b,i)=>!b.inbound_id||!b.outbound_id||form.landings.findIndex(x=>x.inbound_id===b.inbound_id)!==i))
const saveSettings = () => {
  const current = state.value.settings
  const changes = section.value==='landings'
    ? { enabled:form.enabled, relay_limit:form.relay_limit, landings:form.landings }
    : { enabled:form.enabled,mode:form.mode,entry_inbounds:form.entry_inbounds,test_url:form.test_url,
        speed_test_url:form.speed_test_url,interval:Math.floor(Number(form.interval)||60),
        tolerance:Math.floor(Number(form.tolerance)||50),reality_server:form.reality_server,
        include_direct:form.include_direct,rules_first:form.rules_first }
  return run('settings','api/sdwan/settings',{...current,...changes})
}
const addMember = (id: number) => run('add-' + id, `api/sdwan/members/${id}`)
const removal=ref({visible:false,id:0,name:''})
const removeMember=async()=>{if(busy.value)return;const id=removal.value.id;await run('remove-'+id,`api/sdwan/members/${id}/delete`);if(!state.value?.members.some((m:any)=>m.node_id===id))removal.value.visible=false}
const resync = () => run('resync', 'api/sdwan/resync')
const runTest = () => run('test', 'api/sdwan/test')
// One-click tuning may change settings (tolerance), so reload the form too.
const onJobFinished = (kind: string) => load(kind !== 'optimize')

const pathDelay = (path: any) => {
  if (path.disabled) return i18n.global.t('sdwan.pathDisabled')
  return path.delay != null ? `${path.delay} ms` : '-'
}
const pathReason = (path: any) => {
  const key = `sdwan.pathReason.${path.reason || 'manual'}`
  return i18n.global.te(key) ? i18n.global.t(key) : path.reason
}

const candidateReady = (node: any) => Boolean(node.online && node.managed && node.supported && node.public_host && state.value?.can_control)
const candidateStatus = (node: any) => {
  if (!node.online) return i18n.global.t('sdwan.offline')
  if (!node.managed) return i18n.global.t('sdwan.notManaged')
  if (!node.supported) return i18n.global.t('sdwan.upgradeRequired')
  if (!node.public_host) return i18n.global.t('agent.publicHostRequired')
  return i18n.global.t('sdwan.ready')
}
const formatRtt = (member: any) => {
  const latency = member.latency || {}
  if (latency.last_ms == null) return '-'
  return `${latency.last_ms} ms · ${i18n.global.t('sdwan.loss')} ${Number(latency.loss_pct || 0).toFixed(0)}%`
}
const formatRate = (bytes: number) => {
  const value = Number(bytes) || 0
  if (value >= 1024 * 1024) return (value / 1024 / 1024).toFixed(1) + 'MB/s'
  if (value >= 1024) return (value / 1024).toFixed(0) + 'KB/s'
  return value.toFixed(0) + 'B/s'
}

onMounted(() => {
  void load().then(async()=>{
  if(section.value==='landings' && typeof route.query.entry==='string' && /^\d+$/.test(route.query.entry)){
    await nextTick()
    const row=document.getElementById('binding-'+route.query.entry)
    row?.scrollIntoView({block:'center'})
  }})
  timer = setInterval(() => { if (!document.hidden && !busy.value) load(true) }, 15000)
})
onBeforeUnmount(() => { if (timer) clearInterval(timer) })
</script>

<style scoped>
.network-desk{display:block;color:rgb(var(--v-theme-on-surface));padding-bottom:12px}
.desk-header{display:flex;align-items:center;justify-content:space-between;gap:12px;margin:4px 0 16px}.desk-overline{font:650 10px/1.5 ui-monospace,monospace;letter-spacing:.13em;color:rgb(var(--v-theme-primary));display:flex;align-items:center;gap:7px}.desk-overline span{width:15px;height:2px;background:currentColor}
.desk-header h1{font-size:clamp(27px,3vw,40px);font-weight:690;letter-spacing:-.05em;line-height:1.18;margin:5px 0}.desk-header p,.settings-footer span{color:rgba(var(--v-theme-on-surface),.71);font-size:.88rem}.page-actions,.section-tools{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.section-tools{margin:0 0 12px}.section-tools h2{margin-inline-end:auto;font-size:1.25rem}
.gateway-heading{font-size:1.15rem;margin:20px 0 10px}.gateway-link{display:inline-flex;align-items:center;padding:9px 0;margin-bottom:10px;color:rgb(var(--v-theme-primary))}
.role-note,.desk-panel,.sdwan-settings{background:rgb(var(--v-theme-surface));border:1px solid rgba(var(--v-theme-on-surface),.15);border-radius:18px}.desk-panel{padding:clamp(14px,2vw,24px)}.role-note{padding:8px 14px;display:flex;gap:8px;align-items:center;font-size:.82rem;margin-bottom:12px}.role-note a{margin-inline-start:auto;white-space:nowrap;color:rgb(var(--v-theme-primary))}
.policy-summary{display:flex;flex-wrap:wrap;gap:12px 32px;padding:0 0 15px;margin-bottom:15px;border-bottom:1px solid rgba(var(--v-theme-on-surface),.14)}.policy-summary dt{font-size:.78rem;color:rgba(var(--v-theme-on-surface),.72)}.policy-summary dd{font-size:.93rem;font-weight:650;overflow-wrap:anywhere}.binding-row{padding:6px;margin:8px 0;background:rgba(var(--v-theme-on-surface),.035);border:1px solid rgba(var(--v-theme-on-surface),.12);border-radius:12px}.binding-target{border-color:rgb(var(--v-theme-primary))}.settings-footer{border-top:1px solid rgba(var(--v-theme-on-surface),.14);padding:12px 20px}
@media(max-width:640px){.desk-header--single{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:start}.desk-header--single .page-actions{width:auto}.page-actions{width:100%}.page-actions>button:last-child{margin-inline-start:auto}.desk-header{align-items:flex-start;flex-wrap:wrap}.desk-header>div:first-child{flex:1;min-width:180px}.page-actions{gap:3px}.role-note{align-items:flex-start}}

.sdwan-section { font-size: 1.05rem; margin: 8px 0 12px; }
.sdwan-settings :deep(.v-messages__message) { line-height: 1.45; }
.sdwan-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(250px,100%), 1fr)); gap: 12px; }
.sdwan-item { border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius: 8px; overflow: hidden; background: rgb(var(--v-theme-surface)); }
.sdwan-item--selected { border-color: rgb(var(--v-theme-success)); }
.sdwan-item > header { display: flex; justify-content: space-between; gap: 10px; padding: 13px 14px 10px; }
.sdwan-item header div { min-width: 0; }
.sdwan-item strong, .sdwan-item small { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sdwan-item small { opacity: .65; margin-top: 3px; white-space: normal; overflow-wrap: anywhere; }
.sdwan-item dl { margin: 0; padding: 0 14px 10px; }
.sdwan-item dl div { display: flex; justify-content: space-between; gap: 12px; padding: 5px 0; border-top: 1px solid rgba(var(--v-border-color), .08); }
.sdwan-item dt { opacity: .65; white-space: nowrap; }
.sdwan-item dd { margin: 0; overflow: hidden; text-overflow: ellipsis; text-align: end; }
.sdwan-item footer { display: flex; justify-content: center; border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); min-height: 42px; }
.sdwan-paths { list-style: none; margin: 0; padding: 0 14px 8px; }
.sdwan-paths li { display: flex; align-items: center; gap: 6px; padding: 4px 0; min-width: 0; }
.sdwan-path-port { opacity: .6; font-size: .8rem; }
.sdwan-path-delay { margin-inline-start: auto; font-variant-numeric: tabular-nums; }
.sdwan-path--selected .sdwan-path-delay { color: rgb(var(--v-theme-success)); font-weight: 600; }
.sdwan-path--disabled { opacity: .55; }
.sdwan-path--disabled .sdwan-path-delay { font-size: .8rem; }
.sdwan-resync { margin: 0; padding: 0 14px 10px; font-size: .82rem; color: rgb(var(--v-theme-warning)); }
.sdwan-dot { display: inline-block; width: 8px; height: 8px; border-radius: 50%; margin-inline-end: 6px; vertical-align: middle; }
.sdwan-dot--on { background: rgb(var(--v-theme-success)); }
.sdwan-dot--off { background: rgba(var(--v-border-color), .6); }
</style>
