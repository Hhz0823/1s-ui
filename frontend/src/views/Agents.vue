<template>
  <v-dialog v-model="enroll.visible" width="min(680px, calc(100vw - 24px))" scrollable>
    <v-card>
      <v-card-title class="text-center">{{ $t('agent.enroll') }}</v-card-title>
      <v-divider />
      <v-card-text>
        <v-alert type="info" variant="tonal" density="compact" class="mb-3">{{ $t('agent.note') }}</v-alert>
        <template v-if="!enroll.pairURL">
          <v-text-field v-model="pairName" :label="$t('agent.name')" maxlength="80" autocomplete="off"/>
          <v-text-field v-model="pairBase" :label="$t('installFlow.panel')" dir="ltr" :hint="$t('installFlow.reachable')" persistent-hint/>
          <MonthlyFields :meta="enroll.meta" v-model:limit="enroll.trafficLimitGiB" class="mb-3" />
          <v-alert v-if="localBase" type="warning" variant="tonal" density="compact" class="mb-3">{{ $t('installFlow.loopback') }}</v-alert>
          <v-progress-linear v-if="enroll.apiLoading" indeterminate color="primary" class="mb-3" />
          <v-btn v-else color="primary" variant="flat" block prepend-icon="mdi-link-variant" :disabled="!pairName.trim() || !reachableBase" @click="createEnrollmentAPI">
            {{ $t(monitorEnrollment ? 'workspace.generateCommand' : 'agent.generateConnectionAPI') }}
          </v-btn>
        </template>
        <template v-else>
          <v-alert type="warning" variant="tonal" density="compact" class="mb-3">
            {{ $t('agent.pairSingleUse') }} {{ pairExpiryText }}
          </v-alert>
          <v-btn-toggle v-if="localPairing" v-model="localPackage" mandatory color="primary" density="compact" class="mb-3">
            <v-btn :value="false">{{t('fleet.deploy.online')}}</v-btn>
            <v-btn :value="true">{{t('fleet.deploy.local')}}</v-btn>
          </v-btn-toggle>
          <div v-if="localPairing&&localPackage" class="install-options">
            <v-select v-model="installArch" :items="['amd64','arm64','armv7','armv6','armv5','386','s390x']" :label="t('fleet.deploy.cpu')" hide-details/>
            <v-select v-model="installTune" :items="['off',...profiles].map(value=>({title:t('networkCenter.tune.'+value),value}))" :label="t('fleet.deploy.profile')" hide-details/>
            <p>{{t('fleet.deploy.hint')}}</p>
          </div>
          <v-textarea v-if="localPairing&&localPackage" :model-value="installCommand" :label="t('fleet.deploy.command')" readonly dir="ltr" rows="2" auto-grow hide-details class="mb-2"/>
          <v-textarea v-else :model-value="primaryCommand" :label="$t(monitorEnrollment ? 'workspace.agentCommand' : 'agent.managedCommand')" readonly dir="ltr" rows="2" auto-grow hide-details class="mb-2"/>
          <div class="d-flex flex-wrap ga-2 mb-3">
          <v-btn v-if="localPairing&&localPackage" variant="tonal" @click="copy(preflightCommand)">{{t('fleet.deploy.check')}}</v-btn>
          <v-btn color="primary" prepend-icon="mdi-content-copy" @click="copy(localPairing&&localPackage?installCommand:primaryCommand)">{{ $t('copyToClipboard') }}</v-btn>
          <v-btn v-if="localPairing&&localPackage" variant="tonal" color="primary" @click="copy(enroll.pairURL)">{{t('fleet.deploy.pair')}}</v-btn>
          <v-btn v-if="pairID && route.query.join==='relay'" variant="tonal" :to="{path:'/sdwan/relays',query:{node:pairID}}">{{ $t('installFlow.checkRelay') }}</v-btn></div>
          <v-alert v-if="monitorEnrollment && pairID" role="status" :type="pairedOnline ? 'success' : 'info'" variant="tonal" density="compact" class="mb-3">
            {{ $t(pairedOnline ? 'workspace.connected' : 'workspace.waiting') }}
          </v-alert>
          <v-expansion-panels v-if="enroll.pairURL || enroll.cnManagedCommand" variant="accordion" class="enroll-commands">
            <v-expansion-panel>
              <v-expansion-panel-title>{{ $t('agent.installCommands') }}</v-expansion-panel-title>
              <v-expansion-panel-text>
          <v-textarea v-if="enroll.pairURL" :model-value="enroll.pairURL" :label="$t('agent.simpleAddress')" :hint="$t('agent.simpleAddressHint')" persistent-hint readonly dir="ltr" rows="2" auto-grow class="mb-3">
            <template #append-inner><v-btn icon="mdi-content-copy" size="small" variant="text" :title="$t('copyToClipboard')" :aria-label="$t('copyToClipboard')" @click.stop="copy(enroll.pairURL)" /></template>
          </v-textarea>
                <v-textarea v-if="enroll.cnManagedCommand" :model-value="enroll.cnManagedCommand" :label="$t('agent.cnManagedCommand')" readonly dir="ltr" rows="3" auto-grow hide-details class="mb-3">
                  <template #append-inner><v-btn icon="mdi-content-copy" size="small" variant="text" :title="$t('copyToClipboard')" :aria-label="$t('copyToClipboard')" @click.stop="copy(enroll.cnManagedCommand)" /></template>
                </v-textarea>
              </v-expansion-panel-text>
            </v-expansion-panel>
          </v-expansion-panels>
        </template>
        <v-expansion-panels variant="accordion" class="enroll-commands mt-3">
          <v-expansion-panel>
            <v-expansion-panel-title>
              <v-icon icon="mdi-nas" size="small" class="mr-2" />{{ $t('agent.keyBind') }}
            </v-expansion-panel-title>
            <v-expansion-panel-text>
              <p class="text-body-2 mb-3">{{ $t('agent.keyBindHint') }}</p>
              <v-text-field :model-value="enrollKey.panel_url" :label="$t('agent.keyPanelUrl')" readonly dir="ltr" density="compact" class="mb-2" hide-details>
                <template #append-inner><v-btn icon="mdi-content-copy" size="small" variant="text" :title="$t('copyToClipboard')" :aria-label="$t('copyToClipboard')" @click.stop="copy(enrollKey.panel_url)" /></template>
              </v-text-field>
              <template v-if="enrollKey.key">
                <v-alert type="warning" variant="tonal" density="compact" class="my-2">{{ $t('agent.keyShownOnce') }}</v-alert>
                <v-text-field :model-value="enrollKey.key" :label="$t('agent.keyValue')" readonly dir="ltr" density="compact" class="mb-2" hide-details>
                  <template #append-inner><v-btn icon="mdi-content-copy" size="small" variant="text" :title="$t('copyToClipboard')" :aria-label="$t('copyToClipboard')" @click.stop="copy(enrollKey.key)" /></template>
                </v-text-field>
                <v-chip-group v-model="keyKind" mandatory column selected-class="text-primary" class="mt-1">
                  <v-chip v-for="kind in keyKinds" :key="kind.value" :value="kind.value" :prepend-icon="kind.icon" variant="outlined" filter>{{ $t(kind.title) }}</v-chip>
                </v-chip-group>
                <p class="text-body-2 text-medium-emphasis mb-3">{{ $t(keyKindHint) }}</p>
                <v-textarea v-for="item in keyCommands" :key="item.label" :model-value="item.value" :label="$t(item.label)" :hint="item.hint ? $t(item.hint) : ''" :persistent-hint="!!item.hint" :hide-details="!item.hint" readonly dir="ltr" rows="2" auto-grow class="mb-3">
                  <template #append-inner><v-btn icon="mdi-content-copy" size="small" variant="text" :title="$t('copyToClipboard')" :aria-label="$t('copyToClipboard')" @click.stop="copy(item.value)" /></template>
                </v-textarea>
              </template>
              <v-alert v-else-if="enrollKey.configured" type="info" variant="tonal" density="compact" class="my-2">{{ $t('agent.keyActive') }}</v-alert>
              <div class="d-flex flex-wrap ga-2 mt-2">
                <v-btn color="primary" variant="tonal" prepend-icon="mdi-key-plus" :loading="enrollKey.loading" @click="createEnrollmentKey">
                  {{ enrollKey.configured ? $t('agent.keyRegenerate') : $t('agent.keyGenerate') }}
                </v-btn>
                <v-btn v-if="enrollKey.configured" color="warning" variant="tonal" prepend-icon="mdi-key-remove" :loading="enrollKey.loading" @click="revokeEnrollmentKey">
                  {{ $t('agent.keyRevoke') }}
                </v-btn>
              </div>
            </v-expansion-panel-text>
          </v-expansion-panel>
        </v-expansion-panels>
      </v-card-text>
      <v-card-actions class="justify-center">
        <v-btn variant="outlined" @click="closeEnrollment">{{ $t('actions.close') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog v-model="connect.visible" width="min(580px, calc(100vw - 24px))">
    <v-card>
      <v-card-title class="text-center">{{ $t('agent.connectController') }}</v-card-title>
      <v-divider />
      <v-card-text>
        <v-alert v-if="localConnection.configured" type="success" variant="tonal" density="compact" class="mb-3">
          <strong>{{ $t('agent.localConnected') }}</strong>
          <div dir="ltr" class="mt-1">{{ localConnection.panel_url }}</div>
        </v-alert>
        <v-alert type="info" variant="tonal" density="compact" class="mb-3">{{ $t('agent.connectSimpleHint') }}</v-alert>
        <v-textarea v-model="connect.url" :label="$t('agent.connectInput')" :hint="$t('agent.connectInputHint')" persistent-hint rows="2" auto-grow dir="ltr" autofocus />
        <v-text-field v-model="connect.publicUrl" :label="$t('topo.panelAddress')" :error-messages="connect.publicUrl.trim() && !publicPanelUrl(connect.publicUrl) ? $t('topo.panelError') : ''" dir="ltr" />
        <v-checkbox v-model="connect.insecure" :label="$t('agent.allowInsecure')" :hint="$t('agent.allowInsecureHint')" persistent-hint density="compact" hide-details="auto" />
      </v-card-text>
      <v-card-actions class="justify-center">
        <v-btn v-if="localConnection.configured" color="warning" variant="tonal" :loading="connect.loading" @click="disconnectController">{{ $t('agent.disconnectController') }}</v-btn>
        <v-btn variant="outlined" @click="connect.visible = false">{{ $t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" prepend-icon="mdi-link-variant-plus" :loading="connect.loading" :disabled="!connect.url.trim() || (!!connect.publicUrl.trim() && !publicPanelUrl(connect.publicUrl))" @click="connectToController">{{ $t('agent.connectNow') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog v-model="edit.visible" width="min(640px, calc(100vw - 24px))" scrollable>
    <v-card>
      <v-card-title class="text-center">{{ $t('agent.editNode') }}</v-card-title>
      <v-divider />
      <v-card-text>
        <div class="edit-grid">
          <v-text-field v-model="edit.name" :label="$t('agent.name')" maxlength="80" hide-details class="span-2" />
          <v-text-field v-model="edit.publicHost" @focus="($event.target as HTMLInputElement).select()" :label="$t('agent.publicHost')" :hint="$t('agent.publicHostHint')" persistent-hint dir="ltr" class="span-2" />
          <v-combobox v-model="edit.meta.group" :items="groups" :label="$t('monitor.group')" maxlength="40" hide-details />
          <v-text-field v-model="edit.meta.region" :label="$t('monitor.region')" :hint="$t('monitor.regionHint')" persistent-hint maxlength="2" dir="ltr">
            <template #prepend-inner><span class="flag-preview"><RegionFlag :region="edit.meta.region" /></span></template>
          </v-text-field>
          <v-text-field v-model="edit.meta.tags" :label="$t('monitor.tags')" :hint="$t('monitor.tagsHint')" persistent-hint maxlength="255" class="span-2" />
          <v-text-field v-model.number="edit.meta.price" type="number" min="-1" step="0.01" :label="$t('monitor.price')" :hint="$t('monitor.priceHint')" persistent-hint />
          <div class="edit-pair">
            <v-text-field v-model="edit.meta.currency" :label="$t('monitor.currency')" maxlength="8" hide-details class="currency-field" />
            <v-select v-model="edit.meta.billing_cycle" :items="cycleOptions" item-title="title" item-value="value" :label="$t('monitor.billingCycle')" hide-details />
          </div>
          <v-text-field v-model="edit.expireDate" type="date" :label="$t('net.oneExpiry')" :hint="$t('monitor.expireHint')" persistent-hint clearable />
          <v-text-field v-model.number="edit.meta.sort_weight" type="number" :label="$t('monitor.sortWeight')" :hint="$t('monitor.sortWeightHint')" persistent-hint />
          <MonthlyFields :meta="edit.meta" v-model:limit="edit.trafficLimitGiB" class="span-2" />
          <v-text-field v-model="edit.meta.remark" :label="$t('monitor.remark')" maxlength="255" hide-details class="span-2" />
        </div>
      </v-card-text>
      <v-card-actions class="justify-center">
        <v-btn variant="outlined" @click="edit.visible = false">{{ $t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" :loading="edit.loading" :disabled="!edit.name.trim()" @click="saveNode">{{ $t('actions.save') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog v-model="batch.resultVisible" width="min(720px, calc(100vw - 24px))">
    <v-card>
      <v-card-title class="text-center">{{ $t('agent.batchResult') }}</v-card-title>
      <v-divider />
      <v-card-text>
        <v-list density="compact">
          <v-list-item v-for="item in batch.results" :key="item.node_id">
            <v-list-item-title>
              <v-chip size="x-small" :color="item.ok ? 'success' : 'error'" variant="tonal" class="me-2">{{ item.ok ? 'OK' : 'ERR' }}</v-chip>
              {{ item.name || ('#' + item.node_id) }}
            </v-list-item-title>
            <v-list-item-subtitle dir="ltr">{{ item.error || item.result?.output || item.result?.error || '-' }}</v-list-item-subtitle>
          </v-list-item>
        </v-list>
      </v-card-text>
      <v-card-actions class="justify-center"><v-btn variant="outlined" @click="batch.resultVisible = false">{{ $t('actions.close') }}</v-btn></v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog v-model="removeDialog.visible" width="min(420px, calc(100vw - 24px))">
    <v-card>
      <v-card-title class="text-center">{{ $t('actions.del') }}</v-card-title>
      <v-card-text class="text-center">{{ removeDialog.node?.name }}</v-card-text>
      <v-card-actions class="justify-center">
        <v-btn variant="outlined" @click="removeDialog.visible = false">{{ $t('no') }}</v-btn>
        <v-btn color="error" variant="tonal" :loading="removeDialog.loading" @click="deleteNode">{{ $t('yes') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <FleetPreferences v-if="preferencesOpen" v-model="prefs" :grid="viewMode==='grid'" @close="preferencesOpen=false"/>
  <FleetRoutes v-if="mapFilter && controllerMode.enabled" :initial="mapFilter" :nodes="nodes" :paths="paths" :editable="canControl"
    @close="mapFilter=undefined" @saved="saveAnnotation" @edit="node=>{mapFilter=undefined;openEdit(node)}"/>
  <FleetReplay v-if="replay && controllerMode.enabled" v-bind="replay" @close="replay = undefined" />
  <FleetWall v-if="wall && controllerMode.enabled" :paths="paths" :nodes="nodes" :issues="issues" :regions="regions" :timeline="timeline"
    :updated="updated" :sparks="sparks" :stale="!!loadError" :manual="!prefs.limits.refresh" :history-error="historyError" @retry="loadTimeline(true)" @close="wall=false"/>
  <section class="monitor-page">
    <header class="page-heading monitor-heading" :class="{empty:controllerMode.enabled && loaded && !nodes.length && !commerce}">
      <div class="monitor-title">
        <h1><v-icon icon="mdi-server-network" class="heading-icon"/>{{ $t(commerce ? 'workspace.commerce' : controllerMode.monitor_only ? 'workspace.fleet' : 'pages.agents') }}</h1>
        <div class="update-time">
          <time v-if="controllerMode.enabled && statVisible.time !== false && updated" :class="{stale:loadError}" :title="$t('atlas.updated')">
            <i /><span>{{ $t(loadError?'atlas.stale':prefs.limits.refresh?'atlas.live':'fleet.manual') }} ·</span> {{ new Date(updated).toLocaleTimeString([], {hourCycle:'h23'}) }}
          </time>
          <Button variant="ghost" size="icon-sm" :aria-busy="loading && !loaded" :disabled="loading" :aria-label="$t('actions.update')"
            :title="$t('actions.update')" @click="controllerMode.enabled ? refreshAll() : loadLocalConnection()">
            <Icons.RefreshCw :class="{'cn:motion-safe:animate-spin': loading && !loaded}"/>
          </Button>
        </div>
      </div>
      <div class="heading-actions">
        <Button v-if="!controllerMode.monitor_only&&(!controllerMode.enabled||nodes.length)" class="tune-action" variant="outline" as-child>
          <router-link to="/settings?tab=t5"><Icons.SlidersHorizontal/>{{ t('networkCenter.tune.quick') }}</router-link>
        </Button>
        <Button v-if="controllerMode.enabled && nodes.length" class="wall-action" size="icon" variant="outline"
          :title="t('atlas.wall')" :aria-label="t('atlas.wall')" @click="wall=true"><Icons.Monitor/></Button>
        <Button v-if="controllerMode.enabled && nodes.length" class="compare-action" variant="outline" @click="openReplay()">
          <Icons.ChartLine/>{{ t('atlas.compare') }}
        </Button>
        <v-chip v-if="localConnection.configured" color="success" prepend-icon="mdi-link-variant" size="small">
          {{ $t('agent.localConnected') }}
        </v-chip>
        <Button v-if="nodes.length || !loaded" variant="default" class="enroll-action" @click="openEnrollment">
          <Icons.Plus/>{{ $t('agent.enroll') }}
        </Button>
        <Button v-if="commerce" as-child><router-link to="/inbounds?create=batch"><Icons.ListPlus/>{{ $t('desk.batch') }}</router-link></Button>
        <v-menu>
          <template #activator="{ props }">
            <Button v-bind="props" variant="outline" size="icon" :aria-label="$t('ops.more')"><Icons.Ellipsis/></Button>
          </template>
          <v-list density="compact">
            <v-list-item v-if="!controllerMode.monitor_only&&(!controllerMode.enabled||nodes.length)" class="mobile-tune"
              prepend-icon="mdi-speedometer" to="/settings?tab=t5" :title="t('networkCenter.tune.quick')"/>
            <v-list-item v-if="controllerMode.enabled && nodes.length" class="mobile-compare" prepend-icon="mdi-chart-timeline-variant"
              :title="t('atlas.compare')" @click="openReplay()"/>
            <v-list-item v-if="canControl && nodes.length" class="mobile-select" prepend-icon="mdi-checkbox-multiple-marked-outline"
              :disabled="!filteredNodes.some(node => node.controllable)" :title="$t('agent.selectOnline')" @click="selectAllControllable"/>
            <v-list-item v-if="controllerMode.enabled" prepend-icon="mdi-tune-variant" :title="t('fleet.prefs')" @click="preferencesOpen=true"/>
            <v-list-item v-if="controllerMode.enabled && nodes.length" prepend-icon="mdi-calendar-clock-outline" :title="t('fleet.book')" @click="renewals?.open()"/>
            <v-list-item prepend-icon="mdi-monitor-cellphone" to="/settings?tab=monitor" :title="t('monitorApp.title')"/>
            <v-list-item to="/topology" prepend-icon="mdi-lan" :title="$t('topo.title')" />
            <template v-if="commerce">
              <v-list-item prepend-icon="mdi-routes" :title="$t('relay.mappings')" @click="relayTab='pools'" />
              <v-list-item prepend-icon="mdi-shuffle-variant" :title="$t('relay.importVless')" @click="relayTab='upstream'" />
            </template>
            <v-list-item v-if="controllerMode.enabled" prepend-icon="mdi-link-variant-plus" :title="$t('agent.connectController')" @click="openLocalConnect" />
          </v-list>
        </v-menu>
      </div>
    </header>
    <RelayPool v-if="commerce && relayTab" :visible="true" socks-import :initial-tab="relayTab" @close="relayTab = undefined" />

    <template v-if="true">
    <v-alert v-if="loadError" type="warning" variant="tonal" density="compact" role="status">
      {{ loaded ? t('topo.failedLoad') + ' · ' : '' }}{{ loadError }}
      <template #append><v-btn variant="text" :loading="loading" @click="loadNodes">{{ $t('actions.update') }}</v-btn></template>
    </v-alert>
    <v-alert v-if="checksUnavailable" type="warning" variant="tonal" density="compact" role="status">
      {{t('fleet.signals.unavailable')}} <v-btn variant="text" @click="refreshChecks(true)">{{ t('actions.update') }}</v-btn>
    </v-alert>
    <FleetSummary v-if="nodes.length" :paths="paths" @routes="mapFilter=$event" v-model:region="region" :attention="statusFilter === 'attention'" @attention="toggleAttention"
      :alerts="issues.size" :nodes="nodes" :regions="regions" :visible="statVisible" :timeline="timeline" :failed="historyError"
      @inspect="openReplay" @retry="loadTimeline(true)" />

    <RenewalBook ref="renewals" :show="statVisible.upkeep!==false && hasBilling" :nodes="nodes" :now="updated" :lead="prefs.limits.lead" :save="saveBilling"/>
    <div v-if="statusFilter === 'attention'" class="issues" role="group" :aria-label="t('atlas.issues')">
      <button type="button" :aria-pressed="!issueFilter" @click="issueFilter = ''">{{ t('monitor.all') }} · {{ issues.size }}</button>
      <button v-for="kind in issueKinds" :key="kind" type="button" :aria-pressed="issueFilter === kind" :disabled="!issueCounts[kind] && issueFilter !== kind"
        @click="issueFilter = issueFilter === kind ? '' : kind">{{ t('atlas.'+kind) }} · {{ issueCounts[kind] }}</button>
      <button type="button" class="dismiss" :aria-label="t('actions.close')" @click="toggleAttention"><v-icon icon="mdi-close" size="18"/></button>
    </div>

    <div v-if="nodes.length" ref="listToolbar" class="control-bar" role="region" :aria-label="$t('fleet.servers')" tabindex="-1">
      <div class="segments status-picker" role="group" :aria-label="$t('agent.status')">
        <button v-for="item in statuses" :key="item.key" type="button"
          :aria-pressed="statusFilter === item.key" @click="selectStatus(item.key)">
          {{ $t(item.title) }} <span>{{ item.count }}</span>
        </button>
        <button v-if="statusFilter === 'attention'" type="button" aria-pressed="true" @click="toggleAttention">{{ $t('monitor.attention') }} <v-icon icon="mdi-close" size="14" /></button>
      </div>
      <PanelSearch ref="searchField" v-model="query" class="search-field" :label="$t('ops.searchServers')" shortcut="/"/>
      <button class="tool filter-toggle" type="button" :aria-label="$t('desk.filters')" aria-controls="server-filters"
        :aria-expanded="showFilters" :class="{active: region || selectedGroup !== 'all' || showFilters}" @click="showFilters = !showFilters">
        <v-icon icon="mdi-filter-variant" size="20" />
      </button>
      <div id="server-filters" class="filters" :class="{expanded:showFilters}">
        <label v-if="regions.length" class="picker" :class="{ active: region }">
          <v-icon icon="mdi-earth" size="16" />
          <span>{{ region ? regionName(region, locale) || region : $t('monitor.region') }}</span>
          <v-icon icon="mdi-chevron-down" size="16" />
          <select v-model="region" :aria-label="$t('monitor.region')">
            <option value="">{{ $t('monitor.all') }}</option>
            <option v-for="r in regions" :key="r.code" :value="r.code">{{ regionName(r.code, locale) || r.code }} ({{ r.count }})</option>
          </select>
        </label>
        <label v-if="groups.length" class="picker" :class="{ active: selectedGroup !== 'all' }">
          <v-icon icon="mdi-folder-outline" size="16" />
          <span>{{ selectedGroup === 'all' ? $t('monitor.group') : selectedGroup }}</span>
          <v-icon icon="mdi-chevron-down" size="16" />
          <select v-model="selectedGroup" :aria-label="$t('monitor.group')" @change="saveGroup">
            <option value="all">{{ $t('monitor.all') }}</option>
            <option v-for="group in groups" :key="group" :value="group">{{ group }}</option>
          </select>
        </label>
        <div class="sort-field">
          <label class="picker">
            <span>{{ sortOptions.find(o => o.value === sortKey)?.title }}</span>
            <v-icon icon="mdi-chevron-down" size="16" />
            <select v-model="sortKey" :aria-label="$t('ops.sortServers')">
              <option v-for="option in sortOptions" :key="option.value" :value="option.value">{{ option.title }}</option>
            </select>
          </label>
          <button type="button" :title="$t('agent.sortDirection')" :aria-label="$t('agent.sortDirection')" :aria-pressed="sortDesc" @click="sortDesc = !sortDesc">
            <v-icon :icon="sortDesc ? 'mdi-sort-descending' : 'mdi-sort-ascending'" size="19"/>
          </button>
        </div>
      </div>
      <div class="view-actions">
        <div class="segments view-picker" role="group" :aria-label="$t('monitor.viewMode')">
          <button v-for="mode in views" :key="mode.key" type="button" :aria-label="$t(mode.title)" :title="$t(mode.title)"
            :aria-pressed="viewMode === mode.key" @click="setViewMode(mode.key)"><component :is="mode.icon" :size="16" aria-hidden="true"/></button>
        </div>
        <button type="button" class="tool" :title="t('fleet.prefs')" :aria-label="t('fleet.prefs')" @click="preferencesOpen=true">
          <v-icon icon="mdi-tune-variant" size="19"/>
        </button>
        <button v-if="canControl" type="button" class="tool select-servers" :title="$t('agent.selectOnline')" :aria-label="$t('agent.selectOnline')"
          :disabled="!filteredNodes.some(node => node.controllable)" @click="selectAllControllable">
          <v-icon icon="mdi-checkbox-multiple-marked-outline" size="18" />
        </button>
      </div>
      <div v-if="refined" class="filter-recap">
        <span>{{ summaryText }}</span>
        <button v-if="region" type="button" @click="region=''">
          <RegionFlag :region="region" decorative/>{{ regionName(region,locale) || region }}<v-icon icon="mdi-close" size="14"/>
        </button>
        <button v-if="selectedGroup !== 'all'" type="button" :title="selectedGroup" @click="selectedGroup='all';saveGroup()">
          <v-icon icon="mdi-folder-outline" size="15"/><bdi>{{ selectedGroup }}</bdi><v-icon icon="mdi-close" size="14"/>
        </button>
        <button type="button" class="reset" @click="resetList">{{ $t('fleet.resetFilters') }}</button>
      </div>
    </div>
    <span class="d-sr-only" role="status">{{ summaryText }}</span>

    <div v-if="pages > 1" class="monitor-pager">
      <bdi dir="ltr" role="status">{{ range }}</bdi>
      <v-pagination v-model="page" :length="pages" density="compact" :total-visible="$vuetify.display.width < 480 ? 1 : 5"/>
    </div>
    <div v-if="canControl && selected.length" class="batch-bar">
      <strong>{{ $t('agent.batchSelected', { n: selected.length }) }}</strong>
      <span v-if="outsidePage" class="text-warning" role="status">{{ t('fleet.outsidePage',{ n:outsidePage }) }}</span>
      <v-btn size="small" variant="text" @click="selected = []">{{ $t('agent.clearSelection') }}</v-btn>
      <v-btn size="small" variant="tonal" :loading="batch.loading" @click="batchCmd('report_now')">{{ $t('agent.cmdReportNow') }}</v-btn>
      <v-btn size="small" variant="tonal" :loading="batch.loading" @click="batchCmd('ping')">{{ $t('agent.cmdPing') }}</v-btn>
      <v-btn size="small" variant="tonal" color="warning" :loading="batch.loading" @click="batchCmd('restart_singbox')">{{ $t('agent.cmdRestartSingBox') }}</v-btn>
      <v-btn size="small" variant="tonal" color="warning" :loading="batch.loading" @click="batchCmd('restart_xray')">{{ $t('agent.cmdRestartXray') }}</v-btn>
      <v-text-field v-model="batch.shell" density="compact" hide-details :placeholder="$t('agent.execPlaceholder')" class="batch-shell" dir="ltr" />
      <v-btn size="small" color="primary" variant="tonal" :loading="batch.loading" :disabled="!batch.shell.trim()" @click="batchCmd('exec', { command: batch.shell.trim() })">{{ $t('agent.cmdExec') }}</v-btn>
    </div>

    <template v-if="!loaded">
      <v-progress-linear v-if="loading" indeterminate />
    </template>
    <template v-else-if="!nodes.length&&!loadError">
    <div class="welcome-fleet">
      <div>
        <h2>{{ t('atlas.start') }}</h2>
        <p>{{ t('atlas.startHint') }}</p>
        <v-btn variant="flat" color="primary" prepend-icon="mdi-plus" :disabled="!serverMonitoringAvailable" @click="openEnrollment">{{ t('agent.enroll') }}</v-btn>
      </div>
      <FleetGlobe decorative/>
    </div>
    <LocalSummary v-if="canControl" :updated="updated" />
    <nav class="setup-actions" :aria-label="t('atlas.actions')">
      <router-link to="/settings?tab=monitor"><v-icon icon="mdi-laptop"/><span><strong>{{t('networkCenter.tune.link')}}</strong>{{t('networkCenter.tune.monitorHint')}}</span><v-icon icon="mdi-chevron-right" size="19"/></router-link>
      <router-link v-if="canControl" to="/settings?tab=t5"><v-icon icon="mdi-speedometer"/><span><strong>{{t('networkCenter.tune.quick')}}</strong>{{t('networkCenter.tune.networkHint')}}</span><v-icon icon="mdi-chevron-right" size="19"/></router-link>
      <button type="button" @click="preferencesOpen=true"><v-icon icon="mdi-tune-variant"/><span><strong>{{t('fleet.prefs')}}</strong>{{t('fleet.display')}} · {{t('fleet.refresh')}} · {{t('fleet.thresholds')}}</span><v-icon icon="mdi-chevron-right" size="19"/></button>
    </nav>
    </template>
    <div v-else-if="!filteredNodes.length&&nodes.length" class="empty-state">
      <v-icon icon="mdi-magnify" size="30" />
      <strong>{{ $t(statusFilter === 'attention' && !issues.size ? 'atlas.healthy' : 'agent.noMatch') }}</strong>
      <button v-if="!refined" type="button" @click="clearFilters">{{ $t('topo.clear') }}</button>
    </div>

    <div
      v-else-if="viewMode === 'grid'"
      class="node-grid"
      :class="{ 'node-grid--fixed': gridColumns, 'node-grid--wide': gridColumns >= 5 }"
      :style="{ '--columns': Math.min(gridColumns, pageItems.length) }"
    >
      <Card as="article" v-for="node in pageItems" :key="node.id" class="node-card" :class="{ 'node-card--offline': !node.online, 'node-card--selected': selected.includes(node.id) }" @click="openDetail(node)">
        <header class="node-card__head">
          <div class="node-card__identity">
            <RegionFlag v-if="regionCode(node)" :region="regionCode(node)" decorative />
            <v-icon v-else :icon="osIcon(node)" size="20" />
            <router-link :to="'/agents/' + node.id" :title="node.name" @click.stop>{{ node.name }}</router-link>
          </div>
          <div class="node-card__status" @click.stop>
            <v-checkbox-btn v-if="canControl && node.controllable" density="compact" :aria-label="node.name" :model-value="selected.includes(node.id)" @update:model-value="toggleSelect(node.id, $event)" />
            <Badge class="status-badge" :class="{ 'status-badge--off': !node.online }">{{ node.online ? $t('online') : $t('agent.offline') }}</Badge>
            <v-menu location="bottom end">
              <template #activator="{ props }"><Button v-bind="props" size="icon-sm" variant="ghost" :aria-label="$t('actions.action') + ' · ' + node.name" :title="$t('actions.action')"><Icons.Ellipsis/></Button></template>
              <v-list density="compact">
                <v-list-item prepend-icon="mdi-information-outline" :title="$t('agent.detail')" @click="openDetail(node)" />
                <v-list-item prepend-icon="mdi-lan" :title="$t('topo.link')" :to="{path:'/topology',query:{server:node.id}}" @click.stop />
                <v-list-item prepend-icon="mdi-calendar-clock-outline" :title="t('fleet.modify')" @click="renewals?.open(node)"/>
                  <v-list-item v-if="canControl&&remoteTuner(node).available" prepend-icon="mdi-tune-variant" :title="t('networkCenter.tuning')" :to="{path:'/settings',query:{tab:'t5',target:node.id}}"/>
                <template v-if="canControl">
                  <v-list-item v-if="proxyClientAvailable && supportsClient(node)" prepend-icon="mdi-router-network" :title="$t('proxyClient.title')" :to="{path:'/proxy-client',query:{server:node.id}}" />
                  <v-list-item prepend-icon="mdi-tune-vertical" :title="$t('agent.manageInbounds')" :disabled="!node.managed" @click="manageInbounds(node)" />
                  <v-list-item prepend-icon="mdi-pencil-outline" :title="$t('agent.editNode')" @click="openEdit(node)" />
                  <v-list-item prepend-icon="mdi-key-change" :title="$t('agent.rotate')" @click="rotateNode(node)" />
                  <v-list-item prepend-icon="mdi-delete-outline" :title="$t('actions.del')" base-color="error" @click="askDelete(node)" />
                </template>
              </v-list>
            </v-menu>
          </div>
        </header>
        <ServerLocation :node="node" :hide-address="statVisible.address===false" hide-flag />
        <PathPreview v-if="nodePaths.has(node.id)" :rows="nodePaths.get(node.id)!" @open="mapFilter={server:node.id}"/>
        <div v-if="issues.has(node.id)" class="reasons">
          <button v-for="reason in issues.get(node.id)" :key="reason.label" type="button" @click.stop="inspectReason(node,reason)">
            <v-icon icon="mdi-alert-circle-outline" size="14"/>{{ t(reason.label) }} {{ reason.value }} <v-icon icon="mdi-chevron-right" size="13"/>
          </button>
        </div>
        <div class="node-card__body">
          <ProxyChecks compact :hide-address="statVisible.address===false" :checks="byServer.get(node.id)" :online="node.online" />
          <div class="usage-stack">
            <UsageBar label="CPU" :value="node.online ? node.report.cpu_percent : undefined" :detail="node.report.cpu_cores ? $t('monitor.coresN', { n: node.report.cpu_cores }) : ''" />
            <UsageBar metric="memory" :label="$t('monitor.ram')" :value="node.online ? usagePercent(node.report.memory) : undefined" :detail="usageText(node.report.memory)" />
            <UsageBar metric="disk" :label="$t('agent.disk')" :value="node.online ? usagePercent(node.report.disk) : undefined" :detail="usageText(node.report.disk)" />
          </div>
          <div class="node-runtime">
            <button v-if="statVisible.speed !== false && timeline?.series.has(node.id)" class="spark" type="button"
              :aria-label="t('atlas.replay') + ' · ' + node.name" :title="t('atlas.trend') + ' · ' + t('atlas.history')" @click.stop="openReplay(undefined,'down',node.id)">
              <Line spark :data="sparks.get(node.id)!" />
            </button>
            <div class="network-rates">
              <bdi :title="$t('monitor.downSpeed')"><v-icon icon="mdi-arrow-down" size="15" />{{ node.online ? rate(node.report.net_rate?.recv) : '—' }}</bdi>
              <bdi :title="$t('monitor.upSpeed')"><v-icon icon="mdi-arrow-up" size="15" />{{ node.online ? rate(node.report.net_rate?.sent) : '—' }}</bdi>
              <bdi :class="latencyClass(node,sampledAt)" :title="$t('monitor.pingHint')">Ping {{ latencyLabel(node) }}</bdi>
            </div>
            <template v-if="node.traffic_limit">
              <UsageBar :label="$t('topo.monthUse')" :value="trafficPercent(node)" :text="bytes(trafficUsed(node))+' / '+bytes(node.traffic_limit)" />
              <div v-if="expanded.includes(node.id)" class="info-row info-row--sub">
                <span dir="ltr">↑ {{ bytes(node.traffic?.sent) }} ↓ {{ bytes(node.traffic?.recv) }}</span>
                <span dir="ltr">{{ limitTypeLabel(node.traffic_limit_type) }}({{ bytes(node.traffic_limit) }})</span>
              </div>
            </template>
            <div class="info-row specs">
              <span><v-icon :icon="osIcon(node)" size="15" /> {{ osName(node) || '—' }} {{ node.report.arch }}</span>
              <span :title="$t('agent.uptime')">{{ node.online ? uptimeText(node.report.uptime, t) : '—' }}</span>
            </div>
            <div class="node-footer" @click.stop>
              <PriceTags :lead="prefs.limits.lead" v-if="statVisible.charges!==false" :node="node" />
              <button type="button" :aria-expanded="expanded.includes(node.id)" :aria-label="$t('ops.more') + ' · ' + node.name" @click="toggleExpand(node.id)">
                <v-icon :icon="expanded.includes(node.id) ? 'mdi-chevron-up' : 'mdi-chevron-down'" size="18"/>
              </button>
            </div>
            <template v-if="expanded.includes(node.id)">
              <div class="info-row">
                <span>{{ $t('monitor.totalTraffic') }}</span>
                <strong dir="ltr">↓ {{ bytes(node.report.network?.recv) }} ↑ {{ bytes(node.report.network?.sent) }}</strong>
              </div>
              <div class="info-row">
                <span>{{ $t('monitor.loadConns') }}</span>
                <strong dir="ltr">{{ node.online ? loadText(node) : '—' }}</strong>
              </div>
              <div class="info-row">
                <span>{{ $t('monitor.pingProxy') }}</span>
                <strong class="core-badges">
                  <span dir="ltr" :class="latencyClass(node,sampledAt)">{{ latencyLabel(node) }}</span>
                  <span class="core-badge" :class="{ 'core-badge--on': node.online && node.report.cores?.singbox_running }">sing-box</span>
                  <span class="core-badge" :class="{ 'core-badge--on': node.online && node.report.cores?.xray_running }">Xray</span>
                </strong>
              </div>
            </template>
          </div>
        </div>
      </Card>
    </div>

    <div v-else class="node-table-wrap" role="region" :aria-label="$t('monitor.serverList')" tabindex="0">
      <table class="node-table">
        <thead>
          <tr>
            <th class="col-expand" />
            <th v-for="column in tableColumns" :key="column.key" :class="column.class"
              :aria-sort="sortKey === column.key ? (sortDesc ? 'descending' : 'ascending') : undefined">
              <button type="button" @click="sortBy(column.key)">
                {{ column.title }}
                <v-icon v-if="sortKey === column.key" :icon="sortDesc ? 'mdi-chevron-down' : 'mdi-chevron-up'" size="14" />
              </button>
            </th>
            <th class="col-menu" />
          </tr>
        </thead>
        <tbody>
          <template v-for="node in pageItems" :key="node.id">
            <tr class="node-row" :class="{ 'node-row--open': expanded.includes(node.id), 'node-row--offline': !node.online }" @click="toggleExpand(node.id)">
              <td class="col-expand">
                <button type="button" :aria-expanded="expanded.includes(node.id)" :aria-label="node.name" @click.stop="toggleExpand(node.id)">
                  <v-icon :icon="expanded.includes(node.id) ? 'mdi-chevron-down' : 'mdi-chevron-right'" size="18" />
                </button>
              </td>
              <td class="col-name">
                <div class="table-name">
                  <router-link :to="'/agents/' + node.id" @click.stop :title="node.name">{{ node.name }}</router-link>
                  <ServerLocation :node="node" :hide-address="statVisible.address===false" />
        <button v-if="nodePaths.has(node.id)" class="path-count" type="button" @click.stop="mapFilter={server:node.id}">
          <v-icon icon="mdi-transit-connection-variant" size="15"/>
          {{ t('routes.paths',{n:nodePaths.get(node.id)?.length}) }} <v-icon icon="mdi-chevron-right" size="14"/>
        </button>
                  <div v-if="issues.has(node.id)" class="reasons">
                    <button v-for="reason in issues.get(node.id)" :key="reason.label" type="button" @click.stop="inspectReason(node,reason)">
                      {{ t(reason.label) }} {{ reason.value }} <v-icon icon="mdi-chevron-right" size="13"/>
                    </button>
                  </div>
                  <ProxyChecks compact :hide-address="statVisible.address===false" :checks="byServer.get(node.id)" :online="node.online" />
                  <small>{{ node.online ? uptimeText(node.report.uptime, t) : '-' }}</small>
                </div>
              </td>
              <td><v-icon :icon="osIcon(node)" size="18" :title="osName(node)" /></td>
              <td><Badge class="status-badge" :class="{ 'status-badge--off': !node.online }">{{ node.online ? $t('online') : $t('agent.offline') }}</Badge></td>
              <td class="col-bar"><UsageBar compact :value="node.online ? node.report.cpu_percent : undefined" /></td>
              <td class="col-bar"><UsageBar compact metric="memory" :value="node.online ? usagePercent(node.report.memory) : undefined" /></td>
              <td class="col-bar"><UsageBar compact metric="disk" :value="node.online ? usagePercent(node.report.disk) : undefined" /></td>
              <td v-if="statVisible.charges!==false" class="col-tags"><PriceTags :lead="prefs.limits.lead" :node="node" /></td>
              <td class="traffic-pair" dir="ltr">
                <span><v-icon icon="mdi-arrow-down" size="14" />{{ node.online ? rate(node.report.net_rate?.recv) : '—' }}</span>
                <span><v-icon icon="mdi-arrow-up" size="14" />{{ node.online ? rate(node.report.net_rate?.sent) : '—' }}</span>
              </td>
              <td class="traffic-pair" dir="ltr">
                <span><v-icon icon="mdi-arrow-down" size="14" />{{ bytes(node.report.network?.recv) }}</span>
                <span><v-icon icon="mdi-arrow-up" size="14" />{{ bytes(node.report.network?.sent) }}</span>
              </td>
              <td dir="ltr">{{ bytes(trafficUsed(node)) }}<template v-if="node.traffic_limit"> / {{ bytes(node.traffic_limit) }}</template></td>
              <td dir="ltr" :class="latencyClass(node,sampledAt)">{{ latencyLabel(node) }}</td>
              <td class="col-menu" @click.stop>
                <v-menu location="bottom end">
                  <template #activator="{ props }"><Button v-bind="props" size="icon-sm" variant="ghost" :aria-label="$t('actions.action')"><Icons.Ellipsis/></Button></template>
                  <v-list density="compact">
                    <v-list-item prepend-icon="mdi-calendar-clock-outline" :title="t('fleet.modify')" @click="renewals?.open(node)"/>
                  <v-list-item v-if="canControl&&remoteTuner(node).available" prepend-icon="mdi-tune-variant" :title="t('networkCenter.tuning')" :to="{path:'/settings',query:{tab:'t5',target:node.id}}"/>
                    <template v-if="canControl">
                    <v-list-item v-if="proxyClientAvailable && supportsClient(node)" prepend-icon="mdi-router-network" :title="$t('proxyClient.title')" :to="{path:'/proxy-client',query:{server:node.id}}" />
                  <v-list-item prepend-icon="mdi-tune-vertical" :title="$t('agent.manageInbounds')" :disabled="!node.managed" @click="manageInbounds(node)" />
                    <v-list-item prepend-icon="mdi-pencil-outline" :title="$t('agent.editNode')" @click="openEdit(node)" />
                    <v-list-item prepend-icon="mdi-key-change" :title="$t('agent.rotate')" @click="rotateNode(node)" />
                    <v-list-item prepend-icon="mdi-delete-outline" :title="$t('actions.del')" base-color="error" @click="askDelete(node)" />
                    </template>
                  </v-list>
                </v-menu>
              </td>
            </tr>
            <tr v-if="expanded.includes(node.id)" class="node-expand">
              <td :colspan="tableColumns.length + 2">
                <div class="expand-grid">
                  <div v-for="item in nodeFacts(node)" :key="item.label"><span>{{ item.label }}</span><strong dir="ltr">{{ item.value }}</strong></div>
                </div>
                <div class="expand-actions">
                  <v-btn size="small" variant="tonal" color="primary" prepend-icon="mdi-chart-line" @click="openDetail(node)">{{ $t('agent.detail') }}</v-btn>
                  <v-btn size="small" variant="text" prepend-icon="mdi-lan" :to="{path:'/topology',query:{server:node.id}}">{{ $t('topo.link') }}</v-btn>
                </div>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <v-pagination v-if="pages > 1" v-model="page" :length="pages" density="compact" :total-visible="$vuetify.display.width < 480 ? 3 : 5"
      @update:model-value="listToolbar?.focus({preventScroll:true}); listToolbar?.scrollIntoView({block:'start'})"/>
    </template>
  </section>
</template>

<script lang="ts" setup>
import { proxyClientAvailable } from '@/utils/panelRoles'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { Icons } from '@/components/ui/icons'
import PanelSearch from '@/components/PanelSearch.vue'
import RegionFlag from '@/components/RegionFlag.vue'
import { useMonitorPage } from '@/utils/monitorPage'
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted, reactive, ref, shallowRef, toRefs, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { hasOpenOverlay } from '@/layouts/default/menu'
import { useI18n } from 'vue-i18n'
import { push } from 'notivue'
import { i18n } from '@/locales'
import Data from '@/store/modules/data'
import {profiles,remoteTuner} from '@/utils/tuning'
import type { AgentNode, AgentNodeMeta } from '@/types/agents'
import { copyText } from '@/utils/clipboard'
import { fetchBackendObject as api, resolveFrontendUrl, publicPanelUrl } from '@/utils/backend'
import RenewalBook from '@/components/monitor/RenewalBook.vue'
import {useFleetPreferences} from '@/utils/fleetPreferences'
import FleetSummary from '@/components/monitor/FleetSummary.vue'
import LocalSummary from '@/components/monitor/LocalSummary.vue'
import FleetGlobe from '@/components/monitor/FleetGlobe.vue'
import Line from '@/components/dashboard/SvgLineChart.vue'
import { compareMetric } from '@/utils/proxyPanel'
import { buildTimeline, sparkSeries, type Metric, type FleetTimeline, type Timeline } from '@/utils/fleetTimeline'
import UsageBar from '@/components/monitor/UsageBar.vue'
import ServerLocation from '@/components/monitor/ServerLocation.vue'
import ProxyChecks from '@/components/monitor/ProxyChecks.vue'
import PathPreview from '@/components/monitor/PathPreview.vue'
import { fleetPaths, pathsByServer, type MapFilter } from '@/utils/fleetRoutes'
import { useProxyChecks } from '@/utils/inboundChecks'
import MonthlyFields from '@/components/monitor/MonthlyFields.vue'
import PriceTags from '@/components/monitor/PriceTags.vue'

const FleetPreferences = defineAsyncComponent(() => import('@/components/monitor/FleetPreferences.vue'))

import {
  billingCycles, bytes, cycleKey, flagEmoji, latencyClass, maskedAddress, monitorAddresses, type Billing, dateInput,
  supportsClient, currentLatency, issueKinds, type IssueKind, type ServerIssue, serverIssues,
  monitorRegions, nextBillingDate, osIcon, osName, publicHostForSave, renewalLink, rate, regionCode, regionName, trafficPercent, trafficUsed, uptimeText, usagePercent, usageText,
} from '@/utils/monitor'

const { t, locale } = useI18n()
const { byServer, checks, refreshChecks, unavailable:checksUnavailable } = useProxyChecks()
const router = useRouter(), route=useRoute()
const pairName=ref(''), pairBase=ref(''), pairID=ref(0)
const reachableBase=computed(()=>{try{const u=new URL(pairBase.value);return ['https:','http:'].includes(u.protocol)&&!u.username&&!u.password&&!u.search&&!u.hash}catch{return false}})
const localBase=computed(()=>{try{return ['localhost','[::1]','0.0.0.0'].includes(new URL(pairBase.value).hostname)||new URL(pairBase.value).hostname.startsWith('127.')}catch{return false}})
const dataStore = Data()
const nodes = shallowRef<AgentNode[]>([])
const loading = ref(false)
const sortKey = ref('default')
const sortDesc = ref(false)
const selected = ref<number[]>([])
const expanded = ref<number[]>([])
const searchField = ref<InstanceType<typeof PanelSearch>>()
const showFilters = ref(false)
const listToolbar = ref<HTMLElement>()
const loaded = ref(false)
const loadError = ref('')
const views = [
  { key:'grid', title:'monitor.viewGrid', icon:Icons.LayoutGrid },
  { key:'table', title:'monitor.viewTable', icon:Icons.Table2 },
] as const
const updated = ref(0)
const sampledAt = ref(Date.now())
const paths=computed(()=>fleetPaths(nodes.value,checks.value,sampledAt.value/1000))
const nodePaths=computed(()=>pathsByServer(paths.value))
const mapFilter=shallowRef<MapFilter>()
function saveAnnotation(node:AgentNode){
  nodes.value=nodes.value.map(n=>n.id===node.id?{...n,landing_notes:node.landing_notes}:n)
}
const hostRequirements = computed(() => dataStore.hostRequirements)
const controllerModeLoading = ref(false)
const controllerMode = computed(() => dataStore.controllerMode)
const canControl = computed(() => true)
const commerce = computed(() => false)
const RelayPool = defineAsyncComponent(() => import('@/layouts/modals/RelayPool.vue'))
const relayTab = ref<'upstream' | 'pools'>()
const localConnection = reactive({ supported: false, installed: false, configured: false, running: false, panel_url: '', public_url: '', insecure: false })
const serverMonitoringAvailable = computed(() => true)
const currentHostMemoryGiB = computed(() => {
  const value = Number(hostRequirements.value?.mem_total_bytes || 0)
  return value > 0 ? (value / (1024 ** 3)).toFixed(2) : '?'
})
const serverRequirementText = computed(() => i18n.global.t('agent.hostRequirement', {
  cpu: hostRequirements.value?.cpu_cores ?? '?',
  memory: currentHostMemoryGiB.value,
}))

// View preferences are per browser.
const readPref = (key: string, fallback: string) => {
  try { return localStorage.getItem(key) || fallback } catch { return fallback }
}
const writePref = (key: string, value: string) => {
  try { localStorage.setItem(key, value) } catch { /* private mode */ }
}
const viewMode = ref<'grid' | 'table'>(readPref('monitorViewMode', 'grid') === 'table' ? 'table' : 'grid')
const preferencesOpen=ref(false),prefs=useFleetPreferences()
const gridColumns=computed(()=>prefs.value.columns)
const statVisible=computed(()=>prefs.value.visible)
const renewals=ref<InstanceType<typeof RenewalBook>>()
const hasBilling=computed(() => nodes.value.some(n => n.renewal_url || n.next_due_at || n.expire_at || n.monthly_due_day || n.price))
async function saveBilling(id:number,before:Billing,billing:Billing){
  const saved=await api<AgentNode>('api/agents/'+id+'/billing',{method:'PATCH',body:JSON.stringify({before,billing})})
  if(!saved || saved.id!==id)throw Error(t('agent.updateFailed'))
  nodes.value=nodes.value.map(n=>n.id===id?saved:n)
  push.success({message:t('fleet.saved')})
}
type ServerStatus = 'all' | 'online' | 'offline' | 'attention'
const filters = reactive({
  query: '', region: '', selectedGroup: readPref('monitorGroup', 'all'), statusFilter: 'all' as ServerStatus,
})
const { query, region, selectedGroup, statusFilter } = toRefs(filters)
let beforeAttention: typeof filters | undefined
const setViewMode = (mode: 'grid' | 'table') => { viewMode.value = mode; writePref('monitorViewMode', mode) }
const saveGroup = () => {
  if (!beforeAttention) writePref('monitorGroup', selectedGroup.value)
}

const defaultMeta = (): AgentNodeMeta => ({
  group: '', tags: '', region: '', remark: '', price: 0, currency: '', billing_cycle: 30, expire_at: 0,
  monthly_due_day:0, monthly_due_time:'23:59', renewal_url:'',
  sort_weight: 0, traffic_limit: 0, traffic_limit_type: 'sum', traffic_reset_day: 1,
})
const enroll = reactive({ meta:defaultMeta(), trafficLimitGiB:0, visible: false, apiLoading: false, pairURL: '', pairExpiresAt: 0, command: '', managedCommand: '', cnManagedCommand: '' })
const emptyKeyCommands = () => ({
  command: '', nas_command: '', cn_command: '', cn_nas_command: '',
  client_command: '', client_nas_command: '', cn_client_command: '', cn_client_nas_command: '',
  openwrt_command: '', cn_openwrt_command: '',
})
type KeyCommandName = keyof ReturnType<typeof emptyKeyCommands>
const enrollKey = reactive({ loading: false, configured: false, panel_url: '', key: '', ...emptyKeyCommands() })
// One key binds three kinds of device: the full 1S-UI as a client (fnOS or
// another Linux box), the one-process OpenWrt build, or only the agent.
type KeyKind = 'client' | 'openwrt' | 'agent'
const keyKind = ref<KeyKind>('client')
const keyKinds: { value: KeyKind, title: string, icon: string }[] = [
  { value: 'client', title: 'agent.keyKindClient', icon: 'mdi-nas' },
  { value: 'openwrt', title: 'agent.keyKindOpenwrt', icon: 'mdi-router-wireless' },
  { value: 'agent', title: 'agent.keyKindAgent', icon: 'mdi-server' },
]
const keyKindHint = computed(() => ({ client: 'agent.keyClientHint', openwrt: 'agent.keyOpenwrtHint', agent: 'agent.keyAgentHint' })[keyKind.value])
const keyCommandList: Record<KeyKind, { name: KeyCommandName, label: string, hint?: string }[]> = {
  client: [
    { name: 'client_nas_command', label: 'agent.keyNasCommand', hint: 'agent.keyNasCommandHint' },
    { name: 'client_command', label: 'agent.keyRootCommand' },
    { name: 'cn_client_nas_command', label: 'agent.keyCnNasCommand' },
    { name: 'cn_client_command', label: 'agent.keyCnRootCommand' },
  ],
  openwrt: [
    { name: 'openwrt_command', label: 'agent.keyOpenwrtCommand', hint: 'agent.keyOpenwrtCommandHint' },
    { name: 'cn_openwrt_command', label: 'agent.keyCnOpenwrtCommand' },
  ],
  agent: [
    { name: 'nas_command', label: 'agent.keyNasCommand', hint: 'agent.keyNasCommandHint' },
    { name: 'command', label: 'agent.keyRootCommand' },
    { name: 'cn_nas_command', label: 'agent.keyCnNasCommand' },
    { name: 'cn_command', label: 'agent.keyCnRootCommand' },
  ],
}
const keyCommands = computed(() => keyCommandList[keyKind.value]
  .map(item => ({ ...item, value: enrollKey[item.name] }))
  .filter(item => item.value))
const connect = reactive({ visible: false, loading: false, url: '', publicUrl: publicPanelUrl(), insecure: false })
const edit = reactive({ visible: false, loading: false, id: 0, name: '', publicHost: '', originalHost: '', meta: defaultMeta(), expireDate: '', trafficLimitGiB: 0 })
const removeDialog = reactive<{ visible: boolean, loading: boolean, node?: AgentNode }>({ visible: false, loading: false })
const batch = reactive<{ loading: boolean, shell: string, results: any[], resultVisible: boolean }>({ loading: false, shell: '', results: [], resultVisible: false })
let refreshTimer: number | undefined

const pairExpiryText = computed(() => enroll.pairExpiresAt
  ? i18n.global.t('agent.pairExpires', { time: new Date(enroll.pairExpiresAt * 1000).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) })
  : '')

const groups = computed(() => [...new Set(nodes.value.map(node => node.group || '').filter(Boolean))].sort((a, b) => a.localeCompare(b)))
const regions = computed(() => monitorRegions(nodes.value))
const issueFilter = ref<IssueKind | ''>('')
const issues = computed(() => {
  const result = new Map<number,ServerIssue[]>()
  for (const node of nodes.value) {
    const reasons = serverIssues(node, byServer.value.get(node.id), sampledAt.value, prefs.value.limits)
    if (reasons.length) result.set(node.id, reasons)
  }
  return result
})
const issueCounts = computed(() => Object.fromEntries(issueKinds.map(kind =>
  [kind, [...issues.value.values()].filter(list => list.some(issue => issue.kind === kind)).length])))
function inspectReason(node:AgentNode, issue:ServerIssue) {
  if (issue.label === 'atlas.failedChecks') return router.push({path:'/proxy-monitors', query:{server:node.id,scope:'probe',status:'down'}})
  if (issue.kind === 'network') return router.push({path:'/agents/'+node.id,query:{tab:'ping'}})
  if (issue.kind === 'billing') return renewals.value?.open(node)
  if (canControl.value && issue.kind === 'quota') return openEdit(node)
  openDetail(node)
}
const refined = computed(() => !!query.value.trim() || !!region.value || selectedGroup.value !== 'all')
const statuses = computed(() => {
  const list = candidates.value
  const online = list.reduce((n, node) => n + Number(node.online), 0)
  return [
    { key:'all', title:'monitor.all', count:list.length },
    { key:'online', title:'online', count:online },
    { key:'offline', title:'agent.offline', count:list.length - online },
  ] as const
})
function validateFilters() {
  if (region.value && !regions.value.some(r => r.code === region.value)) region.value = ''
  if (selectedGroup.value !== 'all' && !groups.value.includes(selectedGroup.value)) selectedGroup.value = 'all'
}

// The summary counts the entire fleet. Inspect it without overwriting the saved group.
function toggleAttention() {
  if (beforeAttention) return selectStatus(beforeAttention.statusFilter)
  beforeAttention = { ...filters }
  Object.assign(filters, { query: '', region: '', selectedGroup: 'all', statusFilter: 'attention' })
  listToolbar.value?.scrollIntoView({block:'nearest'})
}
function resetList() {
  clearFilters()
  searchField.value?.focus({preventScroll:true})
}
function selectStatus(status: ServerStatus) {
  issueFilter.value = ''
  if (beforeAttention) {
    Object.assign(filters, beforeAttention)
    beforeAttention = undefined
    validateFilters()
  }
  statusFilter.value = status
}
function clearFilters() {
  if (issueFilter.value) issueFilter.value = ''
  if (beforeAttention && !query.value && !region.value && selectedGroup.value === 'all') return toggleAttention()
  query.value = ''
  region.value = ''
  selectedGroup.value = 'all'
  if (!beforeAttention) statusFilter.value = 'all'
  saveGroup()
}

const sortOptions = computed(() => [
  { title: i18n.global.t('agent.sortDefault'), value: 'default' },
  { title: i18n.global.t('agent.name'), value: 'name' },
  { title: t('monitor.os'), value: 'os' },
  { title: t('agent.status'), value: 'status' },
  { title: t('monitor.price'), value: 'price' },
  { title: t('monitor.totalUp'), value: 'totalUp' },
  { title: t('monitor.totalDown'), value: 'totalDown' },
  { title: 'CPU', value: 'cpu' },
  { title: i18n.global.t('agent.memory'), value: 'memory' },
  { title: i18n.global.t('agent.disk'), value: 'disk' },
  { title: i18n.global.t('agent.latency'), value: 'latency' },
  { title: t('monitor.upSpeed'), value: 'upload' },
  { title: t('monitor.downSpeed'), value: 'download' },
  { title: t('monitor.periodTraffic'), value: 'period' },
  { title: t('net.nextBill'), value: 'expire' },
])
const tableColumns = computed(() => [
  { key: 'name', title: t('agent.name'), class: 'col-name' },
  { key: 'os', title: t('monitor.os'), class: '' },
  { key: 'status', title: t('agent.status'), class: '' },
  { key: 'cpu', title: 'CPU', class: 'col-bar' },
  { key: 'memory', title: t('monitor.ram'), class: 'col-bar' },
  { key: 'disk', title: t('agent.disk'), class: 'col-bar' },
  ...(statVisible.value.charges===false?[]:[{ key: 'price', title: t('monitor.tags'), class: 'col-tags' }]),
  { key: 'download', title: t('monitor.networkSpeed'), class: '' },
  { key: 'totalDown', title: t('monitor.totalTraffic'), class: '' },
  { key: 'period', title: t('monitor.periodTraffic'), class: '' },
  { key: 'latency', title: 'Ping', class: '' },
])
// Table headers cycle default, ascending, descending.
const sortBy = (key: string) => {
  if (sortKey.value !== key) { sortKey.value = key; sortDesc.value = false; return }
  if (!sortDesc.value) { sortDesc.value = true; return }
  sortKey.value = 'default'
  sortDesc.value = false
}

const candidates = computed(() => {
  const needle = query.value?.trim().toLowerCase() || ''
  const status = ['online', '在线', '在線'].includes(needle) ? true : ['offline', '离线', '離線'].includes(needle) ? false : undefined
  return nodes.value.filter(node => {
    if (region.value && regionCode(node) !== region.value) return false
    if (selectedGroup.value !== 'all' && (node.group || '') !== selectedGroup.value) return false
    if (!needle) return true
    if (status !== undefined) return node.online === status
    return [node.name, node.report.hostname, node.remote_ip, node.public_host, ...node.report.ipv4??[], ...node.report.ipv6??[], node.report.os, node.report.platform, node.report.arch,
      regionCode(node), regionName(regionCode(node), locale.value), monitorAddresses(node).join(' '), flagEmoji(regionCode(node)), node.group, node.tags, node.remark, node.price ? String(node.price) : '']
      .some(value => String(value || '').toLowerCase().includes(needle))
  })
})
const filteredNodes = computed(() => {
  const result = candidates.value.filter(node => {
    if (statusFilter.value !== 'attention') return statusFilter.value === 'all' || node.online === (statusFilter.value === 'online')
    const reasons = issues.value.get(node.id)
    return !!reasons && (!issueFilter.value || reasons.some(issue => issue.kind === issueFilter.value))
  })
  const value = (node: AgentNode): number | string | undefined => {
    switch (sortKey.value) {
      case 'name': return node.name.toLowerCase()
      case 'os': return osName(node).toLowerCase()
      case 'status': return node.online ? 1 : 0
      case 'cpu': return node.online ? node.report.cpu_percent : undefined
      case 'memory': return node.online ? usagePercent(node.report.memory) : undefined
      case 'disk': return node.online ? usagePercent(node.report.disk) : undefined
      case 'latency': return currentLatency(node,sampledAt.value)?.last_ms ?? undefined
      case 'upload': return node.online ? node.report.net_rate?.sent : undefined
      case 'download': return node.online ? node.report.net_rate?.recv : undefined
      case 'totalUp': return Number(node.report.network?.sent || 0)
      case 'totalDown': return Number(node.report.network?.recv || 0)
      case 'period': return trafficUsed(node)
      case 'price': return Number(node.price || 0)
      case 'expire': return node.expire_at || node.next_due_at ? nextBillingDate(node) : undefined
      default: return Number(node.sort_weight || 0) * 1e9 + node.id
    }
  }
  return result.sort((a, b) => {
    // Offline servers go last in the default order.
    if (sortKey.value === 'default' && a.online !== b.online) return a.online ? -1 : 1
    const av = value(a)
    const bv = value(b)
    if (typeof av==='string' && typeof bv==='string')return sortDesc.value?bv.localeCompare(av):av.localeCompare(bv)
    return compareMetric(typeof av==='number'?av:undefined,typeof bv==='number'?bv:undefined,sortDesc.value)
  })
})
const { page, pages, pageItems, range } = useMonitorPage(filteredNodes, [query, statusFilter, issueFilter, region, selectedGroup, sortKey, sortDesc])
const outsidePage = computed(() => selected.value.length - pageItems.value.filter(n=>selected.value.includes(n.id)).length)
const summaryText = computed(() => {
  if (query.value?.trim()) return t('monitor.searchResults', { n: filteredNodes.value.length })
  const list = filteredNodes.value
  return t('monitor.totalNodes', { total: list.length, online: list.filter(node => node.online).length })
})

const cycleOptions = computed(() => billingCycles.map(days => ({ value: days, title: t(`monitor.cycle.${cycleKey(days)}`) })))
const limitTypeLabel = (value?: string) => t(`monitor.limit.${value || 'sum'}`)

const FleetRoutes = defineAsyncComponent(() => import('@/components/monitor/FleetRoutes.vue'))
const FleetReplay = defineAsyncComponent(() => import('@/components/monitor/FleetReplay.vue'))
const FleetWall = defineAsyncComponent(() => import('@/components/monitor/FleetWall.vue'))
const wall = ref(false)
const timeline = shallowRef<FleetTimeline>()
const historyError = ref(false)
const replay = shallowRef<{nodes:AgentNode[],timeline:FleetTimeline,index?:number,server?:number,metric?:Metric}>()
let pendingTimeline:Promise<void> | undefined
let timelineRead:AbortController|undefined
let nextMinute = 0
const cancel = new AbortController()
function loadTimeline(force=false) {
  if (pendingTimeline) return pendingTimeline
  if (!nodes.value.length || !controllerMode.value.enabled || (!force && Date.now() < nextMinute)) return
  const request=timelineRead=new AbortController()
  pendingTimeline = api<Timeline>('api/agents/timeline', {signal:request.signal})
    .then(result => {
      if(request.signal.aborted)return
      if (!result?.end || !Array.isArray(result.points)) throw new Error()
      timeline.value = buildTimeline(result)
      historyError.value = false
    })
    .catch(() => { if(!request.signal.aborted){historyError.value=true;timeline.value=undefined} })
    .finally(() => { if(request===timelineRead){nextMinute=Date.now()+60000;pendingTimeline=undefined} })
  return pendingTimeline
}
const sparks = computed(() => new Map(Array.from(timeline.value?.series ?? [], ([id,row]) => [id,sparkSeries(row)])))
async function openReplay(index?:number, metric:Metric='down', server?:number) {
  if (!timeline.value) await loadTimeline(true)
  if (cancel.signal.aborted) return
  if (!timeline.value?.series.size) return push.info({message:t(historyError.value ? 'atlas.historyError':'atlas.empty')})
  // Freeze both the names and the time axis while the live page keeps refreshing.
  replay.value = {nodes:nodes.value, timeline:timeline.value, index, server, metric}
}
function refreshAll() {
  nextMinute = 0
  void refreshChecks(true)
  void loadNodes()
}
const loadNodes = async () => {
  sampledAt.value=Date.now()
  if (!controllerMode.value.enabled || loading.value) return
  loading.value = true
  try {
    void refreshChecks()
    const list = await api<AgentNode[]>('api/agents', {signal:cancel.signal}) ?? []
    if (!Array.isArray(list)) throw new Error(t('agent.loadFailed'))
    const ids = new Set(list.map(n=>n.id))
    if (nodes.value.length !== list.length || nodes.value.some(n=>!ids.has(n.id))) {
      timelineRead?.abort()
      timelineRead=pendingTimeline=undefined
      timeline.value=undefined
      historyError.value=false
      nextMinute = 0
    }
    nodes.value = list
    updated.value = Date.now()
    if (list.length && !document.hidden && (wall.value || statVisible.value.speed !== false)) void loadTimeline()
    loadError.value = ''
    loaded.value = true
    validateFilters()
    if (selected.value.length) {
      const allowed = new Set(list.filter(n=>n.controllable).map(n=>n.id))
      selected.value = canControl.value ? selected.value.filter(id=>allowed.has(id)) : []
    }
  } catch (error: any) {
    loadError.value = error?.message || t('agent.loadFailed')
  } finally { loading.value = false }
}
const handleVisibilityChange = () => { if (!document.hidden) void loadNodes() }
// "/" focuses the search box, like the Komari home page.
const handleKey = (event: KeyboardEvent) => {
  const target = event.target as HTMLElement | null
  if (event.key !== '/' || event.isComposing || event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey) return
  if (!searchField.value || target?.isContentEditable || target?.closest('input, textarea, select, [role="textbox"]')) return
  if (hasOpenOverlay()) return
  event.preventDefault()
  searchField.value.focus()
}

const openEnrollment = () => {
  if (!controllerMode.value.enabled) return push.error({ message: i18n.global.t('agent.controllerDisabledHint') })
  if (!serverMonitoringAvailable.value) return push.error({ message: serverRequirementText.value })
  Object.assign(enroll, { meta:defaultMeta(), trafficLimitGiB:0, visible: true, apiLoading: false, pairURL: '', pairExpiresAt: 0, command: '', managedCommand: '', cnManagedCommand: '' })
  pairID.value=0
  pairName.value=typeof route.query.lan === 'string' ? route.query.lan.slice(0,80) : ''
  pairBase.value=resolveFrontendUrl()
  void loadEnrollmentKey()
}
const loadEnrollmentKey = async () => {
  Object.assign(enrollKey, { key: '', ...emptyKeyCommands() })
  try {
    const result = await api('api/agents/enrollment-key')
    Object.assign(enrollKey, { configured: !!result?.configured, panel_url: result?.panel_url || '' })
  } catch { /* the one-time address above still works */ }
}
const createEnrollmentKey = async () => {
  if (enrollKey.configured && !window.confirm(i18n.global.t('agent.keyRegenerateConfirm'))) return
  enrollKey.loading = true
  try {
    const result = await api('api/agents/enrollment-key', { method: 'POST', body: '{}' })
    const commands = emptyKeyCommands()
    for (const name of Object.keys(commands) as KeyCommandName[]) commands[name] = String(result[name] || '')
    Object.assign(enrollKey, {
      configured: true,
      panel_url: result.panel_url || enrollKey.panel_url,
      key: result.key || '',
      ...commands,
    })
  } catch (error: any) { push.error({ message: error?.message || i18n.global.t('agent.createFailed') }) }
  finally { enrollKey.loading = false }
}
const revokeEnrollmentKey = async () => {
  if (!window.confirm(i18n.global.t('agent.keyRevokeConfirm'))) return
  enrollKey.loading = true
  try {
    await api('api/agents/enrollment-key/revoke', { method: 'POST', body: '{}' })
    Object.assign(enrollKey, { configured: false, key: '', ...emptyKeyCommands() })
  } catch (error: any) { push.error({ message: error?.message || i18n.global.t('agent.createFailed') }) }
  finally { enrollKey.loading = false }
}
const monitorEnrollment = computed(() => controllerMode.value.monitor_only)
const localPackage=ref(false),installArch=ref('amd64'),installTune=ref('off')
const localPairing=computed(()=>!monitorEnrollment.value&&/\/agent\/v1\/(?:pair|enroll)#[\w-]{32,128}$/.test(enroll.pairURL))
const packageName=computed(()=>'./1s-ui-linux-'+installArch.value+'.run')
const tuneFlag=computed(()=>installTune.value==='off'?'':' --tune '+installTune.value)
const preflightCommand=computed(()=>'bash '+packageName.value+' --check --client'+tuneFlag.value)
const installCommand=computed(()=>'sudo bash '+packageName.value+' --client --join-prompt'+tuneFlag.value)
watch(()=>enroll.visible,open=>{if(open){localPackage.value=false;installTune.value='off'}})
const primaryCommand = computed(() => monitorEnrollment.value ? enroll.command : enroll.managedCommand)
const pairedOnline = computed(() => nodes.value.some(node => node.id === pairID.value && node.online))
const closeEnrollment = () => { enroll.visible = false; if (enroll.pairURL) void loadNodes() }
function billingMeta(meta:AgentNodeMeta,limit:number) {
  const reset=Number(meta.traffic_reset_day)
  const bytes=Math.round(Number(limit)*1024**3)
  if(!Number.isSafeInteger(bytes)||bytes<0||!Number.isInteger(reset)||reset<1||reset>31) throw new Error(t('topo.invalidBill'))
  if(meta.renewal_url && !renewalLink(meta.renewal_url)) throw new Error(t('topo.badSite'))
  if(meta.monthly_due_day&&!/^([01]\d|2[0-3]):[0-5]\d$/.test(meta.monthly_due_time)) throw new Error(t('topo.badClock'))
  return {...meta,traffic_limit:bytes,traffic_reset_day:reset,monthly_due_time:meta.monthly_due_day?meta.monthly_due_time:''}
}
const createEnrollmentAPI = async () => {
  enroll.apiLoading = true
  try {
    const result = await api('api/agents', { method:'POST', body:JSON.stringify({name:pairName.value.trim(),panel_url:pairBase.value.trim(),meta:billingMeta(enroll.meta,enroll.trafficLimitGiB)}) });pairID.value=Number(result.node?.id)||0
    enroll.pairURL = result.simple_address || result.connect_url || ''
    enroll.pairExpiresAt = Number(result.pair_expires_at || 0)
    enroll.command = result.command || ''
    enroll.managedCommand = result.managed_command || ''
    enroll.cnManagedCommand = (monitorEnrollment.value ? result.cn_command : result.cn_managed_command) || ''
  } catch (error: any) { push.error({ message: error?.message || i18n.global.t('agent.createFailed') }) }
  finally { enroll.apiLoading = false }
}
const rotateNode = async (node: AgentNode) => {
  try {
    const result = await api(`api/agents/${node.id}/rotate`, { method: 'POST', body: '{}' })
    pairID.value = node.id
    Object.assign(enroll, {
      visible: true,
      apiLoading: false,
      pairURL: result.simple_address || result.connect_url || result.pair_url || '',
      pairExpiresAt: Number(result.pair_expires_at || 0),
      command: result.command,
      managedCommand: result.managed_command || '',
      cnManagedCommand: (monitorEnrollment.value ? result.cn_command : result.cn_managed_command) || '',
    })
  } catch (error: any) { push.error({ message: error?.message || i18n.global.t('agent.rotateFailed') }) }
}
const openLocalConnect = () => Object.assign(connect, { visible: true, loading: false, url: '', publicUrl: publicPanelUrl(localConnection.public_url) || publicPanelUrl(), insecure: false })
const loadControllerMode = async () => {
  controllerModeLoading.value = true
  await dataStore.loadControllerMode(true)
  controllerModeLoading.value = false
}
const loadLocalConnection = async () => {
  try {
    const result = await api('api/agents/local-connection')
    Object.assign(localConnection, { supported: false, installed: false, configured: false, running: false, panel_url: '', public_url: '', insecure: false }, result || {})
  } catch { /* unsupported platforms remain read-only */ }
}
const enableControllerMode = async () => {
  controllerModeLoading.value = true
  try {
    const result = await api('api/controller-mode', { method: 'POST', body: JSON.stringify({ profile: 'full' }) })
    dataStore.assignControllerMode(result)
    void loadNodes()
    push.success({ message: i18n.global.t('setting.roleUpdated') })
  } catch (error: any) {
    push.error({ message: error?.message || serverRequirementText.value })
  } finally { controllerModeLoading.value = false }
}
const connectToController = async () => {
  if (connect.loading) return
  if (localConnection.configured && !window.confirm(i18n.global.t('agent.reconnectConfirm'))) return
  connect.loading = true
  try {
    const result = await api('api/agents/connect-local', {
      method: 'POST',
      body: JSON.stringify({ connect_url: connect.url.trim(), public_url: publicPanelUrl(connect.publicUrl), insecure: connect.insecure }),
    })
    connect.visible = false
    push.success({ message: i18n.global.t('agent.connectSuccess', { panel: result?.panel_url || '-' }) })
    await loadLocalConnection()
  } catch (error: any) {
    push.error({ message: error?.message || i18n.global.t('agent.connectFailed') })
  } finally { connect.loading = false }
}
const disconnectController = async () => {
  if (!window.confirm(i18n.global.t('agent.disconnectConfirm'))) return
  connect.loading = true
  try {
    const result = await api('api/agents/disconnect-local', { method: 'POST', body: '{}' })
    Object.assign(localConnection, result || { configured: false, running: false, panel_url: '' })
    connect.visible = false
    push.success({ message: i18n.global.t('agent.disconnectSuccess') })
  } catch (error: any) {
    push.error({ message: error?.message || i18n.global.t('agent.connectFailed') })
  } finally { connect.loading = false }
}
const openEdit = (node: AgentNode) => {
  const meta = { ...defaultMeta() }
  for (const key of Object.keys(meta) as (keyof AgentNodeMeta)[]) {
    if (node[key] != null) (meta as any)[key] = node[key]
  }
  if (!meta.monthly_due_time) meta.monthly_due_time='23:59'
  if (!meta.billing_cycle) meta.billing_cycle = 30
  Object.assign(edit, {
    visible: true, loading: false, id: node.id, name: node.name, originalHost: node.public_host || '',
    publicHost: maskedAddress(node.public_host) || node.public_host || '', meta,
    expireDate: dateInput(node.expire_at), trafficLimitGiB: node.traffic_limit ? node.traffic_limit / 1024 ** 3 : 0,
  })
}
const saveNode = async () => {
  edit.loading = true
  try {
    const meta: AgentNodeMeta = {
      ...billingMeta(edit.meta,edit.trafficLimitGiB),
      price: Number(edit.meta.price) || 0,
      sort_weight: Math.trunc(Number(edit.meta.sort_weight) || 0),
      // Expiry is the end of the chosen local day.
      expire_at: edit.expireDate ? Math.floor(new Date(`${edit.expireDate}T23:59:59`).getTime() / 1000) : 0,
    }
    const public_host = publicHostForSave(edit.publicHost, edit.originalHost)
    if (public_host === undefined) throw new Error(t('review.invalidIP'))
    await api(`api/agents/${edit.id}`, { method: 'PATCH', body: JSON.stringify({ name: edit.name.trim(), public_host, meta }) })
    edit.visible = false
    push.success({ message: i18n.global.t('agent.updateSuccess') })
    await loadNodes()
  } catch (error: any) { push.error({ message: error?.message || i18n.global.t('agent.updateFailed') }) }
  finally { edit.loading = false }
}
const askDelete = (node: AgentNode) => Object.assign(removeDialog, { visible: true, loading: false, node })
const deleteNode = async () => {
  if (!removeDialog.node) return
  removeDialog.loading = true
  try {
    await api(`api/agents/${removeDialog.node.id}/delete`, { method: 'POST', body: '{}' })
    removeDialog.visible = false
    await loadNodes()
  } catch (error: any) { push.error({ message: error?.message || i18n.global.t('agent.deleteFailed') }) }
  finally { removeDialog.loading = false }
}

const openDetail = (node: AgentNode) => void router.push(`/agents/${node.id}`)
const manageInbounds = (node: AgentNode) => { if (canControl.value && node.managed) void router.push(`/agents/${node.id}/inbounds`) }
const toggleSelect = (id: number, enabled: boolean | null) => {
  if (enabled && !selected.value.includes(id)) selected.value.push(id)
  if (!enabled) selected.value = selected.value.filter(value => value !== id)
}
const toggleExpand = (id: number) => {
  expanded.value = expanded.value.includes(id) ? expanded.value.filter(value => value !== id) : [...expanded.value, id]
}
const selectAllControllable = () => { selected.value = filteredNodes.value.filter(node => node.controllable).map(node => node.id) }
const batchCmd = async (type: string, args?: Record<string, any>) => {
  if (!canControl.value || !selected.value.length) return
  batch.loading = true
  try {
    batch.results = await api('api/agents/batch-command', { method: 'POST', body: JSON.stringify({ ids: selected.value, type, args: args || {} }) }) || []
    batch.resultVisible = true
    push.success({ message: `${batch.results.filter((item: any) => item.ok).length}/${batch.results.length} OK` })
    await loadNodes()
  } catch (error: any) { push.error({ message: error?.message || i18n.global.t('agent.controlFailed') }) }
  finally { batch.loading = false }
}

const latencyLabel = (node: AgentNode) => {
  const sample = currentLatency(node,sampledAt.value)
  return sample?.last_ms != null ? sample.last_ms + ' ms' : '—'
}
const loadText = (node: AgentNode) => {
  const load = node.report.load?.load1
  const parts = [load == null ? '-' : load.toFixed(2)]
  if (node.report.tcp_conns != null || node.report.udp_conns != null) parts.push(`TCP ${node.report.tcp_conns ?? 0} · UDP ${node.report.udp_conns ?? 0}`)
  return parts.join(' · ')
}
const nodeFacts = (node: AgentNode) => [
  { label: 'CPU', value: node.report.cpu_model ? `${node.report.cpu_model} (x${node.report.cpu_cores || '?'})` : `${node.report.cpu_cores || '-'} ${t('agent.cpuCores')}` },
  { label: t('monitor.arch'), value: node.report.arch || '-' },
  { label: t('monitor.virtualization'), value: node.report.virtualization || '-' },
  { label: t('monitor.os'), value: [osName(node), node.report.kernel].filter(Boolean).join(' · ') || '-' },
  { label: t('monitor.ram'), value: usageText(node.report.memory) },
  { label: t('monitor.swap'), value: usageText(node.report.swap) },
  { label: t('agent.disk'), value: usageText(node.report.disk) },
  { label: t('monitor.loadConns'), value: loadText(node) },
  ...(statVisible.value.address===false?[]:[{ label: t('agent.addresses'), value: monitorAddresses(node).join(', ') }]),
  { label: t('agent.lastSeen'), value: node.last_seen ? new Date(node.last_seen * 1000).toLocaleString() : '-' },
]
const copy = async (value: string) => {
  try { await copyText(value); push.success({ message: i18n.global.t('success') }) }
  catch { push.error({ message: i18n.global.t('failed') }) }
}

watch([wall, () => statVisible.value.speed], ([show, speed]) => {
  if (show || speed !== false) void loadTimeline()
})
watch([() => route.query.inspect, loaded], ([action,ready]) => {
  if (!ready || typeof action !== 'string' || !controllerMode.value.enabled) return
  if (action === 'replay') void openReplay()
  else if (action === 'wall') wall.value = nodes.value.length > 0
  else if (action === 'attention') { if (nodes.value.length && !beforeAttention) toggleAttention() }
  else if (action === 'enroll') openEnrollment()
  else return
  const {inspect,...query} = route.query
  void router.replace({query})
})

function schedulePoll(){
  if(refreshTimer)window.clearInterval(refreshTimer)
  const seconds=prefs.value.limits.refresh
  if(seconds && controllerMode.value.enabled)refreshTimer=window.setInterval(()=>{if(!document.hidden)void loadNodes()},seconds*1000)
}
watch([()=>prefs.value.limits.refresh,()=>controllerMode.value.enabled],schedulePoll)
onMounted(() => {
  void Promise.all([loadControllerMode().then(loadNodes), loadLocalConnection()]).then(()=>{
    if((route.query.join==='relay' || route.query.join==='server') && controllerMode.value.enabled) openEnrollment()
    const node=nodes.value.find(n=>n.id===Number(route.query.billing))
    if(node) renewals.value?.open(node)
  })
  document.addEventListener('visibilitychange', handleVisibilityChange)
  document.addEventListener('keydown', handleKey)
  schedulePoll()
})
onBeforeUnmount(() => {
  cancel.abort()
  timelineRead?.abort()
  if (refreshTimer) window.clearInterval(refreshTimer)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  document.removeEventListener('keydown', handleKey)
})
</script>

<style scoped>
.monitor-page {
  container:monitor / inline-size;
  --caption: rgba(var(--v-theme-on-surface),.66);
  --line: rgba(var(--v-theme-on-surface),.09);
  --control-height: 38px;
  display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px;
  font-variant-numeric: tabular-nums;
}
.monitor-title, .heading-actions, .batch-bar,
.control-bar, .filters, .view-actions, .segments, .picker, .sort-field {
  display: flex; align-items: center; gap: 8px;
}
.monitor-heading, .heading-actions, .batch-bar, .control-bar { flex-wrap: wrap; }
.monitor-title { gap: 12px; flex-wrap:wrap; }
.update-time {display:flex;align-items:center;gap:inherit}
.monitor-title time { display:flex; align-items:center; gap:7px; color:var(--caption); font-size:.8rem; }
.monitor-title time i { width:7px; height:7px; border-radius:50%; background:#10b981; box-shadow:0 0 0 4px #10b98118; }
.monitor-title time.stale i { background:#e57935; box-shadow:none; }
.monitor-title [data-slot=button] {color:var(--caption)}
.install-options{display:grid;gap:12px;grid-template-columns:repeat(auto-fit,minmax(min(100%,185px),1fr));margin-bottom:14px}
.install-options p{grid-column:1/-1;font-size:.84rem;color:var(--ui-secondary);line-height:1.6}
.welcome-fleet {
  position:relative; isolation:isolate; display:grid; grid-template-columns:1fr 47%; min-height:clamp(275px,29vw,380px);
  background:var(--instrument); border:1px solid color-mix(in srgb,var(--signal-blue) 15%,var(--ui-separator));
  color:var(--ui-label); border-radius:calc(var(--ops-radius) + 4px); overflow:hidden; box-shadow:var(--ui-shadow);
}
.welcome-fleet::before {content:"";pointer-events:none;position:absolute;inset:0;z-index:-1;
  background:radial-gradient(circle,var(--signal-blue) .65px,transparent 1px) 0 0/15px 15px;
  opacity:.3;mask-image:linear-gradient(110deg,transparent 20%,black 75%,transparent);}
.welcome-fleet > div:first-child { align-self:center; padding:clamp(20px,3.4vw,54px); }
.welcome-fleet h2 { margin:0; font-size:clamp(1.4rem,2.2vw,2rem); }
.welcome-fleet p { color:var(--ui-secondary); margin:10px 0 25px; max-width:29em; font-size:.92rem; }
.issues,.reasons { display:flex; gap:6px; flex-wrap:wrap; align-items:center; }
.issues { padding:8px 12px; background:var(--ops-surface); border:1px solid var(--ops-border); border-radius:var(--ops-radius); }
.issues button, .reasons button { display:inline-flex; align-items:center; gap:4px; font-size:.81rem; min-height:34px; padding:4px 10px; border-radius:var(--ui-radius-control); }
.issues .dismiss { margin-inline-start:auto; }
.issues button:disabled { opacity:.5; }
.issues button:is([aria-pressed=true],:enabled:hover) { background:rgba(var(--v-theme-primary),.1); color:var(--ui-link); }
.reasons button { background:rgba(var(--v-theme-warning),.10); color:rgb(var(--v-theme-warning)); min-height:26px; padding:3px 6px; font-weight:500; font-size:.745rem; }
.reasons button:hover { text-decoration:underline; }
.control-bar { gap: 10px; min-width: 0; font-size: .84rem; scroll-margin-block:90px 180px; }
.control-bar:focus { outline:none; }
.control-bar button:focus-visible, .issues button:focus-visible { outline:2px solid var(--ui-link); outline-offset:1px; }
.filter-recap { display:flex;align-items:center;gap:5px 10px;flex-wrap:wrap;order:3;width:100%;font-size:.81rem;color:var(--ui-secondary); }
.filter-recap button {display:inline-flex;align-items:center;gap:5px;min-height:30px;max-width:100%;padding:3px 9px;color:var(--ui-link);background:rgba(var(--v-theme-primary),.08);border-radius:8px}
.filter-recap bdi {max-width:16em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.filter-recap .reset {margin-inline-start:auto;background:transparent}
.filter-recap button:hover {background:rgba(var(--v-theme-primary),.14)}
@media (min-width:741px) { .mobile-select,.mobile-compare {display:none} }
@media (min-width:741px) and (max-width:959px), (min-width:1131px) { .mobile-tune {display:none} }
@media (min-width:960px) and (max-width:1130px) { .monitor-heading .tune-action {display:none} }
.view-actions { margin-inline-start:auto; }
.segments { gap: 2px; padding: 3px; background: rgba(var(--v-theme-on-surface),.065); border-radius: 11px; }
:where(.monitor-page) button:where(:not(.v-btn, .tool, [data-slot])) { border: 0; background: transparent; font: inherit; padding: 0; }
.control-bar button::before, .node-footer button::before, .node-table button::before { content: none; }
.segments button, .tool, .sort-field button, .node-footer button, .col-expand button {
  display: inline-flex; justify-content: center; align-items: center; gap: 6px;
  color: var(--caption); border-radius: 8px;
  transition: color var(--ui-duration) var(--ui-ease), background-color var(--ui-duration) var(--ui-ease);
}
.segments button { height: calc(var(--control-height) - 6px); min-width: 36px; padding-inline: 8px; font-weight: 500; }
.status-picker button { padding-inline: 13px; }
.status-picker button span { font-size: .8rem; }
.segments button[aria-pressed=true] {
  color: var(--ui-label); background: var(--ui-segment-fill); box-shadow: var(--ui-segment-shadow); font-weight: 600;
}
.segments button[aria-pressed=true] span, .view-picker button[aria-pressed=true],
.control-bar .active, .empty-state button { color: var(--ui-link); }
.tool, .picker, .sort-field {
  height: var(--control-height); background: var(--ops-surface);
  border-radius: var(--ui-radius-control); border: 1px solid var(--line);
}
.search-field { margin-inline-start:auto; flex:1 1 140px; max-width:270px; }
.picker:focus-within { outline: 2px solid var(--ui-accent); }
.picker { position: relative; min-width: 0; gap: 6px; padding-inline: 11px 8px; }
.picker .v-icon { color: var(--caption); flex-shrink: 0; }
.picker span { max-width: 8em; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.picker select { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; cursor: pointer; font-size: 16px; }
.sort-field { min-width: 0; gap: 0; }
.sort-field .picker { background: none; border: 0; height: 100%; }
.sort-field button { flex-shrink: 0; width: var(--control-height); height: 100%; border-inline-start: 1px solid var(--line); border-radius: 0 10px 10px 0; }
.filter-toggle.tool { display:none; }
.tool { width: var(--control-height); color: var(--ui-label); }
.tool:disabled { opacity: .4; cursor: default; }
.control-bar button:enabled:hover, .node-footer button:hover { color: var(--ui-link); }
.batch-bar { padding: 10px 12px; border: 1px solid rgba(var(--v-theme-primary), .25); border-radius: 10px; background: rgba(var(--v-theme-primary), .06); }
.batch-shell { flex: 1 1 190px; max-width: 260px; }
.empty-state { padding: 50px 16px; text-align: center; color: var(--caption); display: grid; justify-items: center; gap: 8px; }
.empty-state strong { color: var(--ui-label); font-weight: 550; }
.empty-state button { padding: 8px; }

:global(.app-page:has(.monitor-page .node-grid--wide)) { width: 100%; max-width: 1920px !important; }
.node-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(320px, 100%), 1fr)); gap: 15px; align-items: start; }
.node-grid--fixed { grid-template-columns: repeat(var(--columns), minmax(min(170px, 100%), 1fr)); overflow-x: auto; gap: 12px; }
.node-grid--wide .node-card { padding-inline: 13px; }
.node-card {
  container-type: inline-size;
  min-width:0;gap:8px;padding:16px 18px 12px;box-shadow:var(--ui-shadow);
  cursor:pointer; transition:border-color var(--ui-duration) var(--ui-ease);
}
.node-card:hover, .node-card:focus-within { border-color: rgba(var(--v-theme-primary), .38); }
.node-card--selected { border-color: var(--ui-accent); }
.node-card--offline { background-image:linear-gradient(145deg,rgba(var(--v-theme-warning),.055),transparent 44%); }
.node-card--offline .node-card__body { opacity: .78; }
.node-card__head, .node-card__identity, .node-card__status, .info-row, .network-rates, .node-footer {
  display: flex; align-items: center; justify-content: space-between; min-width: 0; gap: 6px;
}
.node-card__head { margin-inline-end: -6px; }
.node-card__identity { justify-content: flex-start; gap: 9px; }
.path-count { display:inline-flex;align-items:center;gap:5px;color:var(--ui-link);font-size:.76rem;line-height:1.6;min-height:25px;justify-self:start;align-self:flex-start;width:fit-content; }
.path-count:hover { text-decoration:underline; }
.node-card__identity :deep(.region-flag) { flex-shrink: 0; font-size: 1.13rem; border-radius: 3px; }
.node-card__identity a {
  font-size: 1.03rem; font-weight: 600; letter-spacing: -.015em; line-height: 1.4;
  color: inherit; text-decoration: none; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.node-card__status { gap: 5px; flex-shrink: 0; }
.node-card__status :deep(.v-selection-control) { flex: none; --v-selection-control-size: 26px; }
.node-card__status :deep(.v-selection-control .v-icon) { font-size: 17px; opacity: .6; }
.node-card__status :deep(.v-selection-control--dirty .v-icon) { opacity: 1; }
.status-badge { display:inline-flex; align-items:center; gap:5px; font-size:.73rem; font-weight:550; white-space:nowrap; color:rgb(var(--v-theme-success)); background:rgba(var(--v-theme-success),.08); border-radius:16px; padding:2px 8px; }
.status-badge::before { content:''; width:6px; height:6px; border-radius:50%; background:#10bb87; }
.status-badge--off { color:rgb(var(--v-theme-error)); background:rgba(var(--v-theme-error),.09); }
.status-badge--off::before { background:currentColor; }
.node-card :deep(.server-location) { flex-wrap: nowrap; color: var(--caption); font-size: .775rem; }
.node-runtime { display: grid; gap: 10px; min-width: 0; align-content: start; }
.node-card__body { display: grid; grid-template-columns: minmax(0,1fr); gap: 10px; }
.usage-stack { border-top:1px solid var(--line); padding-top:12px; display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:14px; margin-top:5px; }
.usage-stack :deep(.usage-bar__head) { flex-wrap:wrap; gap:1px 3px; font-size:.775rem; }
.usage-stack :deep(.usage-bar__head span), .usage-stack :deep(.usage-bar__detail) { color:var(--caption); }
.usage-stack :deep(.usage-bar__head strong) { font-weight:600; }
.usage-stack :deep(.usage-bar__detail) { font-size:.69rem; line-height:1.45; }
.node-card :deep(.usage-bar__track) { height:5px; }
.node-runtime .spark { min-width:0; height:50px; margin-block:-2px -5px; border-radius:5px; }
.node-runtime .spark:hover { background:rgba(var(--v-theme-primary),.04); }
.node-runtime :deep(.usage-bar__head) { font-size:.75rem; }
.info-row, .network-rates { color: var(--caption); font-size: .765rem; flex-wrap: wrap; }
.info-row strong { font-weight: 500; color: var(--ui-label); }
.info-row--sub { margin-top: -5px; }
.network-rates { font-variant-numeric:tabular-nums; padding-bottom:10px; border-bottom:1px solid var(--line); font-size:.81rem; font-weight:550; color:var(--ui-label); }
.network-rates bdi, .specs span { display: inline-flex; align-items: center; gap: 3px; }
.network-rates bdi:first-child .v-icon { color: var(--ui-accent); }
.network-rates bdi:nth-child(2) .v-icon { color: #13ae86; }
.core-badges { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.core-badge { padding: 1px 5px; border-radius: 4px; font-size: .7rem; background: var(--ui-control); color: var(--caption); }
.core-badge--on { color: rgb(var(--v-theme-success)); background: rgba(var(--v-theme-success), .12); }
.node-footer { cursor: default; margin-block-start: -3px; }
.node-footer button, .col-expand button { min-width: 28px; min-height: 28px; margin-inline-start: auto; }
.node-card :deep(.price-tag) { white-space: normal; overflow-wrap: anywhere; }
@container (max-width: 283px) {
  .usage-stack { grid-template-columns:1fr; gap:7px; }
  .usage-stack :deep(.usage-bar) { display:grid; grid-template-columns:1fr auto; align-items:center; }
  .usage-stack :deep(.usage-bar__detail) { grid-area:1/2; }
  .usage-stack :deep(.usage-bar__track) { grid-column:1/-1; }
}
@container (max-width: 250px) {
  .node-card__head { flex-direction: column; align-items: stretch; gap: 2px; }
  .node-card__identity { max-width: 100%; }
  .node-card__status { justify-content: space-between; }
  .node-card :deep(.server-location) { flex-direction: column; align-items: flex-start; gap: 2px; }
  .usage-stack :deep(.usage-bar__detail) { font-size: .68rem; }
}
@container (max-width: 215px) {
  .usage-stack :deep(.usage-bar__detail) { display: none; }
  .network-rates, .specs { flex-direction: column; align-items: flex-start; }
}

.node-table-wrap { overflow-x: auto; border: 1px solid var(--ops-border); border-radius: var(--ops-radius); background: var(--ops-surface); }
.node-table { width: 100%; min-width: 980px; border-collapse: collapse; font-size: 0.82rem; }
.node-table th { padding: 10px 8px; text-align: start; font-weight: 500; color: rgba(var(--v-theme-on-surface), 0.62); white-space: nowrap; cursor: pointer; user-select: none; border-bottom: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); }
.node-table td { padding: 9px 8px; white-space: nowrap; border-bottom: 1px solid rgba(var(--v-border-color), calc(var(--v-border-opacity) * 0.7)); }
.node-table thead { background: rgba(var(--v-theme-on-surface),.024); }
.node-table th button { display: inline-flex; align-items: center; gap: 2px; color: inherit; }
.node-table th[aria-sort] { color: var(--ui-link); }
.traffic-pair span { display: flex; align-items: center; gap: 3px; }
.traffic-pair span:first-child .v-icon { color: var(--ui-accent); }
.traffic-pair span + span { color: var(--caption); margin-top: 3px; }
.traffic-pair span + span .v-icon { color: #13ae86; }
.node-row { cursor: pointer; transition: background-color var(--ui-duration) var(--ui-ease); }
.node-row:hover, .node-row--open { background: rgba(var(--v-theme-primary), 0.05); }
.node-row--offline { opacity: 0.72; }
.col-expand, .col-menu { width: 34px; cursor: default !important; }
.col-bar { width: 90px; min-width: 70px; }
.col-tags { max-width: 220px; white-space: normal !important; }
.table-name { max-width: 230px; min-width: 168px; display: grid; grid-template-columns: minmax(0,1fr); gap: 2px; }
.table-name a { overflow:hidden; text-overflow:ellipsis; font-weight:600; color:var(--ui-label); }
.table-name :deep(.server-location) { flex-wrap: nowrap; font-size: .75rem; }
.table-name small { color: rgba(var(--v-theme-on-surface), 0.58); font-size: 0.7rem; }
.node-expand td { background: rgba(var(--v-theme-primary), 0.03); padding: 14px 16px; white-space: normal; }
.expand-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 10px 18px; }
.expand-grid span, .expand-grid strong { display: block; }
.expand-grid span { font-weight: 600; font-size: 0.76rem; }
.expand-grid strong { font-weight: 400; font-size: 0.8rem; color: rgba(var(--v-theme-on-surface), 0.72); word-break: break-word; }
.expand-actions { margin-top: 12px; }

.edit-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 12px; }
.edit-grid .span-2 { grid-column: 1 / -1; }
.edit-pair { display: flex; gap: 8px; align-items: flex-start; }
.currency-field { flex: 0 0 90px; }
.flag-preview { min-width: 1.2em; font-size: 1.1rem; }

@container monitor (max-width: 1080px) {
  .control-bar { gap: 8px; }
  .filters, .view-actions { gap: 5px; }
  .status-picker button { padding-inline: 9px; }
}
@container monitor (max-width: 940px) {
  .filters { order: 2; width: 100%; }
  .filter-toggle.tool { display:inline-flex; order:1; }
  .filters:not(.expanded) { display:none; }
}
@media(max-width: 740px) {
  .welcome-fleet { grid-template-columns:1fr; }
  .welcome-fleet .earth { min-height:175px; }
  .issues { padding:7px; gap:4px; }
  .issues button { font-size:.76rem; padding:4px 6px; }
  .monitor-page { gap: 12px; }
  .monitor-heading { gap: 10px; }
  .monitor-heading.empty {flex-wrap:nowrap}
  .monitor-heading.empty .heading-actions {width:auto;flex:none}
  .monitor-heading.empty time:not(.stale) span {display:none}
  .monitor-title { width: 100%; gap: 6px; }
  .monitor-title h1 { margin-inline-end: auto; font-size: 1.45rem; }
  .heading-actions { gap: 6px; width: 100%; }
  .heading-actions :is(.v-btn:not(.v-btn--icon), [data-slot=button]:not([data-size=icon])) { flex-grow: 1; padding-inline: 9px !important; font-size: .8rem; }
  .status-picker button { gap: 4px; padding-inline: 8px; }
  .search-field { order: 1; flex: 1 1 calc(100% - var(--control-height) - 12px); max-width:none; }
  .status-picker:has(button:nth-child(4)) { flex-wrap:wrap; }
  .picker { flex: 1; justify-content: space-between; gap: 3px; padding-inline: 8px; }
  .sort-field { flex: 1.55; }
  .node-grid { gap: 11px; }
  .edit-grid { grid-template-columns: minmax(0, 1fr); }
}
@media(max-width: 460px) {
  .control-bar { gap: 8px 4px; font-size: .8rem; }
  .status-picker button { padding-inline: 7px; }
  .view-picker button { min-width: 31px; padding-inline: 5px; }
  .search-field { min-width: 0; }
  .picker { min-width: 0; justify-content: center; }
  .status-picker button span { font-size: .735rem; }
  .sort-field button { width: 30px; }
}
@media(max-width:740px) {
  .monitor-heading .tune-action,.control-bar .select-servers { display:none; }
  .heading-actions :is(.v-btn,[data-slot=button]) { min-height:40px; }
  .monitor-heading [data-size^=icon],.node-card__status [data-size^=icon] {min-height:40px;min-width:40px}
  .node-card__status [data-size^=icon] {margin-block:-6px}
  .control-bar .segments { min-height:40px; }
  .control-bar .segments button { min-height:34px; }
  .filter-recap button { min-height:36px; }
  .control-bar .tool, .search-field { min-height:40px; }
  .control-bar .picker,.filters,.sort-field { min-width:0; }
  .status-picker { min-width:0; flex-wrap:wrap; }
  .status-picker button { height:auto; overflow-wrap:anywhere; }
}
@media(max-width:380px) { .heading-actions .compare-action {display:none;} }
@media(min-width:381px) and (max-width:740px) { .mobile-compare {display:none;} }
@media(max-width: 380px) {
  .monitor-heading.empty time:not(.stale), .monitor-title time:not(.stale) span {display:none}
  .monitor-title {gap:5px}
  .monitor-title h1 {font-size:1.22rem}
  .monitor-title time {font-size:.72rem;gap:4px}
  .status-picker button { min-width: 0; padding-inline: 5px; }
  .sort-field { flex: 1.8; }
  .picker { padding-inline: 5px; }
  .view-picker button { min-width: 28px; padding-inline: 4px; }
  .tool { width: 34px; }
  .view-actions { gap: 3px; }
  .status-picker button:not([aria-pressed=true]) span { display: none; }
  .heading-actions :deep(.v-btn__prepend), .heading-actions [data-slot=button]:not([data-size=icon]) :deep(svg), .filters > .picker .v-icon:first-child { display: none; }
  .heading-actions :is(.v-btn:not(.v-btn--icon), [data-slot=button]:not([data-size=icon])) { padding-inline: 6px !important; }
}
@media(max-width: 355px) {
  .status-picker button span { display: none; }
  .node-card { padding-inline: 13px; }
}
@media(pointer:coarse) {
  .monitor-page { --control-height: 44px; }
  .node-footer button, .col-expand button { min-width: 40px; min-height: 40px; }
  .monitor-page .node-card__status [data-slot=button] {margin-block:-6px}
}

/* Let the card adapt to the actual space left by the drawer and grid setting. */
@container (min-width: 550px) {
  .node-card__body { grid-template-columns: repeat(2, minmax(0,1fr)); column-gap: 24px; align-items: start; border-top: 1px solid var(--line); padding-top: 14px; }
  .node-card :deep(.server-location) { justify-content:flex-start; gap:14px; }
  .node-card__body .usage-stack { margin:0; gap:14px; grid-template-columns:1fr; }
  .node-runtime .network-rates { border:0; padding:0; }
  .node-card__body :deep(.downstream) { grid-column:2; grid-row:1 / span 2; padding:0 0 0 20px; border:0; border-inline-start: 1px solid var(--line); }
  .node-runtime { row-gap:12px; }
}
@container (min-width: 925px) {
  .node-card__body:has(.downstream) { grid-template-columns: 1.15fr 1fr 1.25fr; align-items:stretch; }
  .node-card__body :deep(.downstream) { grid-column:3; grid-row:1; }
  .node-card__body .usage-stack { align-content:start; gap:18px; }
  .node-card__body .node-runtime { border-inline-start:1px solid var(--line); padding-inline-start:22px; }
  .node-runtime :is(.network-rates,.info-row) { font-size:.86rem; }
  .node-footer { margin-top:0; }
}
@media(max-width:480px) {
  .heading-actions .v-btn :deep(.v-btn__prepend) { display:none }
  .heading-actions :is(.enroll-action,.compare-action) {
    min-width:0;flex-basis:0;height:auto;white-space:normal;text-wrap:balance;overflow-wrap:anywhere;
  }
  .heading-actions:not(:lang(zh)) :is(.enroll-action,.compare-action) :deep(svg) {display:none}
  .monitor-title:not(:lang(zh)) h1 {font-size:1.22rem}
  .monitor-title:not(:lang(zh)) time {font-size:.73rem}
  .heading-actions :is(.v-btn:not(.v-btn--icon), [data-slot=button]:not([data-size=icon])) { padding-inline:6px !important; }
}

</style>
