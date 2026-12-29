<template>
  <header class="core-config-heading">
    <span v-if="dirty" role="status" class="list-unsaved">{{ $t('list.unsaved') }}</span>
    <v-btn color="primary" prepend-icon="mdi-content-save-outline" @click="saveConfig" :loading="loading" :disabled="!dirty">
      {{ $t('actions.save') }}
    </v-btn>
  </header>
  <v-expansion-panels v-model="sections" multiple flat class="core-config">
    <v-expansion-panel>
      <v-expansion-panel-title>
        <v-icon icon="mdi-text-box-outline" size="21"/>
        <b>{{ $t('basic.log.title') }}</b>
        <small>{{ appConfig.log.level }}</small>
        <span class="feature-state" :class="{on:!appConfig.log.disabled}">{{ $t(!appConfig.log.disabled ? 'monitorApp.enabled' : 'monitorApp.disabled') }}</span>
      </v-expansion-panel-title>
      <v-expansion-panel-text>
        <v-row>
          <v-col cols="12" sm="6" lg="4">
            <v-switch v-model="appConfig.log.disabled" color="primary" :label="$t('disable')" hide-details></v-switch>
          </v-col>
          <v-col cols="12" sm="6" lg="4">
            <v-select
              hide-details
              :label="$t('basic.log.level')"
              :items="levels"
              clearable
              @click:clear="delete appConfig.log.level"
              v-model="appConfig.log.level">
            </v-select>
          </v-col>
          <v-col cols="12" sm="6" lg="4">
            <v-text-field
              v-model="appConfig.log.output"
              hide-details
              :label="$t('basic.log.output')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4">
            <v-switch v-model="appConfig.log.timestamp" color="primary" :label="$t('basic.log.timestamp')" hide-details></v-switch>
          </v-col>
        </v-row>
      </v-expansion-panel-text>
    </v-expansion-panel>
    <v-expansion-panel>
      <v-expansion-panel-title>
        <v-icon icon="mdi-clock-outline" size="21"/>
        <b>NTP</b>
        <small>{{ enableNtp ? appConfig.ntp?.server : '' }}</small>
        <span class="feature-state" :class="{on:enableNtp}">{{ $t(enableNtp ? 'monitorApp.enabled' : 'monitorApp.disabled') }}</span>
      </v-expansion-panel-title>
      <v-expansion-panel-text>
        <v-row>
          <v-col cols="12" sm="6" lg="4">
            <v-switch v-model="enableNtp" color="primary" :label="$t('enable')" hide-details></v-switch>
          </v-col>
          <v-col cols="12" sm="6" lg="4" v-if="appConfig.ntp?.enabled">
            <v-text-field
              v-model="appConfig.ntp.server"
              hide-details
              :label="$t('out.addr')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4" v-if="appConfig.ntp?.enabled">
            <v-text-field
              v-model.number="appConfig.ntp.server_port" min="1" max="65535"
              hide-details
              type="number"
              clearable
              @click:clear="delete appConfig.ntp?.server_port"
              :label="$t('out.port')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4" v-if="appConfig.ntp?.enabled">
            <v-text-field
              v-model.trim="appConfig.ntp.interval" placeholder="30m" hide-details
              clearable @click:clear="delete appConfig.ntp?.interval"
              :label="$t('ruleset.interval')"
            ></v-text-field>
          </v-col>
        </v-row>
        <Dial :dial="appConfig.ntp" v-if="appConfig.ntp?.enabled" />
      </v-expansion-panel-text>
    </v-expansion-panel>
    <v-expansion-panel>
      <v-expansion-panel-title>
        <v-icon icon="mdi-database-outline" size="21"/>
        <b>{{ $t('fleet.cacheFile') }}</b>
        <small>{{ enableCacheFile ? appConfig.experimental.cache_file?.cache_id : '' }}</small>
        <span class="feature-state" :class="{on:enableCacheFile}">{{ $t(enableCacheFile ? 'monitorApp.enabled' : 'monitorApp.disabled') }}</span>
      </v-expansion-panel-title>
      <v-expansion-panel-text>
        <v-row>
          <v-col cols="12" sm="6" lg="4">
            <v-switch v-model="enableCacheFile" color="primary" :label="$t('enable')" hide-details></v-switch>
          </v-col>
          <v-col cols="12" sm="6" lg="4" v-if="appConfig.experimental.cache_file">
            <v-text-field
              v-model="appConfig.experimental.cache_file.path"
              hide-details
              :label="$t('transport.path')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4" v-if="appConfig.experimental.cache_file">
            <v-text-field
              v-model="appConfig.experimental.cache_file.cache_id"
              hide-details
              label="Cache ID"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4" v-if="appConfig.experimental.cache_file">
            <v-switch v-model="appConfig.experimental.cache_file.store_fakeip"
              color="primary"
              :label="$t('basic.exp.storeFakeIp')"
              hide-details></v-switch>
          </v-col>
        </v-row>
      </v-expansion-panel-text>
    </v-expansion-panel>
    <v-expansion-panel>
      <v-expansion-panel-title>
        <v-icon icon="mdi-api" size="21"/>
        <b>Clash API</b>
        <small>{{ appConfig.experimental.clash_api?.external_controller }}</small>
        <span class="feature-state" :class="{on:enableClashApi}">{{ $t(enableClashApi ? 'monitorApp.enabled' : 'monitorApp.disabled') }}</span>
      </v-expansion-panel-title>
      <v-expansion-panel-text>
        <v-row>
          <v-col cols="12" sm="6" lg="4">
            <v-switch v-model="enableClashApi" color="primary" :label="$t('enable')" hide-details></v-switch>
          </v-col>
          <template v-if="appConfig.experimental.clash_api">
            <v-col cols="12" sm="6" lg="4">
              <v-text-field
                v-model="appConfig.experimental.clash_api.external_controller"
                hide-details
                :label="$t('basic.exp.extController')"
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6" lg="4">
              <v-text-field
                v-model="appConfig.experimental.clash_api.secret"
                :type="showSecret ? 'text' : 'password'" autocomplete="new-password"
                :append-inner-icon="showSecret ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
                @click:append-inner="showSecret = !showSecret"
                hide-details
                :label="$t('basic.exp.secret')"
              ></v-text-field>
            </v-col>
          </template>
        </v-row>
        <v-row v-if="appConfig.experimental.clash_api">
          <v-col cols="12" sm="6" lg="4">
            <v-text-field
              v-model="appConfig.experimental.clash_api.external_ui"
              hide-details
              :label="$t('basic.exp.extUi')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4">
            <v-text-field
              v-model="appConfig.experimental.clash_api.external_ui_download_url"
              hide-details
              :label="$t('basic.exp.extUiDownloadUrl')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4">
            <v-select
              v-model="appConfig.experimental.clash_api.external_ui_download_detour"
              hide-details
              :items="outboundTags"
              clearable
              @click:clear="delete appConfig.experimental.clash_api.external_ui_download_detour"
              :label="$t('basic.exp.extUiDownloadDetour')"
            ></v-select>
          </v-col>
        </v-row>
        <v-row v-if="appConfig.experimental.clash_api">
          <v-col cols="12" sm="6" lg="4">
            <v-text-field
              v-model="appConfig.experimental.clash_api.default_mode"
              hide-details
              :label="$t('basic.exp.defaultMode')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4">
            <v-text-field 
              v-model="origin"
              hide-details
              :label="$t('basic.exp.allowOrigin') + ' ' + $t('commaSeparated')"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" lg="4">
            <v-switch v-model="appConfig.experimental.clash_api.access_control_allow_private_network" color="primary" :label="$t('basic.exp.allowPrivate')" hide-details></v-switch>
          </v-col>
        </v-row>
      </v-expansion-panel-text>
    </v-expansion-panel>
    <v-expansion-panel>
      <v-expansion-panel-title>
        <v-icon icon="mdi-chart-line" size="21"/>
        <b>V2Ray API</b>
        <small>{{ appConfig.experimental.v2ray_api?.listen }}</small>
        <span class="feature-state" :class="{on:enableV2rayApi}">{{ $t(enableV2rayApi ? 'monitorApp.enabled' : 'monitorApp.disabled') }}</span>
      </v-expansion-panel-title>
      <v-expansion-panel-text>
        <v-row>
          <v-col cols="12" sm="6" lg="4">
            <v-switch v-model="enableV2rayApi" color="primary" :label="$t('enable')" hide-details></v-switch>
          </v-col>
          <template v-if="appConfig.experimental.v2ray_api">
            <v-col cols="12" sm="6" lg="4">
              <v-text-field
                v-model="appConfig.experimental.v2ray_api.listen"
                hide-details
                :label="$t('objects.listen')"
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6" lg="4">
              <v-switch v-model="appConfig.experimental.v2ray_api.stats.enabled"
                color="primary"
                :label="$t('stats.enable')"
                hide-details></v-switch>
            </v-col>
          </template>
        </v-row>
        <v-row v-if="appConfig.experimental.v2ray_api?.stats?.enabled">
          <v-col cols="12" sm="6">
            <v-select
              hide-details
              :label="$t('pages.inbounds')"
              multiple chips closable-chips
              :items="inboundTags"
              v-model="appConfig.experimental.v2ray_api.stats.inbounds">
            </v-select>
          </v-col>
          <v-col cols="12" sm="6">
            <v-select
              hide-details
              :label="$t('pages.outbounds')"
              multiple chips closable-chips
              :items="outboundTags"
              v-model="appConfig.experimental.v2ray_api.stats.outbounds">
            </v-select>
          </v-col>
          <v-col cols="12" sm="6">
            <v-select
              hide-details
              :label="$t('pages.clients')"
              multiple chips closable-chips
              :items="clientNames"
              v-model="appConfig.experimental.v2ray_api.stats.users">
            </v-select>
          </v-col>
        </v-row>
      </v-expansion-panel-text>
    </v-expansion-panel>
  </v-expansion-panels>
