<template>
  <div class="network-overview">
    <div class="net-metrics">
      <router-link v-for="m in metrics" :key="m.key" :to="m.to" class="net-metric">
        <span><v-icon :icon="m.icon" size="17" />{{ $t('net.'+m.key) }}</span>
        <strong>{{ m.n }}<small v-if="m.key==='relaysOnline'" dir="ltr"> / {{ state.members.length }}</small></strong>
      </router-link>
    </div>

    <div class="net-split">
      <section class="path-map">
        <header><div><span class="panel-kicker"><v-icon icon="mdi-routes" size="17" aria-hidden="true"/></span><h2><router-link to="/topology">{{ $t('topo.title') }} <v-icon icon="mdi-chevron-right" size="16"/></router-link></h2></div>
          <span class="map-status"><svg width="6" height="6" viewBox="0 0 6 6" aria-hidden="true"><circle cx="3" cy="3" r="3" :fill="mapStatus==='available'?'rgb(var(--v-theme-success))':'currentColor'"/></svg>{{ $t('net.'+mapStatus) }}</span>
        </header>
        <label v-if="bindings.length" class="map-chooser"><span>{{ $t('net.viewEntry') }}</span>
          <select v-model.number="selectedId"><option v-for="b in bindings" :key="b.inbound_id" :value="b.inbound_id">{{ entryName(b) }}</option></select>
        </label>
        <div class="map-flow">
          <div class="map-end"><span class="map-icon"><v-icon icon="mdi-access-point-network" size="24"/></span><small>{{ $t('net.entry') }}</small><strong dir="auto">{{ binding ? entryName(binding) : $t('net.unbound') }}</strong></div>
          <svg class="wire" viewBox="0 0 72 112" preserveAspectRatio="none" aria-hidden="true"><path :d="drawTwo?'M0 56 H14 C39 56 31 27 55 27 H72 M14 56 C39 56 31 85 55 85 H72':'M0 56H72'"/></svg>
          <div class="map-middle">
            <div v-for="r in mapRelays" :key="r.node_id" class="map-relay">
              <v-icon icon="mdi-server-network" size="17"/><div><strong dir="auto">{{ r.name }}</strong><small>{{ r.rtt!=null ? (state.settings.mode==='split'?'TCP ':'')+r.rtt+' ms' : $t('net.noRTT') }}</small></div>
            </div>
            <template v-if="!mapRelays.length"><div v-for="n in [1,2]" :key="n" class="map-relay map-placeholder"><v-icon icon="mdi-server-outline" size="17"/><div><strong>{{ $t('net.relaySlot',{n}) }}</strong><small>{{ $t('net.notJoined') }}</small></div></div></template>
          </div>
          <svg class="wire" viewBox="0 0 72 112" preserveAspectRatio="none" aria-hidden="true"><path :d="drawTwo?'M0 27 H15 C41 27 33 56 58 56 H72 M0 85 H15 C41 85 33 56 58 56':'M0 56H72'"/></svg>
          <div class="map-end"><span class="map-icon map-icon--exit"><v-icon icon="mdi-map-marker-outline" size="24"/></span><small>{{ $t('net.fixed') }}</small><strong dir="auto">{{ binding ? exitName(binding) : $t('net.unbound') }}</strong></div>
        </div>
        <footer><v-icon icon="mdi-information-outline" size="15"/>{{ $t(!bindings.length?'net.mapEmpty':'net.mapHint') }}<span v-if="rows.length>2"> · {{ $t('net.shown',{n:rows.length}) }}</span></footer>
      </section>

      <section class="launch-card">
        <template v-if="binding && state.settings.enabled && rows.some(r=>r.rtt!=null)">
          <span class="panel-kicker"><v-icon icon="mdi-speedometer" size="17" aria-hidden="true"/></span><h2>{{ $t(state.settings.mode==='split'?'net.tcpRank':'net.rank') }}</h2>
          <p class="rank-note">{{ $t(state.settings.mode==='split'?'net.tcpNote':'net.rankHint') }}</p>
          <ol class="ranked"><li v-for="(r,i) in rows.slice(0,3)" :key="r.node_id">
            <span class="step-badge">{{ i+1 }}</span><div><strong dir="auto">{{ r.name }}</strong><small>{{ $t('net.'+landingStatus(state,binding.outbound_id,r.node_id)) }}</small></div><b>{{ r.rtt!=null?r.rtt+' ms':'—' }}</b>
          </li></ol>
        </template><template v-else><span class="panel-kicker"><v-icon icon="mdi-tune-variant" size="17" aria-hidden="true"/></span><h2>{{ $t('net.setup') }}</h2>
        <ol><li v-for="(s,i) in steps" :key="s.to"><router-link :to="s.to">
          <span class="step-badge" :class="{done:s.done}"><v-icon v-if="s.done" icon="mdi-check" size="17"/><template v-else>{{ i+1 }}</template></span>
          <div><strong>{{ $t('net.'+s.label) }}</strong><small>{{ $t('net.'+s.hint) }}</small></div><v-icon icon="mdi-chevron-right" size="18"/>
        </router-link></li></ol></template>
      </section>
    </div>

    <div class="net-details">
      <section class="net-card"><header><h2>{{ $t('net.capacity') }}</h2><router-link to="/sdwan/relays">{{ $t('net.relays') }} <v-icon icon="mdi-chevron-right" size="15"/></router-link></header>
        <p v-if="!rows.length" class="net-empty"><v-icon icon="mdi-server-network" size="24"/>{{ $t('net.emptyRelays') }}</p>
        <ul v-else class="net-list"><li v-for="r in rows" :key="r.node_id"><div><b dir="auto">{{ r.name }}</b><small>{{ $t(r.online?'online':'agent.offline') }}</small></div><div class="capacity-meter">
          <span>{{ r.active??'—' }} / {{ state.settings.relay_limit }}</span><svg viewBox="0 0 100 4" preserveAspectRatio="none" aria-hidden="true"><rect width="100" height="4" class="track"/><rect :width="Math.min(100,100*(r.active??0)/Math.max(1,state.settings.relay_limit))" height="4"/></svg></div></li></ul>
      </section>
      <section class="net-card"><header><h2>{{ $t('net.lines') }}</h2><router-link to="/sdwan/landings">{{ $t('net.manage') }} <v-icon icon="mdi-chevron-right" size="15"/></router-link></header>
        <p v-if="!bindings.length" class="net-empty"><v-icon icon="mdi-routes" size="24"/>{{ $t('net.emptyBindings') }}</p>
        <ul v-else class="net-list"><li v-for="b in bindings" :key="b.inbound_id"><div><router-link class="binding-name" :to="{path:'/sdwan/landings',query:{entry:b.inbound_id}}"><bdi>{{ entryName(b) }}</bdi></router-link><small>{{ $t('net.fixed') }} · <bdi>{{ exitName(b) }}</bdi></small></div><span class="line-state" :class="{ok:landingStatus(state,b.outbound_id)==='available'}">{{ $t('net.'+landingStatus(state,b.outbound_id)) }}</span></li></ul>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import {computed,ref,watch} from 'vue'
