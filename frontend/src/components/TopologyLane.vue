<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import type {Row,TopoNode} from '@/utils/topology'

const props=defineProps<{rows:Row[]; nodes:Record<string,TopoNode>; selected:string; reveal:boolean}>()
defineEmits<{select:[id:string]; edit:[row:Row,leg:number]}>()
const {t}=useI18n()
const first=computed(()=>props.rows[0])
const branched=computed(()=>first.value.nodes.length===3)
const ends=computed(()=>[first.value.nodes[0],first.value.nodes.at(-1)!])
const icons={entry:'mdi-access-point-network',exit:'mdi-map-marker-outline',server:'mdi-server-outline',local:'mdi-lan-connect',external:'mdi-cloud-outline'}
const title=(id:string)=>id==='local'?t('topo.local'):props.nodes[id]?.label||id
const matches=(p:Row)=>!props.selected || p.nodes.includes(props.selected)
const muted=computed(()=>!props.rows.some(matches))
const tag=(p:Row)=>p.kind==='manual'?p.legs[0].meta?.level:p.kind
const busy=(p:Row)=>p.state==='backup' && p.active!=null && p.limit && p.active>=p.limit*.9
const wireClass=(p:Row,side:number)=>({
  [p.state]:true, busy:busy(p), live:!!p.entry_active && !['stale','disabled'].includes(p.state),
  hiddenWire:p.legs[side].meta?.hidden, quiet:!matches(p), highlighted:!!props.selected && matches(p)
})
function curve(i:number) {
  const end=100*(i+.5)/props.rows.length
  return 'M0 50 C48 50 52 '+end+' 100 '+end
}
</script>

<template>
  <article class="lane" :class="{muted, pair:!branched}">
    <div class="lane-heading">
      <span>{{ t('topo.'+tag(first)) }}</span>
      <span v-if="first.noAnswer" class="warn">{{t('topo.noAnswer')}}</span>
      <span v-if="first.group"><bdi>{{ first.group }}</bdi></span>
      <span v-if="first.kind==='manual' && first.state!=='manual'" class="warn">{{t('topo.'+first.state)}}</span>
      <span v-if="first.kind==='manual' && first.legs[0].meta?.note">{{ first.legs[0].meta.note }}</span>
    </div>
    <div class="flow" dir="ltr" :class="{stack:rows.length>2}">
      <template v-for="(id,side) in ends" :key="id">
        <button class="node" :class="['end'+side, nodes[id]?.kind]" :aria-pressed="selected===id" :title="title(id)" @click="$emit('select',id)">
          <span class="icon"><v-icon :icon="icons[nodes[id]?.kind||'external']" size="20"/></span>
          <span class="copy">
            <small v-if="nodes[id]?.kind==='server'">{{t(nodes[id].online?'topo.online':'topo.offline')}}<template v-if="nodes[id].online"> · CPU {{(nodes[id].cpu||0).toFixed(0)}}% · RAM {{(nodes[id].memory||0).toFixed(0)}}%</template></small>
            <small v-else>{{t('topo.'+(nodes[id]?.kind||'missing'))}}<template v-if="nodes[id]?.protocol && !(first.kind==='pool' && !side)"> · {{nodes[id].protocol?.toUpperCase()}}</template></small>
            <b v-if="nodes[id]?.protocol==='DNS'" dir="ltr">{{title(id).split(':')[0]}}<wbr><span class="port">:{{title(id).split(':')[1]}}</span></b>
            <b v-else dir="auto">{{title(id)}}</b>
            <small v-if="side && first.connect_ms!=null" dir="ltr">TCP · {{first.connect_ms ? first.connect_ms+' ms' : t('topo.failed')}}</small>
          </span>
        </button>
        <div v-if="branched || !side" :class="['channel','wire'+side]">
          <svg class="wire" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
            <g v-for="(p,i) in rows" :key="p.id" :class="wireClass(p,side)">
              <template v-if="reveal || !p.legs[side].meta?.hidden">
                <template v-for="layer in p.entry_active && !['stale','disabled'].includes(p.state)?2:1" :key="layer">
                  <path class="across" :class="{pulse:layer===2}" :d="curve(i)" :transform="side?'translate(100 0) scale(-1 1)':undefined"/>
                  <path class="down" :class="{pulse:layer===2}" :d="curve(i)" :transform="side?'matrix(0 -1 1 0 0 100)':'matrix(0 1 1 0 0 0)'"/>
                </template>
              </template>
            </g>
          </svg>
        </div>
      </template>
      <div v-if="branched" class="branches">
        <button v-for="p in rows" :key="p.id" class="node via" :class="{quiet:!matches(p)}"
          :aria-pressed="selected===p.nodes[1]" :title="title(p.nodes[1])" @click="$emit('select',p.nodes[1])">
          <span class="copy">
            <b dir="auto"><v-icon icon="mdi-server-network" size="16"/> {{title(p.nodes[1])}}</b>
            <small class="status" :class="p.state">{{t('topo.'+p.state)}} {{p.family}} <template v-if="p.rtt_ms"> · {{p.rtt_ms}} ms</template></small>
          </span>
          <span v-if="p.kind==='pool' && p.entry_active!=null" class="load" :title="t('topo.activeTip')">{{t('topo.active')}} · {{p.entry_active}}</span>
          <span v-if="p.active!=null" class="load" :class="{busy:p.limit && p.active>=p.limit*.9}" :title="t('topo.capacity')">{{p.active}} / {{p.limit}}
            <span v-if="p.limit" class="meter"><i :style="{width:Math.min(100,p.active/p.limit*100)+'%'}"/></span>
          </span>
          <span v-if="reveal || !p.legs[0].meta?.hidden" class="arrow" :class="wireClass(p,0)"/>
        </button>
      </div>
      <button v-else class="mid-label" :class="first.state" @click="$emit('edit',first,0)">
        {{ t('topo.'+first.state) }}<template v-if="first.rtt_ms"> · {{first.rtt_ms}} ms</template>
        <v-icon icon="mdi-chevron-right" size="14"/>
      </button>
      <span v-if="reveal || rows.some(p=>!p.legs.at(-1)?.meta?.hidden)" class="arrow arrival"/>
    </div>
    <template v-if="first.kind!=='manual'">
      <template v-for="p in rows" :key="p.id">
        <template v-for="(leg,i) in p.legs" :key="leg.id">
          <button v-if="leg.meta && (reveal || !leg.meta.hidden)" class="annotation" @click="$emit('edit',p,i)">
            <v-icon :icon="leg.meta.hidden?'mdi-eye-off-outline':'mdi-note-text-outline'" size="14"/>
            <bdi>{{title(leg.from)}} → {{title(leg.to)}}</bdi> · {{t('topo.'+(leg.meta.level||'custom'))}} {{leg.meta.note}}
          </button>
        </template>
      </template>
    </template>
  </article>