</template>

<script lang="ts" setup>
import Data from '@/store/modules/data'
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import type { Ntp } from '@/types/config'
import { useConfigDraft } from '@/utils/configDraft'

const Dial = defineAsyncComponent(() => import('@/components/Dial.vue'))
const { appConfig, dirty, loading, saveConfig } = useConfigDraft()
const sections = ref([0])
const showSecret = ref(false)

const inboundTags = computed((): string[] => {
  return [...Data().inbounds?.map((i:any) => i.tag), ...Data().endpoints?.filter((e:any) => e.listen_port > 0).map((e:any) => e.tag)]
})

const clientNames = computed((): string[] => {
  const clients = <any[]>Data().clients
  return clients?.map(c => c.name)
})

const outboundTags = computed((): string[] => {
  return [...Data().outbounds?.map((o:any) => o.tag), ...Data().endpoints?.map((e:any) => e.tag)]
})

const levels = ["trace", "debug", "info", "warn", "error", "fatal", "panic"]

const enableNtp = computed({
  get() { return appConfig.value.ntp?.enabled?? false },
  set(v:boolean) {
    appConfig.value.ntp = <Ntp>{ server: 'time.apple.com', server_port: 123, interval: '30m', ...appConfig.value.ntp, enabled: v }
  }
})