import {landingStatus,relayRows,type NetworkState,type Binding} from '@/utils/networkOverview'
const props=defineProps<{state:NetworkState}>()
const bindings=computed(()=>props.state.settings.landings??[])
const selectedId=ref<number>()
watch(bindings,v=>{if(!v.some(b=>b.inbound_id===selectedId.value))selectedId.value=v[0]?.inbound_id},{immediate:true})
const binding=computed(()=>bindings.value.find(b=>b.inbound_id===selectedId.value))
const entryName=(b:Binding)=>props.state.landing_entries?.find(e=>e.id===b.inbound_id)?.tag??('#'+b.inbound_id)
const exitName=(b:Binding)=>props.state.landing_exits?.find(e=>e.id===b.outbound_id)?.tag??('#'+b.outbound_id)
const rows=computed(()=>relayRows(props.state,binding.value?.outbound_id))
const mapRelays=computed(()=>rows.value.slice(0,2))
const drawTwo=computed(()=>mapRelays.value.length!==1)
const mapStatus=computed(()=>binding.value?landingStatus(props.state,binding.value.outbound_id):'unbound')
const metrics=computed(()=>[
  {key:'entries',n:props.state.landing_entries?.length??0,icon:'mdi-access-point-network',to:'/inbounds'},
  {key:'relaysOnline',n:props.state.members.filter(m=>m.online).length,icon:'mdi-server-network',to:'/sdwan/relays'},
  {key:'exits',n:props.state.landing_exits?.length??0,icon:'mdi-map-marker-outline',to:'/outbounds'},
  {key:'lines',n:bindings.value.length,icon:'mdi-routes',to:'/sdwan/landings'},
])
const steps=computed(()=>[
  {label:'join',hint:'joinHint',to:'/sdwan/relays',done:props.state.members.length>=2},
  {label:'addExit',hint:'exitHint',to:'/outbounds',done:!!props.state.landing_exits?.length},
  {label:'bind',hint:'bindHint',to:'/sdwan/landings',done:bindings.value.length>0&&props.state.settings.enabled},
])
</script>

