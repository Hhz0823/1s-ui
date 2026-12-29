<template>
<section class="network-desk" aria-labelledby="network-heading">
 <DeleteConfirm v-model="removal.visible" :title="$t('sdwan.remove')" :message="$t('panelUX.removeHint')" :target="removal.name" :loading="busy==='remove-'+removal.id" @confirm="removeMember"/>
 <header class="page-heading desk-header" :class="{'desk-header--single':section==='domains'}"><div><h1 id="network-heading"><v-icon icon="mdi-routes" class="heading-icon"/>{{ $t(String(route.name)) }}</h1><p>{{ $t(section==='domains'?'dnsSteer.hint':'net.'+section+'Hint') }}</p></div><div class="page-actions"><v-btn v-if="section==='overview'" to="/inbounds?create=quick" color="primary" variant="flat" prepend-icon="mdi-plus">{{ $t('pages.quickAddNode') }}</v-btn><v-btn v-if="section==='landings'" to="/outbounds" variant="tonal" prepend-icon="mdi-map-marker-outline">{{ $t('net.exits') }}</v-btn>
  <v-btn v-if="section==='landings' && state?.can_control" color="primary" variant="flat" prepend-icon="mdi-plus" to="/inbounds?create=auto">{{ $t('topo.autoVless') }}</v-btn>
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
   <nav v-else class="setup-actions mb-3" :aria-label="$t('net.overview')">
     <router-link to="/sdwan/relays"><v-icon icon="mdi-swap-horizontal"/><span><strong>{{ $t('net.relays') }}</strong>{{ $t('fleet.paths.relays') }}</span><v-icon icon="mdi-chevron-right" size="18"/></router-link>
     <router-link to="/topology"><v-icon icon="mdi-lan"/><span><strong>{{ $t('topo.title') }}</strong>{{ $t('fleet.paths.topology') }}</span><v-icon icon="mdi-chevron-right" size="18"/></router-link>
     <router-link to="/sdwan/diagnostics"><v-icon icon="mdi-speedometer"/><span><strong>{{ $t('net.diagnostics') }}</strong>{{ $t('fleet.paths.diagnostics') }}</span><v-icon icon="mdi-chevron-right" size="18"/></router-link>
   </nav>
   <router-link v-if="!showGateway" class="gateway-link" to="/sdwan/landings">{{ $t('dnsSteer.gateway') }} <v-icon icon="mdi-chevron-right" size="16"/></router-link>
  </template>
  <v-alert v-if="!('landing_entries' in state) && ['overview','landings'].includes(section)" type="info" variant="tonal">{{ $t('net.upgrade') }}</v-alert>
  <section v-if="section==='relays'" class="desk-panel">    <div class="section-tools"><h2>{{ $t('sdwan.members') }}</h2><v-btn v-if="state.can_control" to="/agents?join=relay" color="primary" variant="tonal" prepend-icon="mdi-server-plus">{{ $t('agent.enroll') }}</v-btn>
 <v-btn variant="text" prepend-icon="mdi-sync" :loading="busy==='resync'" :disabled="!state.can_control || !state.members.length || !!busy || jobRunning" @click="resync">{{ $t('sdwan.resync') }}</v-btn></div>
    <v-alert v-if="state.members.length === 0" type="info" variant="tonal" density="compact" class="mb-4">{{ $t('sdwan.noMembers') }}</v-alert>
    <div v-else class="sdwan-grid members-grid mb-6">
      <article v-for="member in state.members" :key="member.node_id" class="sdwan-item" :class="{ 'sdwan-item--selected': generalActive && member.selected }">
        <header>
          <div>
            <strong>
              <span class="sdwan-dot" :class="member.online ? 'sdwan-dot--on' : 'sdwan-dot--off'" />
              {{ member.name }}
              <RegionFlag :region="relayNodes[member.node_id]?.region" decorative /> {{ regionName(relayNodes[member.node_id]?.region, $i18n.locale) }}
            </strong>
            <small dir="ltr">{{ member.server }}</small>
          </div>
          <v-chip v-if="generalActive && member.selected" color="success" size="x-small" variant="flat">{{ $t('sdwan.inUse') }}</v-chip>
        </header>
        <div class="relay-sections">
        <ul class="sdwan-paths">
          <li v-for="path in member.paths" :key="path.tag" :class="{ 'sdwan-path--selected': generalActive && path.selected, 'sdwan-path--disabled': path.disabled }" :title="path.disabled ? pathReason(path) : path.detail">
            <v-chip size="x-small" :color="protocolColor(path.protocol)" variant="tonal" label>{{ protocolName(path.protocol) }}</v-chip>
            <span class="sdwan-path-port" dir="ltr">:{{ path.port }}</span>
            <v-icon v-if="generalActive && path.selected" icon="mdi-check-circle" color="success" size="x-small" />
            <router-link v-if="path.protocol==='naive' && !path.disabled" class="path-link" to="/sdwan/landings#latency">{{ $t('net.exitTest') }}</router-link>
            <span v-else class="sdwan-path-delay">{{ pathDelay(path) }}</span>
          </li>
          <li v-if="!member.paths.length" class="sdwan-path--disabled"><span>{{ $t('sdwan.noPaths') }}</span></li>
        </ul>
        <div>
        <dl>
          <div><dt>{{ $t('sdwan.controlRtt') }}</dt><dd>{{ formatRtt(member) }}</dd></div>
          <div><dt>{{ $t('sdwan.load') }}</dt><dd>CPU {{ member.cpu_percent.toFixed(0) }}% · ↑{{ formatRate(member.net_sent_rate) }} ↓{{ formatRate(member.net_recv_rate) }}</dd></div>
          <template v-if="relayNodes[member.node_id]">
            <div><dt>{{ $t('topo.monthUse') }}</dt><dd>{{ bytes(trafficUsed(relayNodes[member.node_id])) }} / {{ relayNodes[member.node_id].traffic_limit ? bytes(relayNodes[member.node_id].traffic_limit!) : $t('topo.noLimit') }}</dd></div>
            <div v-if="relayNodes[member.node_id].next_due"><dt>{{ $t('topo.nextDue') }}</dt><dd>{{ relayNodes[member.node_id].next_due }}</dd></div>
          </template>
        </dl>
        <div class="relay-bill">
          <v-btn size="small" variant="tonal" prepend-icon="mdi-calendar-clock" :to="{path:'/agents',query:{billing:member.node_id}}">{{ $t('topo.billing') }}</v-btn>
          <a v-if="renewalLink(relayNodes[member.node_id]?.renewal_url)" :href="renewalLink(relayNodes[member.node_id]?.renewal_url)" target="_blank" rel="noopener noreferrer">{{ $t('topo.renewSite') }} ↗</a>
        </div>
        </div>
        <ProxyChecks class="mx-3 mb-2" :checks="byServer.get(member.node_id)" :online="member.online" />
        </div>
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

    <h2 class="sdwan-section">{{ $t('sdwan.addServers') }}</h2>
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

  <div v-if="section==='landings' && 'landing_entries' in state" class="routing-layout">
  <v-card class="sdwan-settings" variant="outlined">
   <v-card-text>
      <v-alert v-if="stale" type="warning" variant="tonal" class="mb-3">
        {{ $t('net.stale') }}
        <v-btn variant="text" @click="load(false)">{{ $t('actions.update') }}</v-btn>
      </v-alert>
      <div class="routing-head">
        <v-switch v-model="form.enabled" color="primary" :label="$t('sdwan.enable')" hide-details />
        <v-select v-model="form.mode" :items="modeItems" :label="$t('sdwan.mode')" density="compact" hide-details />
      </div>
      <v-alert v-if="!form.enabled && form.landings.length" class="my-3" density="compact" type="warning" variant="tonal">{{ $t('sdwan.fixedOff') }}</v-alert>
      <details class="advanced-routing" :open="route.query.advanced==='1'">
        <summary>{{ $t('net.routingMore') }}</summary>
        <p class="mode-note">{{ modeHint }}</p>
        <dl class="policy-summary">
          <div><dt>{{ $t('sdwan.group') }}</dt><dd>{{ state.group_tag }}</dd></div>
          <div><dt>{{ $t('sdwan.current') }}</dt><dd>{{ generalActive ? state.selected_name || state.selected || '—' : '—' }}</dd></div>
          <div><dt>{{ $t('sdwan.routing') }}</dt><dd>{{ $t(state.settings.enabled && state.active && (state.settings.entry_inbounds?.length || state.settings.landings?.length) ? 'sdwan.routingOn' : 'sdwan.routingOff') }}</dd></div>
        </dl>
        <v-row>
          <v-col cols="12" md="6">
            <v-select
              v-model="form.entry_inbounds"
              :items="generalEntries"
              :label="$t('sdwan.entryInbounds')"
              :hint="$t('sdwan.entryInboundsHint')"
              persistent-hint
              multiple
              chips
              closable-chips
            />
          </v-col>
          <v-col cols="12" md="6">
            <v-text-field
              v-model="form.reality_server"
              :disabled="!['auto','split','reality'].includes(form.mode)"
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
            <v-text-field v-model.number="form.tolerance" :disabled="!form.entry_inbounds.length" type="number" min="1" max="5000" :label="$t('sdwan.tolerance')" :hint="$t('sdwan.toleranceHint')" persistent-hint suffix="ms" />
          </v-col>
          <v-col cols="12" md="4">
            <div class="text-caption">{{ $t('sdwan.generalOnly') }}</div>
            <v-switch v-model="form.include_direct" :disabled="!form.entry_inbounds.length" color="primary" :label="$t('sdwan.includeDirect')" :hint="$t('sdwan.includeDirectHint')" persistent-hint />
          </v-col>
          <v-col cols="12">
            <v-switch v-model="form.rules_first" :disabled="!form.entry_inbounds.length" color="primary" :label="$t('sdwan.rulesFirst')" :hint="$t('sdwan.rulesFirstHint')" persistent-hint />
          </v-col>
        </v-row>
      </details>
      <section class="bindings">
        <h2>{{ $t('fixedExit.title') }}</h2>
        <p v-if="form.mode!=='split'" class="mb-3">{{ $t('fixedExit.hint') }}</p>
          <v-btn v-if="!state.landing_exits?.length" class="mb-3" to="/outbounds" variant="tonal" prepend-icon="mdi-plus">{{ $t('actions.add') }} · {{ $t('fixedExit.exit') }}</v-btn>
          <v-text-field v-model.number="form.relay_limit" type="number" min="1" max="100000" :label="$t('fixedExit.capacity')" density="compact" hide-details class="mb-4" />
          <div v-for="(b,i) in form.landings" :key="i" :id="'binding-'+b.inbound_id" :class="{'binding-target':String(b.inbound_id)===route.query.entry}" class="binding-row">
            <v-select density="compact" v-model="b.inbound_id" :items="fixedEntries" item-title="tag" item-value="id" :label="$t('fixedExit.entry')" hide-details="auto" :error-messages="bindingIssue(i) ? $t('topo.bindingIssue') : ''" />
            <v-icon class="binding-direction" icon="mdi-arrow-right" size="17" aria-hidden="true" />
            <v-select density="compact" v-model="b.outbound_id" :items="state.landing_exits ?? []" item-title="tag" item-value="id" :label="$t('fixedExit.exit')" hide-details />
            <v-btn icon="mdi-delete-outline" class="binding-del" size="small" variant="text" :aria-label="$t('actions.del')+' · '+(state.landing_entries?.find((e:any)=>e.id===b.inbound_id)?.tag??(i+1))" @click="form.landings.splice(i,1)" />
          </div>
          <v-btn class="add-binding" prepend-icon="mdi-plus" variant="outlined" :disabled="form.landings.length>=32" @click="form.landings.push({inbound_id:null,outbound_id:null})">{{ $t('fixedExit.add') }}</v-btn>
        </section>
   </v-card-text>
    <v-card-actions class="settings-footer"><span v-if="dirty" role="status">{{ $t('net.unsaved') }}</span><v-spacer/>
     <v-btn color="primary" variant="flat" prepend-icon="mdi-content-save" :loading="busy==='settings'" :disabled="!state.can_control || !!busy || jobRunning || stale || invalidBindings || !dirty" @click="saveSettings">{{ $t('actions.save') }}</v-btn></v-card-actions>
  </v-card>
    <section v-if="savedExits.length" class="latency-pane">
            <div class="section-tools" id="latency">
              <h2>{{ $t('topo.protocolLatency') }}</h2>
              <v-btn variant="tonal" color="primary" prepend-icon="mdi-speedometer" :loading="busy==='test' || measuring" :disabled="!!busy || !state.can_control || !state.core_running" @click="runTest">{{ $t('topo.measure') }}</v-btn>
            </div>
            <p class="mode-note">{{ $t('topo.protocolTip',{seconds:state.settings.interval}) }}</p>
            <section v-for="id in savedExits" :key="id" class="path-panel">
              <header>
                <strong>{{ state.landing_exits?.find((e:any)=>e.id===id)?.tag ?? ('#'+id) }}</strong>
                <small v-if="testedAt(id)">{{ $t('topo.probeTime') }} {{ testedAt(id) }}</small>
              </header>
              <div v-if="!state.landing_paths?.[id]?.length" class="pa-3">{{ $t('fixedExit.inactive') }}</div>
              <div v-for="row in protocolRows(state.landing_paths?.[id])" :key="row.id" class="protocol-row">
                <div class="route-name">
                  <span>{{ state.members.find((m:any)=>m.node_id===row.relay)?.name ?? ('#'+row.relay) }}</span>
                  <small>{{ $t('fixedExit.active') }} {{ row.active }} / {{ state.settings.relay_limit }}</small>
                </div>
                <div v-for="{kind,path,delay} in row.metrics" :key="kind" class="protocol-cell"
                  :class="{fastest:path?.preferred?.includes(kind) && delay!=null}">
                  <small>{{ kind.toUpperCase() }}</small>
                  <template v-if="path">
                    <strong v-if="delay!=null" dir="ltr">{{ delay }} ms</strong>
                    <span v-else>{{ path.preferred?.includes(kind) ? $t('topo.fallback') : (kind==='tcp'||path.packet_tested_at ? $t('topo.noPacket') : '—') }}</span>
                    <small>{{ protocolName(path.tag.split('-').at(-1)!) }}</small>
                    <small v-if="path.network">{{ $t('sdwan.sessionsSinceStart',{count:path.sessions?.[kind] ?? 0}) }}</small>
                  </template>
                  <span v-else class="not-applicable">—</span>
                </div>
              </div>
            </section>
    </section>
  </div>
 </template>
