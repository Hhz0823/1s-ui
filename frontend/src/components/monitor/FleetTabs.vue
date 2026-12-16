<template>
  <nav class="fleet-tabs" :aria-label="$t('net.fleet')">
    <router-link to="/agents"><v-icon icon="mdi-monitor-dashboard" size="18"/>{{ $t('pages.agents') }}</router-link>
    <router-link to="/sdwan/relays"><v-icon icon="mdi-server-network" size="18"/>{{ $t('net.relays') }}</router-link>
    <router-link to="/proxy-monitors"><v-icon icon="mdi-pulse" size="18"/>{{ $t('pages.proxyMonitors') }}</router-link>
  </nav>
</template>
<style scoped>
.fleet-tabs{display:flex;gap:4px;flex-wrap:wrap;margin:0;border-bottom:1px solid rgba(var(--v-theme-on-surface),.14)}
.fleet-tabs a{display:flex;align-items:center;gap:7px;padding:9px 14px 11px;text-decoration:none;color:rgba(var(--v-theme-on-surface),.72);border-bottom:2px solid transparent;font-size:.91rem}
.fleet-tabs .router-link-active{color:rgb(var(--v-theme-primary));border-color:currentColor;font-weight:600}
.fleet-tabs a:hover{color:var(--ui-link)}
@media(max-width:600px){.fleet-tabs a{padding:9px 4px;gap:3px;font-size:.79rem}.fleet-tabs{justify-content:space-between}.fleet-tabs i{display:none}}
</style>