<style scoped>
.network-overview{--edge:rgba(var(--v-theme-on-surface),.14);--quiet:rgba(var(--v-theme-on-surface),.72);--paper:rgb(var(--v-theme-surface));display:grid;gap:18px}
.network-overview h2{font-size:clamp(17px,2vw,22px);line-height:1.25;font-weight:650;letter-spacing:-.025em}
.net-metrics,.net-card,.launch-card{background:var(--paper);border:1px solid var(--edge);border-radius:20px}
.net-metrics{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));overflow:hidden}.net-metric{min-width:0;color:inherit;text-decoration:none;padding:16px clamp(12px,2vw,26px);display:grid;gap:5px}.net-metric+.net-metric{border-inline-start:1px solid var(--edge)}.net-metric span{display:flex;align-items:center;gap:7px;font-size:.83rem;color:var(--quiet)}.net-metric span i{color:rgb(var(--v-theme-primary))}.net-metric strong{font-size:clamp(24px,2.5vw,36px);line-height:1.2;font-variant-numeric:tabular-nums;letter-spacing:-.035em}.net-metric small{font-size:.86rem;color:var(--quiet);letter-spacing:0}
.net-split,.net-details{display:grid;grid-template-columns:minmax(0,1.9fr) minmax(245px,1fr);gap:18px}.net-details{grid-template-columns:repeat(2,minmax(0,1fr))}
.path-map,.launch-card,.net-card{padding:clamp(16px,2.1vw,26px);min-width:0}
.panel-kicker{display:block;font:600 10px/1.5 ui-monospace,monospace;letter-spacing:.12em;color:var(--quiet);margin-bottom:8px}
.path-map{display:flex;flex-direction:column;border:1px solid var(--edge);border-radius:var(--app-surface-radius,16px);background:rgb(var(--v-theme-surface));color:var(--ui-label);overflow:hidden}
.path-map .panel-kicker{color:var(--quiet)}.path-map header,.net-card header{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap}.map-status,.line-state{display:inline-flex;align-items:center;gap:7px;font-size:.76rem;font-weight:600;border-radius:20px;padding:3px 10px}.map-status{border:1px solid var(--edge);color:var(--quiet)}
.map-chooser{display:flex;align-items:center;gap:7px;margin-top:12px;font-size:.79rem;color:var(--quiet)}.map-chooser select{font:inherit;appearance:auto;background:var(--ui-control);color:var(--ui-label);max-width:66%;border:1px solid var(--edge);border-radius:6px;padding:2px 5px}
.map-flow{display:grid;grid-template-columns:minmax(0,1fr) minmax(15px,.42fr) minmax(0,1.15fr) minmax(15px,.42fr) minmax(0,1fr);align-items:center;flex:1;margin:20px 0;direction:ltr}.map-end,.map-relay{border:1px solid var(--edge);border-radius:12px;min-width:0;background:var(--ui-control)}.map-end{padding:12px 8px;display:grid;justify-items:center;text-align:center;gap:3px}.map-icon{display:grid;place-items:center;color:var(--ui-link);margin-bottom:4px}.map-icon--exit{color:var(--ui-link)}.map-end small,.map-relay small{font-size:11px;color:var(--quiet)}.map-end strong,.map-relay strong{font-size:13px;overflow-wrap:anywhere;line-height:1.35}.map-middle{display:grid;gap:7px}.map-relay{min-height:51px;display:flex;align-items:center;gap:7px;padding:5px 10px}.map-relay div{display:grid;min-width:0}.map-relay>.v-icon{color:var(--ui-link)}.map-placeholder{border-style:dashed;background:var(--ui-control)}.wire{width:100%;height:112px;fill:none;stroke:var(--ui-link);stroke-width:1.5}.wire path{vector-effect:non-scaling-stroke}.path-map footer{border-top:1px solid var(--edge);padding-top:10px;line-height:1.45;color:var(--quiet);font-size:.76rem}.path-map footer i{margin-inline-end:5px}
.rank-note{font-size:.8rem;color:var(--quiet);margin-top:5px}.ranked li{display:flex;align-items:center;gap:10px;min-height:54px}.ranked li>div{min-width:0;flex:1}.ranked li>b{white-space:nowrap;font:600 .88rem ui-monospace,monospace;color:rgb(var(--v-theme-primary))}.launch-card ol,.net-list{list-style:none;padding:0}.launch-card ol{margin-top:9px}.launch-card li+li,.net-list li+li{border-top:1px solid var(--edge)}.launch-card a,.net-card header a{color:inherit;text-decoration:none}.launch-card a{display:flex;align-items:center;gap:10px;min-height:56px;padding:7px 0}.launch-card a>div{flex:1}.launch-card strong,.launch-card small,.net-list b,.net-list small{display:block;overflow-wrap:anywhere}.launch-card strong,.net-list b{font-size:.91rem}.launch-card small,.net-list small{font-size:.77rem;color:var(--quiet)}.step-badge{display:grid;place-items:center;flex:0 0 29px;height:29px;border:1px solid var(--edge);border-radius:9px;font:600 12px ui-monospace,monospace}.done,.line-state.ok{color:rgb(var(--v-theme-primary));background:rgba(var(--v-theme-primary),.13)}
.binding-name{display:inline-block;text-decoration:none;color:inherit;font-weight:650;font-size:.91rem;overflow-wrap:anywhere}.binding-name:hover{text-decoration:underline}.net-card header a{font-size:.8rem;color:rgb(var(--v-theme-primary));padding:5px 0}.net-empty{color:var(--quiet);font-size:.87rem;display:flex;gap:12px;align-items:center;padding:18px 0 3px}.net-list{margin-top:10px}.net-list li{display:flex;justify-content:space-between;align-items:center;padding:10px 0;gap:8px}.net-list li>div:first-child{min-width:0}.capacity-meter{display:grid;justify-items:end;gap:4px;font:600 .8rem ui-monospace,monospace}.capacity-meter svg{width:76px;height:4px;fill:rgb(var(--v-theme-primary))}.capacity-meter .track{fill:rgba(var(--v-theme-on-surface),.13)}.line-state{color:var(--quiet);background:rgba(var(--v-theme-on-surface),.07);text-align:center}
.network-overview :focus-visible{outline:2px solid currentColor;outline-offset:-3px}.map-chooser select:focus-visible{outline-offset:2px}
@media(hover:hover){.net-metric:hover,.launch-card a:hover{background:rgba(var(--v-theme-primary),.045)}.net-card header a:hover{text-decoration:underline}}
@media(max-width:900px){.net-split{grid-template-columns:minmax(0,1.6fr) minmax(200px,1fr)}}
@media(max-width:760px){.net-split,.net-details{grid-template-columns:minmax(0,1fr)}.net-metrics{grid-template-columns:repeat(2,minmax(0,1fr))}.net-metric:nth-child(3){border-inline-start:0}.net-metric:nth-child(n+3){border-top:1px solid var(--edge)}.network-overview,.net-split,.net-details{gap:12px}}
@media(max-width:440px){.path-map{padding:15px}.map-flow{grid-template-columns:minmax(0,1fr) 10px minmax(0,1.18fr) 10px minmax(0,1fr)}.map-relay{padding:5px;gap:4px}.map-relay>.v-icon{display:none}.map-middle strong,.map-end strong{font-size:12px}.map-end{padding:9px 3px}.net-metric{padding:12px}}
</style>