</section>
</template>
<script lang="ts" setup>
import { protocolRows } from '@/utils/networkOverview'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { push } from 'notivue'
import { i18n } from '@/locales'
import { fetchBackendObject as api } from '@/utils/backend'
import DeleteConfirm from '@/components/DeleteConfirm.vue'
import type {DomainState} from '@/utils/domainRouting'
import RegionFlag from '@/components/RegionFlag.vue'
import { regionName, bytes, trafficUsed, renewalLink } from '@/utils/monitor'
import type { AgentNode } from '@/types/agents'
import ProxyChecks from '@/components/monitor/ProxyChecks.vue'
import { useProxyChecks } from '@/utils/inboundChecks'

const SdwanDomainDNS = defineAsyncComponent(() => import('@/components/SdwanDomainDNS.vue'))

const NetworkOverview = defineAsyncComponent(() => import('@/components/NetworkOverview.vue'))

const SdwanTuning = defineAsyncComponent(() => import('@/components/SdwanTuning.vue'))

interface SdwanSettings {
  revision: number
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
const { byServer, refreshChecks } = useProxyChecks()
const section=computed(()=>String(route.meta.section??'overview'))
const relayNodes = ref<Record<number, AgentNode>>({})
const loadRelayNodes = async () => {
  try {
    const agents = await api<AgentNode[]>('api/agents')
    relayNodes.value = Object.fromEntries(agents.map(n => [n.id,n]))
  } catch { /* Region labels are optional on older controllers. */ }
}
const loadError=ref(''), baseline=ref('')
const dirty=computed(()=>!!baseline.value&&JSON.stringify(form)!==baseline.value)
const canLeave=()=>!dirty.value||window.confirm(i18n.global.t('net.discard'))
onBeforeRouteLeave(canLeave)
onBeforeRouteUpdate((to,from)=>to.path===from.path || canLeave())
const loading = ref(false)
const busy = ref('')
const state = ref<any>(null)
const stale=computed(()=>dirty.value && form.revision !== state.value?.settings.revision)
const showGateway=computed(()=>!state.value?.domain_dns || !!(state.value?.settings?.landings?.length || state.value?.settings?.entry_inbounds?.length || state.value?.members?.length))
const warnings = ref<string[]>([])
const tuningRunning = ref(false)
const jobRunning = computed(()=>tuningRunning.value || state.value?.job?.status==='running')
const form = reactive<SdwanSettings>({
  revision: 0, enabled: false, relay_limit: 100, landings: [], mode: 'auto', entry_inbounds: [], test_url: '', speed_test_url: '',
  interval: 60, tolerance: 50, reality_server: '', include_direct: false, rules_first: false,
})
let timer: ReturnType<typeof setInterval> | undefined

const generalActive = computed(() => !!(state.value?.settings.enabled && state.value.settings.entry_inbounds?.length))
const generalEntries = computed(() => (state.value?.inbounds ?? []).filter((tag:string) =>
  !state.value?.landing_entries?.some((e:any) => e.tag===tag && form.landings.some(b=>b.inbound_id===e.id))))
const fixedEntries = computed(() => (state.value?.landing_entries ?? []).filter((e:any) => !form.entry_inbounds.includes(e.tag)))
const protocolNames: Record<string, string> = { naive:'Naive HTTPS', reality: 'Reality', hysteria2: 'Hysteria2', hy2:'Hysteria2', shadowsocks: 'SS2022', ss:'SS2022' }
const protocolName = (value: string) => protocolNames[value] ?? value
const protocolColor = (value: string) => value === 'reality' ? 'primary' : value === 'hysteria2' ? 'deep-purple' : 'teal'
const buildProtocols = computed<string[]>(() => state.value?.protocols ?? ['shadowsocks'])
const modeItems = computed(() => ['auto', 'split', 'reality', 'hysteria2', 'shadowsocks'].map(value => {
  const available = value === 'split' ? ['naive','hysteria2'].every(p=>buildProtocols.value.includes(p)) : value === 'auto' || buildProtocols.value.includes(value)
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
    if (section.value === 'relays') { void refreshChecks(); void loadRelayNodes() }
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
    return true
  } catch (error: any) {
    if(key==='settings') void nextTick(()=>load(true))
    push.error({ message: error?.message || i18n.global.t('failed') })
  } finally {
    busy.value = ''
  }
}


function testedAt(id:number){
  const ts=Math.max(0,...(state.value?.landing_paths?.[id]??[]).map((p:any)=>p.packet_tested_at||0))
  return ts ? new Date(ts*1000).toLocaleTimeString() : ''
}
const savedExits=computed(()=>[...new Set<number>((state.value?.settings?.landings??[]).map((b:any)=>b.outbound_id))])
function bindingIssue(i:number){
  const b=form.landings[i]
  return !b.inbound_id || !b.outbound_id || form.landings.findIndex(x=>x.inbound_id===b.inbound_id)!==i
}
const invalidBindings=computed(()=>!Number.isInteger(form.relay_limit)||form.relay_limit<1||form.relay_limit>100000||form.landings.some((_,i)=>bindingIssue(i)))
const saveSettings = () => {
  if(stale.value || invalidBindings.value) return
  return run('settings','api/sdwan/settings',{...form})
}
const addMember = (id: number) => run('add-' + id, `api/sdwan/members/${id}`)
const removal=ref({visible:false,id:0,name:''})
const removeMember=async()=>{if(busy.value)return;const id=removal.value.id;await run('remove-'+id,`api/sdwan/members/${id}/delete`);if(!state.value?.members.some((m:any)=>m.node_id===id))removal.value.visible=false}
const resync = () => run('resync', 'api/sdwan/resync')
const measuring=ref(false)
let testTimer:ReturnType<typeof setTimeout>
let disposed=false
const runTest = async () => {
  if(measuring.value) return
  const before=new Map(savedExits.value.map(id=>[id,testedAt(id)]))
  if(!await run('test','api/sdwan/test') || disposed || section.value!=='landings' || !before.size) return
  measuring.value=true
  const until=Date.now()+30000
  const check=async()=>{
    if(disposed) return
    await load(true)
    if(disposed) return
    const updated=[...before].every(([id,ts])=>!savedExits.value.includes(id) || (testedAt(id) && testedAt(id)!==ts))
    if(updated || Date.now()>=until){
      measuring.value=false
      if(!updated)push.warning({message:i18n.global.t('topo.batchTimeout')})
    }else testTimer=setTimeout(check,2000)
  }
  testTimer=setTimeout(check,2000)
}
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
  if(route.hash==='#latency'){await nextTick();document.getElementById('latency')?.scrollIntoView({block:'center'})}
  if(section.value==='landings' && typeof route.query.entry==='string' && /^\d+$/.test(route.query.entry)){
    await nextTick()
    const row=document.getElementById('binding-'+route.query.entry)
    row?.scrollIntoView({block:'center'})
  }})
  timer = setInterval(() => { if (!document.hidden && !busy.value) load(true) }, 15000)
})
onBeforeUnmount(() => { disposed=true;clearTimeout(testTimer); if (timer) clearInterval(timer) })
</script>

