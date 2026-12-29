<template>
  <nav class="flow-nav" :aria-label="t('flow.nav')">
    <template v-for="(item,i) in stages" :key="item.key">
      <svg v-if="i" viewBox="0 0 80 32" preserveAspectRatio="none" fill="none" aria-hidden="true">
        <path d="M0 5H19C30 5 30 16 40 16S50 27 61 27H80M0 27H19C30 27 30 16 40 16S50 5 61 5H80"/>
        <circle class="flow-dot" cx="4" cy="16" r="2.6"/>
        <path class="flow-thread" d="M0 16H80m-10-5 5 5-5 5"/>
      </svg>
      <router-link :to="item.to" class="stage">
        <span class="stage-icon"><v-icon :icon="item.icon" size="21"/></span>
        <span class="stage-data">
          <span class="stage-title">{{t('flow.'+item.key)}} <b>{{item.count}}</b></span>
          <small>{{item.detail}}</small>
        </span>
      </router-link>
    </template>
  </nav>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import Data from '@/store/modules/data'
const d=Data(),{t}=useI18n()
const stages=computed(()=>{
  const sing=d.config.route?.rules?.length || 0, xr=d.routing?.xray?.length || 0
  const online=new Set(d.onlines?.inbound ?? [])
  return [
    {key:'entry', to:'/inbounds', icon:'mdi-login', count:d.inbounds.length,
      detail:t('flow.entryCount',{n:d.inbounds.filter(e=>online.has(e.tag)).length,m:new Set(d.inbounds.map(e=>e.core_type||'sing-box')).size})},
    {key:'rule', to:'/rules', icon:'mdi-transit-connection-variant', count:sing+xr, detail:t('flow.ruleCount',{n:sing,m:xr})},
    {key:'exit', to:'/outbounds', icon:'mdi-logout', count:d.outbounds.length+d.endpoints.length,
      detail:t('flow.exitCount',{n:d.outbounds.filter(o=>['selector','urltest'].includes(o.type)).length,m:d.endpoints.length})}
  ]
})
</script>

<style scoped>
.flow-nav{ display:grid; grid-template-columns:1fr minmax(20px,8%) 1fr minmax(20px,8%) 1fr; align-items:center;
  padding:5px; background:linear-gradient(106deg,rgba(var(--v-theme-primary),.04),transparent 38%,rgba(var(--v-theme-info),.05)),var(--ui-surface); border:1px solid var(--ui-separator); border-radius:var(--ui-radius-card);
  margin-bottom:var(--ops-gap,18px); box-shadow:var(--ui-shadow); container-type:inline-size; }
.stage{display:flex;align-items:center;justify-content:center;gap:13px;padding:10px 8px;--tone:var(--ui-link);min-width:0;text-decoration:none;color:var(--ui-label);
  border-radius:var(--ui-radius-control);transition:background-color var(--ui-duration); }
@media(hover:hover) and (pointer:fine){.stage:hover{background:var(--ui-control)}.stage:hover .stage-icon{transform:translateY(-1px)}}
.stage:active{transform:scale(.98)}
.stage-icon{transition:transform .16s var(--ui-ease)}
.flow-dot{display:none;fill:var(--ui-link);stroke:none}
@media(prefers-reduced-motion:no-preference){:root:not([data-motion=static]) .flow-dot{display:block;animation:flow 3.8s linear infinite}svg:nth-of-type(2) .flow-dot{animation-delay:-1.9s}}
@keyframes flow{0%{transform:translateX(0);opacity:0}8%,42%{opacity:.96}50%,100%{opacity:0;transform:translateX(70px)}}
.stage:first-child{--tone:var(--mint)}
.stage:last-child{--tone:var(--violet)}
.stage.router-link-exact-active{background:linear-gradient(110deg,color-mix(in srgb,var(--tone) 13%,transparent),color-mix(in srgb,var(--tone) 4%,transparent));color:var(--tone);box-shadow:inset 0 0 0 1px color-mix(in srgb,var(--tone) 24%,transparent)}
.stage-icon{width:38px;height:38px;display:grid;place-items:center;border-radius:12px;color:var(--tone);background:color-mix(in srgb,var(--tone) 9%,transparent)}
.router-link-exact-active .stage-icon{color:var(--ui-bg);background:var(--tone);box-shadow:0 3px 15px color-mix(in srgb,var(--tone) 17%,transparent)}
.stage-data{display:grid;gap:2px;min-width:0}
.stage-title{display:flex;align-items:baseline;gap:10px;font-weight:600;font-size:.95rem}
.stage b{font-size:1.24rem;line-height:1.25;letter-spacing:-.03em;font-variant-numeric:tabular-nums}
.stage small{font-size:.76rem;color:var(--ui-secondary)}
svg{width:100%;height:32px;stroke:var(--ui-separator);stroke-width:1.5}
.flow-thread{stroke:var(--ui-accent);opacity:.65}
:dir(rtl) svg{transform:scaleX(-1)}
@container (max-width:780px){.stage-icon{display:none}.stage{gap:5px}.stage-data{justify-items:center}.stage-title{gap:6px}}
@container (max-width:580px){.stage small{display:none}.stage-title{font-size:.825rem;flex-wrap:wrap;justify-content:center;gap:3px 6px}.stage b{font-size:1rem}.stage{padding:11px 3px}svg{height:22px}}
</style>