const enableCacheFile = computed({
  get() { return appConfig.value.experimental.cache_file?.enabled?? false },
  set(v:boolean) {
    appConfig.value.experimental.cache_file = { ...appConfig.value.experimental.cache_file, enabled: v }
  }
})

// Turning an API off removes it from the payload. Keep a reversible copy
// for this draft only, never across a reload or a successful save.
let disabled: typeof appConfig.value.experimental = {}
watch(appConfig, () => { disabled = {}; showSecret.value = false }, {flush:'sync'})
const enableClashApi = computed({
  get() { return appConfig.value.experimental.clash_api != null },
  set(on:boolean) {
    const exp = appConfig.value.experimental
    if (!on) disabled.clash_api = exp.clash_api
    exp.clash_api = on ? disabled.clash_api ?? { external_controller:'127.0.0.1:9090' } : undefined
    showSecret.value = false
  }
})

const enableV2rayApi = computed({
  get() { return appConfig.value.experimental.v2ray_api != null },
  set(on:boolean) {
    const exp = appConfig.value.experimental
    if (!on) disabled.v2ray_api = exp.v2ray_api
    exp.v2ray_api = on ? disabled.v2ray_api ?? { listen:'127.0.0.1:8080', stats:{ enabled:false, inbounds:[], outbounds:[], users:[] } } : undefined
  }
})

const origin = computed({
  get() { return appConfig.value.experimental.clash_api?.access_control_allow_origin &&
    appConfig.value.experimental.clash_api.access_control_allow_origin.length>0 ? appConfig.value.experimental.clash_api.access_control_allow_origin.join(',') : '' },
  set(v:string) {
    const api = appConfig.value.experimental.clash_api
    if (api) api.access_control_allow_origin = v.trim() ? v.split(',').map(x => x.trim()).filter(Boolean) : undefined
    }
})
</script>

<style scoped>
.core-config-heading { display:flex; align-items:center; justify-content:flex-end; gap:14px; margin-bottom:16px; }
.core-config { gap:12px; }
.core-config .v-expansion-panel { background:var(--ui-surface); border:1px solid var(--ui-separator); border-radius:var(--ui-radius-card)!important; margin:0; }
.core-config .v-expansion-panel::after { display:none; }
.core-config .v-expansion-panel--active { border-color:rgba(var(--v-theme-primary),.4); }
.core-config .v-expansion-panel-title { gap:12px; padding:18px var(--ui-inset); min-height:68px; }
.core-config .v-expansion-panel-title>.v-icon { color:var(--area-color); }
.core-config b { font-weight:620; line-height:1.4; }
.core-config small { margin-inline-end:auto; color:var(--ui-secondary); overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.feature-state { display:inline-flex; gap:7px; align-items:center; margin-inline-start:auto; color:var(--ui-secondary); font-size:.82rem; }
.feature-state::before { content:''; width:7px; height:7px; border-radius:50%; background:currentColor; }
.feature-state.on { color:rgb(var(--v-theme-success)); }
.core-config :deep(.v-expansion-panel-title__icon) { margin-inline-start:0; }
.core-config :deep(.v-expansion-panel-text__wrapper) { padding:16px var(--ui-inset) 20px; border-top:1px solid var(--ui-separator); }
@media(max-width:650px) {
  .core-config small { display:none; }
  .core-config .v-expansion-panel-title { gap:8px; padding-inline:13px; }
}
</style>