<style scoped>
.routing-layout { display:grid; align-items:start; gap:16px; grid-template-columns:minmax(0,1fr); }
.routing-layout > * { min-width:0; container-type:inline-size; }
.latency-pane { background:var(--ops-surface); border-radius:var(--app-surface-radius); border:1px solid var(--ui-separator); box-shadow:var(--ui-shadow); padding:var(--ui-inset); }
.routing-layout .sdwan-settings > .v-card-text { padding:var(--ui-inset); padding-bottom:0; }
.routing-head { display:grid; grid-template-columns:minmax(194px,.85fr) minmax(0,1.45fr); gap:14px; align-items:center; }
.advanced-routing { margin:14px 0 20px; border-block:1px solid var(--ui-separator); padding:8px 0; }
.advanced-routing summary { cursor:pointer; font-weight:550; line-height:28px; color:var(--ui-link); font-size:.87rem; }
.advanced-routing[open] { padding-bottom:20px; }
.mode-note { margin:6px 0 14px; font-size:.82rem; line-height:1.6; color:rgba(var(--v-theme-on-surface),.72); }
.bindings h2, .latency-pane .section-tools h2 { font-size:1.08rem; }
.bindings h2 { margin:0 0 14px; }
.binding-row { display:grid; grid-template-columns:minmax(0,1.3fr) 17px minmax(0,1fr) auto; align-items:center; gap:8px; margin:10px 0 0; }
.binding-row :deep(.v-select), .routing-head :deep(.v-select) { min-width:0; }
.binding-row :deep(.v-select__selection-text) { overflow-wrap:anywhere; white-space:normal; line-height:1.35; }
.binding-row :deep(.v-select__selection) { max-width:100%; }
.binding-direction, .binding-del { color:var(--ops-muted); }
.binding-del:hover { color:rgb(var(--v-theme-error)); }
.binding-row, #latency { scroll-margin-top:90px; }
.binding-target { outline:2px solid var(--ui-accent); outline-offset:4px; border-radius:var(--app-control-radius); }
.relay-bill { display:flex; flex-wrap:wrap; align-items:center; gap:10px; margin:0 14px 14px; font-size:.84rem; }
.path-link { margin-inline-start:auto; font-size:.8rem; white-space:nowrap; }
.path-panel { border:1px solid var(--ui-separator); border-radius:10px; overflow:hidden; }
.path-panel + .path-panel { margin-top:12px; }
.path-panel header { display:flex; justify-content:space-between; align-items:center; padding:8px 12px; gap:4px; flex-wrap:wrap; background:rgba(var(--v-theme-primary),.055); font-size:.9rem; overflow-wrap:anywhere; }
.protocol-row { display:grid; grid-template-columns:minmax(105px,1.55fr) repeat(3,minmax(0,1fr)); gap:6px; align-items:center; padding:7px 10px; border-top:1px solid var(--ui-separator); font-size:.84rem; }
.route-name { overflow-wrap:anywhere; font-weight:500; }
.path-panel small { display:block; font-weight:400; opacity:.8; font-size:.735rem; }
.route-name small { margin-top:3px; }
.protocol-cell { padding:4px 2px; text-align:center; font-variant-numeric:tabular-nums; border-radius:7px; overflow-wrap:anywhere; }
.fastest { color:rgb(var(--v-theme-success)); background:rgba(var(--v-theme-success),.08); }
.not-applicable { color:rgba(var(--v-theme-on-surface),.28); }
@container (max-width:455px) {
  .routing-head { grid-template-columns:minmax(0,1fr); gap:4px; }
  .binding-row { grid-template-columns:minmax(0,1fr) auto; row-gap:6px; padding-bottom:10px; border-bottom:1px solid var(--ui-separator); }
  .binding-del { grid-column:2; grid-row:1 / span 2; }
  .binding-direction { display:none; }
  .protocol-row { grid-template-columns:repeat(3,minmax(0,1fr)); gap:4px; }
  .route-name { grid-column:1/-1; display:flex; justify-content:space-between; align-items:center; gap:8px; }
  .protocol-cell { font-size:.8rem; }
}
.network-desk{container-type:inline-size;display:block;color:rgb(var(--v-theme-on-surface));padding-bottom:12px}
.desk-header{margin-bottom:var(--ops-gap)}
.desk-header p,.settings-footer span{color:rgba(var(--v-theme-on-surface),.71);font-size:.88rem}.page-actions,.section-tools{display:flex;align-items:center;gap:8px;flex-wrap:wrap}.section-tools{margin:0 0 12px}.section-tools h2{margin-inline-end:auto;font-size:1.25rem}
.gateway-heading{font-size:1.15rem;margin:20px 0 10px}.gateway-link{display:inline-flex;align-items:center;padding:9px 0;margin-bottom:10px;color:rgb(var(--v-theme-primary))}
.role-note,.desk-panel,.sdwan-settings{background:rgb(var(--v-theme-surface));border:1px solid rgba(var(--v-theme-on-surface),.15);border-radius:18px}.desk-panel{padding:clamp(14px,2vw,24px)}.role-note{padding:8px 14px;display:flex;gap:8px;align-items:center;font-size:.82rem;margin-bottom:12px}.role-note a{margin-inline-start:auto;white-space:nowrap;color:rgb(var(--v-theme-primary))}
.policy-summary{display:flex;flex-wrap:wrap;gap:12px 32px;padding:0 0 15px;margin-bottom:15px;border-bottom:1px solid rgba(var(--v-theme-on-surface),.14)}.policy-summary dt{font-size:.78rem;color:rgba(var(--v-theme-on-surface),.72)}.policy-summary dd{font-size:.93rem;font-weight:650;overflow-wrap:anywhere}.settings-footer{border-top:1px solid rgba(var(--v-theme-on-surface),.14);padding:12px 20px}
@media(max-width:640px){.desk-header--single{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:start}.desk-header--single .page-actions{width:auto}.page-actions{width:100%}.page-actions>button:last-child{margin-inline-start:auto}.desk-header{align-items:flex-start;flex-wrap:wrap}.desk-header>div:first-child{flex:1;min-width:180px}.page-actions{gap:3px}.role-note{align-items:flex-start}}