</template>

<style scoped>
button{appearance:none;font-family:inherit;cursor:pointer;border:0;margin:0}
.down{display:none}
.busy .meter i{background:var(--tp-warn)}
.load.busy,.wire .busy,.degraded{color:var(--tp-warn)}

.lane{padding:18px 22px 21px;transition:opacity .22s ease-out}
.lane+.lane{border-top:1px solid var(--ui-separator)}
.lane-heading{font-size:12px;font-weight:500;display:flex;align-items:center;gap:10px;color:var(--ui-secondary);margin-bottom:10px;overflow-wrap:anywhere}
.lane-heading span+span{padding-inline-start:10px;border-inline-start:1px solid var(--ui-separator)}
.flow{display:grid;grid-template-columns:24% 10% 32% 10% 24%;position:relative;align-items:center}
.flow>*{grid-row:1}
.node::before,.mid-label::before,.annotation::before{background:none}
.port{white-space:nowrap}
.annotation{display:block;color:var(--ui-link);text-align:start;background:none;font-size:12px;line-height:1.5;margin-top:8px;padding:4px 0;overflow-wrap:anywhere}
.annotation:hover{text-decoration:underline}
.node{position:relative;display:flex;align-items:center;text-align:start;gap:10px;width:100%;padding:12px;min-width:0;color:var(--ui-label);background:var(--ui-control);border:1px solid var(--ui-separator);border-radius:12px;min-height:74px;transition:background-color .22s ease-out,transform .2s ease-out,border-color .2s ease-out,opacity .2s ease-out}
.node:hover,.node[aria-pressed=true],.node:focus-visible{border-color:var(--ui-accent);background:color-mix(in srgb,var(--ui-accent) 8%,var(--ui-surface))}
.node:active{transform:scale(.98)}
.icon{flex:none;display:grid;place-items:center;border-radius:10px;width:34px;height:34px;color:var(--ui-link);background:color-mix(in srgb,currentColor 9%,var(--ui-surface))}
.exit .icon{color:var(--tp-ok)}
.external .icon{color:var(--tp-manual)}
.copy{display:grid;gap:3px;min-width:0}
.copy b{font-size:14px;line-height:1.4;font-weight:600;overflow-wrap:anywhere}
.copy small,.load{font-size:12px;color:var(--ui-secondary);line-height:1.45;overflow-wrap:anywhere}
.end0{grid-column:1}
.end1{grid-column:5}
.branches{grid-column:3;display:grid;grid-auto-rows:1fr;gap:12px;padding:6px 0}
.via{justify-content:space-between;background:var(--ui-surface);min-height:72px;gap:5px;padding:10px 14px}
.load{flex:none;font-variant-numeric:tabular-nums;text-align:right}
.meter{width:100%;height:4px;display:block;border-radius:4px;margin-top:5px;overflow:hidden;background:var(--ui-separator)}
.meter i{display:block;height:100%;background:var(--ui-accent)}
.channel{position:relative;align-self:stretch;min-width:0}
.wire{position:absolute;inset:0;width:100%;height:100%;pointer-events:none;overflow:visible;align-self:stretch;color:var(--ui-tertiary)}
.wire0{grid-column:2}
.wire1{grid-column:4}
.wire path{fill:none;stroke:currentColor;stroke-width:1.6;stroke-dasharray:5 5;vector-effect:non-scaling-stroke}
.wire .selected path,.wire .preferred path,.wire .configured path,.wire .available path{stroke-dasharray:none}
.wire .highlighted path{stroke-width:2.6}
.wire .hiddenWire path{stroke-dasharray:1 5;opacity:.55}
.wire .live path.pulse{stroke:var(--tp-ok);stroke-dasharray:5 23;stroke-width:2.8;animation:flow 1.6s linear infinite}
.wire1 .live path.pulse{animation-direction:reverse}
@keyframes flow{to{stroke-dashoffset:-28}}
.arrow{position:absolute;left:-6px;top:calc(50% - 4px);border-left:6px solid currentColor;border-top:4px solid transparent;border-bottom:4px solid transparent;color:var(--ui-tertiary)}
.arrival{left:auto;right:24%}
.pair .flow{grid-template-columns:34% 32% 34%}
.pair .end1{grid-column:3}
.pair .arrival{right:34%}
.mid-label{grid-column:2;position:relative;justify-self:center;background:var(--ui-surface);padding:6px;max-width:94%;color:var(--ui-link);font-size:12px;line-height:1.45;border-radius:9px}
.mid-label:hover{background:var(--ui-control)}
.selected,.preferred,.configured,.status.selected,.status.preferred,.status.configured{color:var(--ui-link)}
.online,.available,.status.available{color:var(--tp-ok)}
.warn,.affected,.failed,.offline,.missing,.status.failed,.status.offline{color:var(--tp-fail)}
.manual{color:var(--tp-manual)}
.full,.stale,.status.full,.status.stale{color:var(--tp-warn)}
.muted,.quiet{opacity:.38}
.muted .quiet,.lane:focus-within,.lane:hover{opacity:1}
@container (max-width:820px){
 .lane{padding:16px}.node{padding:9px;gap:4px}.icon{display:none}.via{flex-direction:column;align-items:flex-start;justify-content:center}.load{font-size:11px}.meter{display:none}
}
@container (max-width:560px){
 .lane{padding:14px 12px}.lane-heading{flex-wrap:wrap;gap:5px}
 .flow,.pair .flow{grid-template-columns:minmax(0,1fr);grid-template-rows:auto 26px auto 26px auto}
 .flow>*{grid-column:1!important}.end0{grid-row:1}.end1{grid-row:5}
 .node{min-height:54px;padding:8px 10px;gap:8px}.icon{display:grid;width:30px;height:30px}
 .copy b{font-size:13px}.copy small{font-size:11px}
 .wire0{grid-row:2}.wire1{grid-row:4}.down{display:block}.across{display:none}
 .branches{grid-row:3;display:flex;gap:8px;padding:0 4px}.via{flex:1;gap:3px}
 .arrow,.arrival,.pair .arrival{top:-6px;right:auto;left:calc(50% - 4px);transform:rotate(90deg)}
 .arrival{grid-row:5}
 .pair .flow{grid-template-rows:auto 11px auto 11px auto}
 .pair .channel{grid-row:2/5}.mid-label{grid-row:3}
 .stack .branches{display:grid;grid-template-columns:repeat(2,minmax(0,1fr))}
 .stack .wire,.stack .arrow{display:none}
 .stack .via:before{inset:auto;content:'↓';color:var(--ui-secondary);position:absolute;right:6px;top:4px}
 .stack .via{padding-inline-end:17px}
}
@media(prefers-reduced-motion:reduce){.wire .live path.pulse{animation:none}.node,.lane{transition:none}.node:active{transform:none}}
</style>