.sdwan-section { font-size: 1.05rem; margin: 8px 0 12px; }
.sdwan-settings :deep(.v-messages__message) { line-height: 1.45; }
.sdwan-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(316px,100%), 1fr)); gap: 12px; }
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

.fleet-tabs ~ .desk-header { margin-top:16px; }
.members-grid .sdwan-item { container-type:inline-size; }
.relay-sections > * { min-width:0; }
@container (min-width:1040px) {
  .routing-layout:has(.latency-pane) { grid-template-columns:minmax(0,1.06fr) minmax(0,1fr); }
}
@container (min-width:870px) {
  .relay-sections { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:6px; padding:16px 4px; border-top:1px solid var(--ui-separator); font-size:.88rem; }
  .relay-sections:has(.downstream) { grid-template-columns:1fr 1fr 1.16fr; }
  .relay-sections > div { border-inline-start:1px solid var(--ui-separator); }
  .relay-sections dl div:first-child, .relay-sections :deep(.downstream) { border-top:0; }
  .relay-sections :deep(.downstream) { padding-inline-start:18px; padding-top:0; margin-block-end:0 !important; }
  .relay-sections .relay-bill { margin-bottom:0; }
  .relay-sections .sdwan-paths li { padding-block:9px; }
  .members-grid .sdwan-item > header { padding:14px 18px; }
  .members-grid .sdwan-item footer { justify-content:flex-end; padding:4px 12px; }
}
@media(max-width:680px) {
  .page-actions { flex-wrap:wrap; gap:5px; }
  .page-actions .v-btn:not(.v-btn--icon), .section-tools .v-btn { padding-inline:9px !important; font-size:.8rem; }
  .page-actions .v-btn :deep(.v-btn__prepend) { display:none; }
  .section-tools h2 { font-size:1rem; }
  .desk-panel .section-tools h2 { width:100%; }
}


.routing-layout :deep(.v-input--density-compact .v-field) { min-height:50px; }
.routing-layout :deep(.v-input--density-compact .v-field__input) { min-height:48px; font-size:.89rem; }
.bindings .add-binding { margin:14px 0 !important; }
.settings-footer { padding:10px 16px !important; }
.protocol-cell strong { display:block; font-size:.93rem; margin:2px 0; }
.route-name { line-height:1.5; }
.routing-layout .latency-pane .section-tools { margin:0 0 8px; }
.routing-layout .latency-pane .mode-note { margin:0 0 14px; }

</style>
