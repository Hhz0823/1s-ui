<template>
  <div class="settings-grid">
    <aside class="settings-rail">
      <label class="setting-filter">
        <v-icon icon="mdi-magnify" size="18"/>
        <input v-model="find" type="search" :placeholder="$t('networkCenter.tune.find')" :aria-label="$t('networkCenter.tune.find')" @keydown.esc="find=''"/>
      </label>
      <nav :aria-label="$t('pages.settings')">
        <button v-for="item in visibleCategories" :key="item.value" type="button" :aria-current="category===item.value?'page':undefined" @click="choose(item.value)">
          <v-icon :icon="item.icon" size="19"/><span>{{item.title}}</span>
        </button>
        <p v-if="!visibleCategories.length" role="status">{{ $t('networkCenter.tune.none') }}</p>
      </nav>
      <div class="setting-role"><v-icon icon="mdi-server-outline" size="17"/>{{controllerProfileLabel}}</div>
    </aside>
    <div class="settings-body">
      <v-select class="settings-mobile" :aria-label="$t('pages.settings')" :items="categories" :model-value="category"
        :prepend-inner-icon="activeCategory?.icon" hide-details @update:model-value="choose"/>
      <v-progress-linear v-if="loading" indeterminate color="primary"/>
      <div class="settings-actions" :class="{dirty:hasUnsaved}">
        <h2 v-if="category!=='t2'">{{ activeCategory?.title }}</h2>
        <v-tabs v-if="category === 't2'" v-model="tab" density="compact" color="primary" show-arrows>
          <v-tab value="t2">{{ $t('setting.sub') }}</v-tab>
          <v-tab value="t3">{{ $t('setting.jsonSub') }}</v-tab>
          <v-tab value="t4">{{ $t('setting.clashSub') }}</v-tab>
        </v-tabs>
        <v-spacer />
        <span v-if="stateChange" class="text-caption text-warning">{{ $t('net.unsaved') }}</span>
        <v-btn v-if="category === 't0'" variant="text" color="warning" @click="restartApp" :loading="loading" :disabled="hasUnsaved">
          {{ $t('actions.restartApp') }}
        </v-btn>
        <v-btn v-if="hasUnsaved" color="primary" prepend-icon="mdi-check" @click="save" :loading="loading" :disabled="!canSave">
          {{ $t('actions.save') }}
        </v-btn>
      </div>
      <v-alert v-if="invalidNumbers.length" type="warning" variant="tonal" density="compact" class="mb-4">
        <div v-for="key in invalidNumbers" :key="key">{{ settingFieldLabel(key) }} · {{ integerError(key) }}</div>
      </v-alert>
      <v-alert v-if="conflict" type="warning" variant="tonal" density="comfortable" class="mb-4">
        <div>{{ $t(conflict.loadFailed ? 'review.conflict' : 'topo.mergeDraft') }}</div>
        <div v-if="conflictFieldLabels.length" class="d-flex flex-wrap align-center ga-1 mt-2">
          <span class="text-caption font-weight-medium">{{ $t('rule.import.conflict') }}:</span>
          <v-chip v-for="label in conflictFieldLabels" :key="label" size="x-small" color="warning" variant="outlined">{{ label }}</v-chip>
        </div>
        <div class="d-flex flex-wrap align-center ga-2 mt-2">
          <v-btn v-if="conflict.loadFailed" size="small" color="primary" variant="tonal" :loading="loading" @click="retrySyncConflict">
            {{ $t('actions.update') }}
          </v-btn>
          <v-checkbox
            v-else
            v-model="conflict.confirmed"
            density="compact"
            hide-details
            color="primary"
            :disabled="loading"
            :label="$t('topo.acceptDraft')"
          />
          <v-spacer />
          <v-btn size="small" variant="text" :disabled="loading" @click="discardConflict">
            {{ $t('proxyClient.revert') }}
          </v-btn>
        </div>
      </v-alert>
    <v-window v-model="tab" :touch="false" class="settings-pages" :class="{bare:category==='t5'}">
      <v-window-item value="t0">
        <section class="role-section">
          <div class="role-header">
            <div>
              <div class="text-subtitle-1 font-weight-bold">{{ $t('setting.runtimeRoleTitle') }}</div>
              <div class="text-body-2 text-medium-emphasis">{{ $t('setting.runtimeRoleHint') }}</div>
            </div>
          </div>
          <div class="role-profiles" role="group" :aria-label="$t('setting.runtimeRoleTitle')">
            <button v-for="option in controllerProfileOptions" :key="option.value" type="button"
              :aria-pressed="selectedProfile === option.value"
              :disabled="controllerModeLoading || (controllerMode.profile === 'client' && option.value !== 'client' && !controllerMode.can_enable)"
              @click="setControllerMode(option.value)">
              <v-icon :icon="option.icon" size="22"/>
              <v-progress-circular v-if="pendingControllerProfile === option.value" size="17" width="2" indeterminate/>
              <v-icon v-else-if="selectedProfile === option.value" icon="mdi-check-circle" size="17"/>
              <span>{{ option.title }}</span>
            </button>
          </div>
          <p class="role-description"><v-icon icon="mdi-information-outline" size="17"/>{{controllerProfileHint}}</p>
          <div class="role-capacity">
            <span><v-icon icon="mdi-chip" size="16"/>{{ controllerMode.cpu_cores }} CPU</span>
            <span><v-icon icon="mdi-memory" size="16"/>{{ formatMemory(controllerMode.memory_bytes) }}</span>
            <span><v-icon icon="mdi-server-outline" size="16"/>{{ $t('agent.totalServers') }} {{ controllerMode.agent_count }}</span>
            <span v-if="controllerMode.can_enable" class="text-success"><v-icon icon="mdi-check" size="16"/>{{ $t('setting.roleResourceReady') }}</span>
          </div>
          <v-alert v-if="controllerMode.profile === 'client' && !controllerMode.can_enable"
            type="warning" variant="tonal" density="compact" class="mt-3">
            {{ $t('setting.roleResourceBlocked') }} {{ controllerMinimumLabel }}
          </v-alert>
        </section>

        <section class="panel-endpoints">
        <div class="text-subtitle-2 font-weight-bold mb-3">{{ $t('setting.panelBuiltinServer') }}</div>
        <p class="endpoint-hint">{{ $t('setting.frontendAccessHint') }}</p>
        <dl class="endpoint-facts">
          <div><dt>{{ $t('setting.frontendAddress') }}</dt><dd><bdi>{{ frontendAddress }}</bdi></dd></div>
          <div><dt>{{ $t('setting.frontendPort') }}</dt><dd><bdi>{{ frontendPort }}</bdi></dd></div>
          <div><dt>{{ $t('setting.frontendPath') }}</dt><dd><bdi>{{ frontendPath }}</bdi></dd></div>
          <div><dt>{{ $t('setting.backendApiUrl') }}</dt><dd><bdi>{{ backendApiURL }}</bdi></dd></div>
        </dl>
        <v-row>
          <v-col cols="12" sm="6" md="4">
            <v-text-field
              type="number"
              v-model="settings.sessionMaxAge"
              min="0"
              :label="$t('setting.sessionAge')"
              :suffix="$t('date.m')"
              :error-messages="integerError('sessionMaxAge')" hide-details="auto"
              ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field
              type="number"
              v-model="settings.trafficAge"
              min="0"
              :label="$t('setting.trafficAge')"
              :suffix="$t('date.d')"
              :error-messages="integerError('trafficAge')" hide-details="auto"
              ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field
              type="number"
              v-model="settings.statsBucketSeconds"
              min="1"
              :label="$t('setting.statsBucketSeconds')"
              :suffix="$t('date.s')"
              v-tooltip:top="$t('setting.statsBucketSecondsHint')"
              :error-messages="integerError('statsBucketSeconds')" hide-details="auto"
              ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="settings.timeLocation" :label="$t('setting.timeLoc')" hide-details></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field
              v-model="settings.globalReset"
              :label="$t('setting.globalReset')"
              v-tooltip:top="$t('setting.globalResetHint')"
              hide-details
              placeholder="0 0 1 * *"></v-text-field>
          </v-col>
        </v-row>
        </section>
        <section class="xray-install-section">
          <div class="xray-install-header">
            <div>
              <div class="text-subtitle-1 font-weight-bold">{{ $t(xrayInstall.integrated?'networkCenter.integrated':'setting.xrayInstallTitle') }}</div>
              <div class="text-body-2 text-medium-emphasis">{{ $t(xrayInstall.integrated?'networkCenter.integratedHint':'setting.xrayInstallHint') }}</div>
            </div>
            <div class="xray-install-status">
              <v-chip
                :color="xrayInstall.installed ? 'success' : 'default'"
                :prepend-icon="xrayInstall.installed ? 'mdi-check-circle' : 'mdi-download-circle-outline'"
              >
                {{ xrayInstall.installed ? $t('setting.xrayInstalled') : $t('setting.xrayNotInstalled') }}
              </v-chip>
              <v-chip
                v-if="xrayInstall.installed"
                :color="xrayInstall.disabled ? 'warning' : 'primary'"
                :prepend-icon="xrayInstall.disabled ? 'mdi-power-plug-off-outline' : 'mdi-power-plug-outline'"
              >
                {{ xrayInstall.disabled ? $t('setting.xrayDisabled') : $t('setting.xrayEnabled') }}
              </v-chip>
              <v-chip
                v-if="xrayInstall.installed && !xrayInstall.disabled"
                :color="xrayInstall.running ? 'success' : 'default'"
                :prepend-icon="xrayInstall.running ? 'mdi-play-circle' : 'mdi-stop-circle-outline'"
              >
                {{ xrayInstall.running ? $t('setting.xrayRunning') : $t('setting.xrayStopped') }}
              </v-chip>
            </div>
          </div>
          <v-alert
            v-if="!xrayInstall.supported && !xrayInstall.integrated"
            type="warning"
            variant="tonal"
            density="compact"
            class="mt-3"
          >
            {{ $t('setting.xrayInstallUnsupported') }}
          </v-alert>
          <template v-else>
            <v-alert
              v-if="xrayInstall.exclusive_run"
              type="warning"
              variant="tonal"
              density="compact"
              class="mt-3"
            >
              {{ $t('setting.xrayLowResourceHint') }}
            </v-alert>
            <div class="xray-install-facts">
              <v-chip size="small" :color="singboxRunning == null ? 'default' : singboxRunning ? 'success' : 'warning'" variant="tonal" prepend-icon="mdi-chip">
                sing-box · {{ singboxRunning == null ? '—' : $t(singboxRunning ? 'main.info.runningYes' : 'main.info.runningNo') }}
              </v-chip>
              <v-chip v-if="xrayInstall.on_demand" size="small" color="success" variant="tonal" prepend-icon="mdi-power-settings">
                {{ $t('setting.xrayOnDemand') }}
              </v-chip>
              <v-chip v-if="xrayInstall.exclusive_run" size="small" color="warning" variant="tonal" prepend-icon="mdi-swap-horizontal-bold">
                {{ $t('setting.xrayExclusiveRuntime') }}
              </v-chip>
              <span>{{ xrayInstall.cpu_cores }} CPU</span>
              <span>{{ formatMemory(xrayInstall.memory_bytes) }}</span>
            </div>
            <v-row v-if="xrayInstall.installed" class="mt-1">
              <v-col cols="12" sm="5">
                <v-text-field :model-value="xrayInstall.version || '-'" :label="$t('setting.xrayVersion')" readonly hide-details />
              </v-col>
              <v-col cols="12" sm="7">
                <v-text-field :model-value="xrayInstall.path || '-'" :label="$t('setting.xrayPath')" readonly hide-details />
              </v-col>
            </v-row>
            <v-alert
              v-if="xrayInstall.installed && !xrayInstall.has_inbounds"
              type="info"
              variant="tonal"
              density="compact"
              class="mt-3"
            >
              {{ $t(xrayInstall.running ? 'setting.xrayIdleHint' : 'setting.xrayNoInboundsHint') }}
            </v-alert>
            <v-alert
              v-else-if="xrayInstall.installed && xrayInstall.has_inbounds && !xrayInstall.integrated"
              type="info"
              variant="tonal"
              density="compact"
              class="mt-3"
            >
              {{ $t('setting.xrayUninstallProtected') }}
            </v-alert>
            <v-alert
              v-if="xrayInstall.install.state !== 'idle'"
              :type="xrayInstall.install.state === 'failed' ? 'error' : xrayInstall.install.state === 'success' ? 'success' : 'info'"
              variant="tonal"
              density="compact"
              class="mt-3"
            >
              {{ xrayInstallStateText }}
            </v-alert>
            <v-alert v-if="xrayGitHubFailed" type="info" variant="tonal" density="compact" class="mt-3" icon="mdi-cloud-alert-outline">
              {{ $t('setting.githubUnreachableHint') }}
            </v-alert>
            <div class="xray-install-actions">
              <v-btn v-if="!xrayInstall.integrated"
                color="primary"
                prepend-icon="mdi-download"
                :loading="xrayInstallLoading || xrayInstallRunning"
                :disabled="!xrayInstall.can_install || xrayInstallActionLoading || xrayInstall.running"
                @click="requestXrayInstall"
              >
                {{ xrayInstall.installed ? $t('setting.xrayReinstall') : $t('setting.xrayInstallNow') }}
              </v-btn>
              <template v-if="xrayInstall.installed">
                <v-btn
                  :color="xrayInstall.disabled ? 'primary' : 'warning'"
                  :variant="xrayInstall.disabled ? 'elevated' : 'tonal'"
                  :prepend-icon="xrayInstall.disabled ? 'mdi-power-plug-outline' : 'mdi-power-plug-off-outline'"
                  :loading="xrayInstallAction === 'enabled'"
                  :disabled="xrayInstallActionLoading || xrayInstallRunning"
                  @click="setXrayEnabled(xrayInstall.disabled)"
                >
                  {{ xrayInstall.disabled ? $t('setting.xrayEnable') : $t('setting.xrayDisable') }}
                </v-btn>
                <v-btn
                  v-if="!xrayInstall.disabled"
                  :color="xrayInstall.running ? 'warning' : 'success'"
                  variant="tonal"
                  :prepend-icon="xrayInstall.running ? 'mdi-stop' : 'mdi-play'"
                  :loading="xrayInstallAction === 'runtime'"
                  :disabled="xrayInstallActionLoading || xrayInstallRunning || (xrayInstall.on_demand && !xrayInstall.running && !xrayInstall.has_inbounds)"
                  @click="xrayInstall.running ? stopXray() : startXray()"
                >
                  {{ xrayInstall.running ? $t('setting.xrayStop') : $t('setting.xrayStart') }}
                </v-btn>
                <v-btn
                  v-if="!xrayInstall.has_inbounds"
                  variant="outlined"
                  prepend-icon="mdi-plus-circle-outline"
                  :disabled="xrayInstallActionLoading || xrayInstallRunning"
                  @click="openXrayInbounds"
                >
                  {{ $t('setting.xrayAddInbound') }}
                </v-btn>
                <v-btn v-if="!xrayInstall.integrated"
                  color="error"
                  variant="text"
                  prepend-icon="mdi-delete-outline"
                  :loading="xrayInstallAction === 'uninstall'"
                  :disabled="xrayInstallActionLoading || xrayInstallRunning || xrayInstall.has_inbounds"
                  @click="uninstallXray"
                >
                  {{ $t('setting.xrayUninstall') }}
                </v-btn>
              </template>
            </div>
            <div v-if="!xrayInstall.integrated" class="text-caption text-medium-emphasis mt-2">{{ $t('setting.xrayInstallSafetyHint') }}</div>
          </template>
        </section>

      </v-window-item>
      <v-window-item value="t7">
        <section class="reverse-proxy-section">
          <div class="reverse-proxy-header">
            <div>
              <div class="text-subtitle-1 font-weight-bold">{{ $t('setting.reverseProxyTitle') }}</div>
              <div class="text-body-2 text-medium-emphasis">{{ $t('setting.reverseProxyHint') }}</div>
            </div>
            <div class="reverse-proxy-status">
              <v-chip
                size="small"
                :color="reverseProxyStatus.running ? 'success' : 'warning'"
                :prepend-icon="reverseProxyStatus.running ? 'mdi-check-circle' : 'mdi-alert-circle-outline'"
              >
                {{ reverseProxyStatus.running ? $t('setting.reverseProxyRunning') : $t('setting.reverseProxyStopped') }}
              </v-chip>
              <v-chip
                size="small"
                :color="reverseProxyStatus.managed ? 'primary' : 'default'"
                prepend-icon="mdi-shield-check-outline"
              >
                {{ reverseProxyStatus.managed ? $t('setting.reverseProxyManaged') : $t('setting.reverseProxyUnmanaged') }}
              </v-chip>
              <v-btn
                icon="mdi-refresh"
                size="small"
                variant="text"
                :loading="reverseProxyLoading"
                :aria-label="$t('setting.reverseProxyRefresh')"
                @click="loadReverseProxy"
              ></v-btn>
            </div>
          </div>

          <v-alert
            v-if="!reverseProxyStatus.supported"
            type="warning"
            variant="tonal"
            density="compact"
            class="mt-4"
          >
            {{ $t('setting.reverseProxyUnsupported') }}
          </v-alert>
          <v-alert
            v-else-if="reverseProxyStatus.running && !reverseProxyStatus.managed"
            type="warning"
            variant="tonal"
            density="compact"
            class="mt-4"
          >
            {{ $t('setting.reverseProxyCustomConfig') }}
          </v-alert>
          <v-alert
            v-else-if="!selectedReverseProxyInstalled"
            type="info"
            variant="tonal"
            density="compact"
            class="mt-4"
          >
            {{ $t('setting.reverseProxyNotInstalled') }}
          </v-alert>

          <v-row class="mt-1">
            <v-col cols="12" sm="6" md="4">
              <v-select
                v-model="reverseProxyConfig.engine"
                :items="reverseProxyEngineOptions"
                item-title="title"
                item-value="value"
                :label="$t('setting.reverseProxyEngine')"
                hide-details
              ></v-select>
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-text-field
                v-model.trim="reverseProxyConfig.domain"
                :label="$t('setting.reverseProxyDomain')"
                :placeholder="$t('setting.reverseProxyDomainPlaceholder')"
                hide-details
                clearable
              ></v-text-field>
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-text-field
                :model-value="reverseProxyUpstream"
                :label="$t('setting.reverseProxyUpstream')"
                prepend-inner-icon="mdi-server-network"
                readonly
                hide-details
              ></v-text-field>
            </v-col>
            <v-col cols="12">
              <v-text-field
                :model-value="reverseProxyPublicURL"
                :label="$t('setting.reverseProxyPublicURL')"
                prepend-inner-icon="mdi-open-in-new"
                readonly
                hide-details
              ></v-text-field>
            </v-col>
          </v-row>

          <div class="reverse-proxy-actions">
            <v-btn
              color="primary"
              prepend-icon="mdi-shield-sync-outline"
              :loading="reverseProxyLoading"
              :disabled="!canApplyReverseProxy"
              @click="applyReverseProxy"
            >
              {{ $t('setting.reverseProxyApply') }}
            </v-btn>
            <span class="text-caption text-medium-emphasis">{{ $t('setting.reverseProxyRestartHint') }}</span>
          </div>
        </section>

      </v-window-item>

      <v-window-item value="updates" :eager="sourceDirty">
        <section class="version-section">
          <div class="version-header">
            <div class="version-pair">
              <label>{{ $t('setting.versionCurrent') }}
                <input data-current readonly dir="ltr" :value="versionInfo.current || '—'" :title="versionInfo.current"/>
              </label>
              <v-icon :icon="sameVersion && versionInfo.latest ? 'mdi-equal' : 'mdi-arrow-right'" size="20"/>
              <label>{{ $t('fleet.channelVersion') }}
                <input readonly dir="ltr" :value="channelVersion || '—'" :title="channelVersion"/>
              </label>
            </div>
            <v-btn
              prepend-icon="mdi-refresh"
              variant="tonal"
              :loading="versionLoading"
              :disabled="sourceDirty || (versionUpdating && !pollPaused)" @click="loadVersion()"
            >
              {{ $t('setting.versionCheckNow') }}
            </v-btn>
          </div>
          <p v-if="sourceDirty" class="release-info" role="status">{{ $t('fleet.saveCheck') }}</p>
          <p v-else-if="sourceStale" class="release-info text-warning" role="status">{{ $t('fleet.stale') }}</p>
          <p v-else-if="!versionUpdating && (versionInfo.latest || versionInfo.update_available)"
            class="release-info" :class="{matched:sameVersion}" role="status">
            <v-icon :icon="sameVersion ? 'mdi-check-circle-outline' : 'mdi-information-outline'" size="18"/>
            {{ $t(versionInfo.update_available ? 'setting.versionAvailable' : sameVersion ? 'setting.versionUpToDate' : 'fleet.otherVersion') }}
          </p>
          <v-alert
            v-if="versionInfo.update.state !== 'idle' || pollPaused"
            :type="pollPaused ? 'warning' : versionInfo.update.state === 'failed' ? 'error' : 'info'"
            variant="tonal"
            density="compact"
            class="mt-3 version-alert"
            role="status"
          >
            {{ pollPaused ? $t('setting.versionStatusLost') : versionStateText }}
            <div v-if="downloadFailed && !pollPaused" class="text-body-small mt-1">{{ versionInfo.update.message }}</div>
            <template v-if="download && !pollPaused">
              <div class="d-flex align-center flex-wrap ga-2 text-body-small my-1">
                <span>{{ download.source }}</span>
                <span>{{ download.file }}</span>
                <span class="ms-auto">
                  {{ download.received ? HumanReadable.sizeFormat(download.received, 1) : '0 B' }}
                  <template v-if="download.total"> / {{ HumanReadable.sizeFormat(download.total, 1) }} · {{ Math.floor(downloadPercent) }}%</template>
                </span>
              </div>
              <v-progress-linear :indeterminate="!download.total" :model-value="downloadPercent" :aria-label="versionStateText" rounded />
            </template>
          </v-alert>
          <v-alert
            v-if="!sourceDirty && !sourceStale && versionInfo.update_available && !versionInfo.can_update"
            type="warning"
            variant="tonal"
            density="compact"
            class="mt-3"
          >
            {{ versionInfo.capability || $t('setting.versionUpdateUnavailable') }}
          </v-alert>
          <div class="version-actions">
            <v-btn
              color="primary"
              prepend-icon="mdi-download"
              :loading="versionUpdating && !pollPaused"
              :disabled="!canRequestUpdate"
              @click="requestUpdate"
            >
              {{ $t(downloadFailed ? 'setting.versionRetry' : 'setting.versionUpdateNow') }}
            </v-btn>
            <a v-if="releasePage && !sourceDirty && !sourceStale" :href="releasePage" target="_blank" rel="noopener noreferrer">{{ $t('fleet.published') }} ↗</a>
            <span class="text-caption text-medium-emphasis">{{ $t('setting.versionUpdateHint') }}</span>
          </div>
          <v-alert v-if="!sourceDirty && noRelease" type="warning" variant="tonal" class="mt-3">{{ $t('fleet.noRelease') }}</v-alert>
          <v-alert v-else-if="!sourceDirty && versionGitHubFailed && !downloadFailed" type="info" variant="tonal" density="compact" class="mt-3" icon="mdi-cloud-alert-outline">
            {{ $t('setting.githubUnreachableHint') }}
          </v-alert>
          <div class="version-channel">
            <ReleaseTrack ref="releaseTrack" v-model="settings.updateSource" :fetch-branches="fetchBranches" :disabled="versionUpdating"/>
            <p>{{ $t('fleet.hint') }}</p>
          </div>
          <div class="version-source">
              <v-select
                v-model="settings.downloadLine"
                :disabled="versionUpdating"
                :items="downloadLineOptions"
                :label="$t('setting.downloadLine')"
                :hint="$t('setting.downloadLineHint')"
                persistent-hint
                prepend-inner-icon="mdi-map-marker-path"
              />
              <details :open="!!oldSettings.githubMirror">
                <summary>{{ $t('setting.githubMirror') }}</summary>
                <v-text-field
                  v-model="settings.githubMirror"
                  :disabled="versionUpdating"
                  :label="$t('setting.githubMirror')"
                  placeholder="https://ghfast.top/"
                  :hint="$t('setting.githubMirrorHint')"
                  persistent-hint clearable
                  prepend-inner-icon="mdi-cloud-sync-outline"
                />
              </details>
          </div>
        </section>
      </v-window-item>
      <v-window-item value="monitor">
        <p class="text-body-2 text-medium-emphasis">{{ $t('networkCenter.tune.monitorHint') }}</p>
        <MonitorAppKey v-if="tab==='monitor'"/>
        <v-btn variant="tonal" class="mt-4" prepend-icon="mdi-tune-variant" color="primary" @click="choose('t5')">{{ $t('networkCenter.tune.desktop') }}</v-btn>
      </v-window-item>

      <v-window-item value="t1">
        <theme-settings />
        <div class="text-subtitle-2 font-weight-bold mb-3" style="letter-spacing: 0.02em;">{{ $t('setting.uiCustomization') }}</div>
        <v-row>
          <v-col cols="12" sm="6" md="4">
            <ChoiceField v-model="menuPositionModel" :label="$t('setting.menuPosition')" :options="menuPositionOptions" />
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <ChoiceField v-model="uiStyleModel" :label="$t('setting.uiStyle')" :options="uiStyleOptions" />
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <ChoiceField v-model="uiDensityModel" :label="$t('setting.uiDensity')" :options="uiDensityOptions" />
          </v-col>
          <!-- The panel style has no background image. -->
          <template v-if="uiStyleModel !== 'panel'">
          <v-col cols="12" sm="6" md="4">
            <ChoiceField v-model="bgPresetModel" :label="$t('setting.bgPreset')" :options="bgPresetOptions" />
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="bgPresetModel === 'custom'">
            <v-text-field
              v-model="bgImageModel"
              :label="$t('setting.bgImage')"
              :placeholder="$t('setting.bgImagePlaceholder')"
              hide-details
              clearable
              @click:clear="bgImageModel = ''"
            ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="bgPresetModel === 'custom'">
            <v-file-input
              accept="image/png,image/jpeg,image/webp,image/gif"
              prepend-icon="mdi-image-plus"
              :label="$t('setting.bgUpload')"
              hide-details
              clearable
              @update:model-value="handleBgFile"
            ></v-file-input>
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="previewBackground">
            <v-img :src="previewBackground" height="76" cover class="rounded-lg app-bg-preview" />
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="bgPresetModel !== 'none'">
            <ChoiceField v-model="bgFitModel" :label="$t('setting.bgFit')" :options="bgFitOptions" />
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="bgPresetModel !== 'none'">
            <ChoiceField v-model="bgPositionModel" :label="$t('setting.bgPosition')" :options="bgPositionOptions" />
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="bgPresetModel !== 'none'">
            <div class="ui-range-field">
              <div class="ui-range-header">
                <span>{{ $t('setting.bgBlur') || 'Background Blur' }}</span>
                <span class="ui-range-value">{{ bgBlurModel }}px</span>
              </div>
              <input
                v-model.number="bgBlurModel"
                class="ui-range"
                type="range"
                min="0"
                max="20"
                step="1"
                :style="rangeStyle(bgBlurModel, 0, 20)"
              />
            </div>
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="bgPresetModel !== 'none'">
            <div class="ui-range-field">
              <div class="ui-range-header">
                <span>{{ $t('setting.bgOpacity') || 'Background Opacity' }}</span>
                <span class="ui-range-value">{{ bgOpacityModel }}%</span>
              </div>
              <input
                v-model.number="bgOpacityModel"
                class="ui-range"
                type="range"
                min="5"
                max="100"
                step="1"
                :style="rangeStyle(bgOpacityModel, 5, 100)"
              />
            </div>
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="bgPresetModel !== 'none'">
            <div class="ui-range-field">
              <div class="ui-range-header">
                <span>{{ $t('setting.bgSaturate') }}</span>
                <span class="ui-range-value">{{ bgSaturateModel }}%</span>
              </div>
              <input
                v-model.number="bgSaturateModel"
                class="ui-range"
                type="range"
                min="50"
                max="180"
                step="5"
                :style="rangeStyle(bgSaturateModel, 50, 180)"
              />
            </div>
          </v-col>
          </template>
          <v-col cols="12" sm="6" md="4">
            <v-btn color="primary" variant="tonal" prepend-icon="mdi-restore" @click="resetUiPrefs">
              {{ $t('setting.resetUi') }}
            </v-btn>
          </v-col>
        </v-row>
      </v-window-item>

      <v-window-item value="t2">
        <v-alert v-if="settings.deploymentSignedSub==='true'" variant="tonal" density="compact" type="info" class="mb-4">{{ $t('net.signed') }}</v-alert>
        <v-row>
          <v-col cols="12" sm="6" md="4">
            <v-switch color="primary" v-model="subEncode" :label="$t('setting.subEncode')" hide-details />
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-switch color="primary" v-model="subShowInfo" :label="$t('setting.subInfo')" hide-details />
          </v-col>
        </v-row>
        <v-row>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="settings.subListen" :readonly="settings.deploymentSignedSub==='true'" :label="$t('setting.addr')" hide-details></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field
              type="number"
              v-model="settings.subPort" :readonly="settings.deploymentSignedSub==='true'"
              min="1"
              :label="$t('setting.port')"
              :error-messages="integerError('subPort')" hide-details="auto" ></v-text-field>
          </v-col>
        </v-row>
        <v-row>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="settings.subKeyFile" :readonly="settings.deploymentSignedSub==='true'" :label="$t('setting.sslKey')" hide-details></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="settings.subCertFile" :readonly="settings.deploymentSignedSub==='true'" :label="$t('setting.sslCert')" hide-details></v-text-field>
          </v-col>
        </v-row>
        <v-row>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="settings.subDomain" :readonly="settings.deploymentSignedSub==='true'" :label="$t('setting.domain')" hide-details></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="settings.subPath" :readonly="settings.deploymentSignedSub==='true'" :label="$t('setting.path')" hide-details></v-text-field>
          </v-col>
        </v-row>
        <v-row>
          <v-col cols="12" sm="6" md="4">
            <v-text-field
              type="number"
              v-model="settings.subUpdates"
              min="0"
              :label="$t('setting.update')"
              :error-messages="integerError('subUpdates')" hide-details="auto"
              ></v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="settings.subURI" :readonly="settings.deploymentSignedSub==='true'" :label="$t('setting.subUri')" hide-details></v-text-field>
          </v-col>
        </v-row>
      </v-window-item>

      <v-window-item value="t3">
        <SubJsonExtVue :settings="settings" />
      </v-window-item>

      <v-window-item value="t4">
        <SubClashExtVue :settings="settings" />
      </v-window-item>

      <v-window-item value="t5">
        <TuningSettings v-if="tab==='t5'&&!loading" :control="controllerMode.can_control" :writable="controllerMode.profile!=='monitor'" @bind="choose('monitor')"/>
      </v-window-item>
      <v-window-item v-if="canChooseCore" value="t6">
        <section class="core-preferences">
          <h3 class="text-subtitle-1 font-weight-bold">{{ $t('nodeCore.heading') }}</h3>
          <p class="text-body-2 text-medium-emphasis mb-4">{{ $t('nodeCore.hint') }}</p>
          <label v-for="protocol in configurableProtocols" :key="protocol.value">
            {{ protocol.title }}
            <select v-model="corePrefs[coreSetting(protocol.value)]" :aria-label="protocol.title"
              :disabled="loading || settingsRevision === null">
              <option v-for="core in protocol.cores" :key="core.value" :value="core.value">{{ core.title }}</option>
            </select>
            <v-icon icon="mdi-chevron-down" size="19" aria-hidden="true" />
          </label>
          <div class="d-flex flex-wrap ga-2 mt-4">
            <v-btn variant="text" color="primary" :disabled="loading || settingsRevision === null" @click="resetCores(true)">
              {{ $t('nodeCore.reset') }}
            </v-btn>
            <v-btn v-if="coresChanged" variant="text" :disabled="loading" @click="resetCores(false)">
              {{ $t('proxyClient.revert') }}
            </v-btn>
          </div>
        </section>
      </v-window-item>
    </v-window>
    </div>
  </div>
</template>

<script lang="ts" setup>
import { defineAsyncComponent } from 'vue'
import ChoiceField from '@/components/ChoiceField.vue'
import ReleaseTrack from '@/components/ReleaseTrack.vue'
import { readUiPrefs, normalizeUiChoice, uiPrefChoices, uiPrefValue, notifyUiPrefs, type UiPrefs } from '@/utils/uiPreferences'
import { i18n } from '@/locales'
import { Ref, computed, inject, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { resetAppearance } from '@/plugins/themes'
import HttpUtils from '@/plugins/httputil'
import { integerSettings, validInteger, type NumericSetting } from '@/utils/configEdit'
import { FindDiff, HumanReadable } from '@/plugins/utils'
import { push } from 'notivue'
import bgAsset from '@/assets/panel-backdrop.svg'
import { backendBaseUrl, resolveFrontendUrl, runtimeConfig } from '@/utils/backend'
import Data from '@/store/modules/data'
import { configurableProtocols, coreSetting, factoryCore } from '@/utils/quickAddDraft'

const ThemeSettings = defineAsyncComponent(() => import('@/components/ThemeSettings.vue'))
const SubJsonExtVue = defineAsyncComponent(() => import('@/components/SubJsonExt.vue'))
const SubClashExtVue = defineAsyncComponent(() => import('@/components/SubClashExt.vue'))
const TuningSettings = defineAsyncComponent(() => import('@/components/network/TuningSettings.vue'))
const MonitorAppKey = defineAsyncComponent(() => import('@/components/MonitorAppKey.vue'))


type ReverseProxyStatus = {
  supported: boolean
  privileged: boolean
  enabled: boolean
  installed: boolean
  running: boolean
  managed: boolean
  caddyInstalled: boolean
  nginxInstalled: boolean
  engine: string
  domain: string
  panelListen: string
  panelPort: number
  apiListen: string
  panelPath: string
  publicUrl: string
  message: string
}

type VersionInfo = {
  source?: string
  check_id?: string
  prerelease?: boolean
  current: string
  latest: string
  update_available: boolean
  asset_available: boolean
  asset: string
  release_url: string
  published_at: string
  can_update: boolean
  capability: string
  update: {
    state: string
    version: string
    message: string
    started: number
    download?: { source: string; file: string; received: number; total: number }
  }
}

type XrayInstallStatus = {
  integrated?: boolean
  supported: boolean
  can_install: boolean
  installed: boolean
  disabled: boolean
  on_demand: boolean
  running: boolean
  has_inbounds: boolean
  low_resource: boolean
  exclusive_run: boolean
  architecture: string
  version: string
  path: string
  capability: string
  cpu_cores: number
  memory_bytes: number
  install: {
    state: string
    version: string
    message: string
    started: number
  }
}

const emptyVersionInfo = (): VersionInfo => ({
  current: '',
  latest: '',
  update_available: false,
  asset_available: false,
  asset: '',
  release_url: '',
  published_at: '',
  can_update: false,
  capability: '',
  update: { state: 'idle', version: '', message: '', started: 0 },
})

const emptyXrayInstall = (): XrayInstallStatus => ({
  supported: false,
  can_install: false,
  installed: false,
  disabled: true,
  on_demand: false,
  running: false,
  has_inbounds: false,
  low_resource: false,
  exclusive_run: false,
  architecture: '',
  version: '',
  path: '',
  capability: '',
  cpu_cores: 0,
  memory_bytes: 0,
  install: { state: 'idle', version: '', message: '', started: 0 },
})

const emptyReverseProxyStatus = (): ReverseProxyStatus => ({
  supported: false,
  privileged: false,
  enabled: false,
  installed: false,
  running: false,
  managed: false,
  caddyInstalled: false,
  nginxInstalled: false,
  engine: 'caddy',
  domain: '',
  panelListen: '',
  panelPort: 2095,
  apiListen: '',
  panelPath: '/',
  publicUrl: '',
  message: '',
})

const route = useRoute()
const canChooseCore = import.meta.env.VITE_OPENWRT_LITE !== 'true'
const tabs = ['t0', 't1', 'updates', 'monitor', 't2', 't3', 't4', 't5', 't7']
if (canChooseCore) tabs.push('t6')
const queryTab = () => (tabs.includes(String(route.query.tab)) ? String(route.query.tab) : '')
// ?tab=t1 opens a tab directly, e.g. from the theme menu in the header.
const tab = ref(queryTab() || 't0')
const category = computed(() => ['t3','t4'].includes(tab.value) ? 't2' : tab.value)
const find=ref('')
const categories=computed(()=>[
  ['t0','setting.serverPanel','mdi-server-outline','CPU web api 面板 端口 主控 Xray'],
  ['t5','networkCenter.tune.quick','mdi-tune-variant','BBR TCP UDP QUIC sysctl fq 自动 线路 desktop 授权'],
  ['monitor','networkCenter.tune.link','mdi-monitor-eye','mac windows desktop Android 密钥 连接 测速'],
  ['t7','setting.reverseProxyTitle','mdi-cloud-outline','HTTPS TLS nginx caddy domain 域名'],
  ['t6','nodeCore.title','mdi-chip','sing-box Xray 1S-Core 协议'],
  ['t2','setting.sub','mdi-rss','订阅 JSON Clash'],
  ['t1','setting.interface','mdi-palette-outline','theme appearance 外观 主题 颜色'],
  ['updates','setting.versionCheckTitle','mdi-update','GitHub release branch 版本 分支 渠道'],
].filter(([id])=>tabs.includes(id)).map(([value,key,icon,tags])=>({value,title:i18n.global.t(key),icon,tags})))
const visibleCategories=computed(()=>categories.value.filter(c=>(c.title+' '+c.tags).toLowerCase().includes(find.value.trim().toLowerCase())))
const activeCategory=computed(()=>categories.value.find(c=>c.value===category.value))
function choose(value:string) {
  find.value=''
  tab.value=value
}
watch(() => route.query.tab, () => { tab.value=queryTab()||'t0' })

const versionInfo = ref<VersionInfo>(emptyVersionInfo())
const channelVersion = computed(() => sourceDirty.value || sourceStale.value ? '' :
  (versionUpdating.value && versionInfo.value.update.version) || versionInfo.value.latest)
const sameVersion = computed(() => versionInfo.value.current?.replace(/^v/,'') === versionInfo.value.latest?.replace(/^v/,''))
const versionLoading = ref(false)
const submittingUpdate = ref(false)
const isRunning = (state?: string) => state === 'downloading' || state === 'installing' || state === 'restarting'
const versionUpdating = computed(() => submittingUpdate.value || isRunning(versionInfo.value.update.state))
const pollFailures = ref(0)
const pollPaused = computed(() => pollFailures.value >= 4)
const download = computed(() => versionInfo.value.update.state === 'downloading' ? versionInfo.value.update.download : undefined)
const downloadPercent = computed(() => download.value?.total ? Math.min(100, download.value.received * 100 / download.value.total) : 0)
let versionTarget = ''
let disposed = false
let versionPollTimer: number | undefined
const controllerModeLoading = ref(false)
const pendingControllerProfile = ref('')
const singboxRunning = ref<boolean>()
const xrayInstall = ref<XrayInstallStatus>(emptyXrayInstall())
const xrayInstallLoading = ref(false)
const xrayInstallAction = ref('')
let xrayInstallPollTimer: number | undefined

const router = useRouter()
const dataStore = Data()
const controllerMode = computed(() => dataStore.controllerMode)
const selectedProfile = computed(() => controllerMode.value.configured === 'commerce' ? 'commerce' : controllerMode.value.profile)
const controllerProfileOptions = computed(() => [
  { value: 'client', title: i18n.global.t('setting.roleClient'), icon: 'mdi-server-outline' },
  { value: 'full', title: i18n.global.t('setting.roleFull'), icon: 'mdi-server-network' },
  { value: 'monitor', title: i18n.global.t('workspace.monitor'), icon: 'mdi-monitor-eye' },
  { value: 'commerce', title: i18n.global.t('workspace.commerce'), icon: 'mdi-swap-vertical' },
])
const controllerProfileLabel = computed(() => {
  if (selectedProfile.value === 'commerce') return i18n.global.t('workspace.commerce')
  const label = i18n.global.t(`setting.role${controllerMode.value.profile === 'full' ? 'Full' : controllerMode.value.profile === 'monitor' ? 'Monitor' : 'Client'}`)
  return controllerMode.value.lite ? `${label} · ${i18n.global.t('setting.roleLite')}` : label
})
const controllerMinimumLabel = computed(() =>
  `${controllerMode.value.min_cpu_cores} CPU / ${Math.round(controllerMode.value.min_memory_bytes / 1024 / 1024)} MiB`)
const controllerProfileHint = computed(() => selectedProfile.value === 'commerce' ? i18n.global.t('workspace.commerceHint') : i18n.global.t(`setting.role${controllerMode.value.profile === 'full' ? 'Full' : controllerMode.value.profile === 'monitor' ? 'Monitor' : 'Client'}Hint`))

const xrayInstallRunning = computed(() => ['downloading', 'installing'].includes(xrayInstall.value.install.state))
const xrayInstallActionLoading = computed(() => xrayInstallAction.value !== '')
const xrayInstallStateText = computed(() => {
  const state = xrayInstall.value.install.state
  if (state === 'downloading') return i18n.global.t('setting.xrayDownloading')
  if (state === 'installing') return i18n.global.t('setting.xrayInstalling')
  if (state === 'success') {
    return i18n.global.t(xrayInstall.value.disabled ? 'setting.xrayInstallSuccessDisabled' : 'setting.xrayInstallSuccess')
  }
  if (state === 'failed') return xrayInstall.value.install.message || i18n.global.t('setting.xrayInstallFailed')
  return xrayInstall.value.install.message
})

const downloadFailed = computed(() => versionInfo.value.update.state === 'failed' && /download failed/.test(versionInfo.value.update.message))
const versionStateText = computed(() => {
  const state = versionInfo.value.update.state
  if (state === 'downloading') return i18n.global.t('setting.versionUpdateDownloading')
  if (state === 'installing') return i18n.global.t('setting.versionUpdateInstalling')
  if (state === 'restarting') return i18n.global.t('setting.versionUpdateRestarting')
  if (state === 'success') return i18n.global.t(hasUnsaved.value ? 'setting.versionRefreshAfterSave' : 'setting.versionUpdateStarted')
  if (downloadFailed.value) return i18n.global.t('setting.versionDownloadFailed')
  if (state === 'failed') return versionInfo.value.update.message || i18n.global.t('setting.versionUpdateFailed')
  return versionInfo.value.update.message
})

const uiPrefs = ref<UiPrefs>(readUiPrefs())

const setUiPref = (key: keyof UiPrefs, value: unknown) => {
  const next = uiPrefValue(value)
  uiPrefs.value = { ...uiPrefs.value, [key]: next }
  if (next) localStorage.setItem(key, next)
  else localStorage.removeItem(key)
  notifyUiPrefs()
}

function choiceModel(key: keyof typeof uiPrefChoices) {
  return computed({
    get: () => uiPrefs.value[key],
    set: (value: string) => setUiPref(key, normalizeUiChoice(value, uiPrefs.value[key], uiPrefChoices[key])),
  })
}
const menuPositionModel = choiceModel('menuPosition')
const menuPositionOptions = [
  { title: i18n.global.t('setting.menuSide'), value: 'side' },
  { title: i18n.global.t('setting.menuTop'), value: 'top' },
]
const uiStyleModel = choiceModel('uiStyle')
const uiStyleOptions = [
  { title: i18n.global.t('setting.uiStylePanel'), value: 'panel' },
  { title: i18n.global.t('setting.uiStyleGlass'), value: 'glass' },
  { title: i18n.global.t('setting.uiStyleSolid'), value: 'solid' },
  { title: i18n.global.t('setting.uiStyleClear'), value: 'clear' },
]
const uiDensityModel = choiceModel('uiDensity')
const uiDensityOptions = [
  { title: i18n.global.t('setting.uiDensityComfortable'), value: 'comfortable' },
  { title: i18n.global.t('setting.uiDensityCompact'), value: 'compact' },
]
const bgPresetModel = choiceModel('bgPreset')
const bgPresetOptions = [
  { title: i18n.global.t('setting.bgPresetDefault'), value: 'default' },
  { title: i18n.global.t('setting.bgPresetNone'), value: 'none' },
  { title: i18n.global.t('setting.bgPresetCustom'), value: 'custom' },
]
const bgImageModel = computed({
  get: () => uiPrefs.value.bgImage,
  set: (v: string) => {
    setUiPref('bgImage', v)
    if (v) setUiPref('bgPreset', 'custom')
  }
})
const bgBlurModel = computed({
  get: () => parseInt(uiPrefs.value.bgBlur || '6'),
  set: (v: number) => setUiPref('bgBlur', String(v))
})
const bgOpacityModel = computed({
  get: () => parseInt(uiPrefs.value.bgOpacity || '40'),
  set: (v: number) => setUiPref('bgOpacity', String(v))
})
const bgSaturateModel = computed({
  get: () => Math.round(parseFloat(uiPrefs.value.bgSaturate || '1.3') * 100),
  set: (v: number) => setUiPref('bgSaturate', String(v / 100))
})
const bgFitModel = choiceModel('bgFit')
const bgFitOptions = [
  { title: i18n.global.t('setting.bgFitCover'), value: 'cover' },
  { title: i18n.global.t('setting.bgFitContain'), value: 'contain' },
  { title: i18n.global.t('setting.bgFitAuto'), value: 'auto' },
]
const bgPositionModel = choiceModel('bgPosition')
const bgPositionOptions = [
  { title: i18n.global.t('setting.bgPositionCenter'), value: 'center' },
  { title: i18n.global.t('setting.bgPositionTop'), value: 'center top' },
  { title: i18n.global.t('setting.bgPositionBottom'), value: 'center bottom' },
]
const previewBackground = computed(() => {
  if (bgPresetModel.value === 'none') return ''
  if (bgPresetModel.value === 'custom') return bgImageModel.value
  return bgAsset
})
const handleBgFile = (value: File | File[] | undefined) => {
  const file = Array.isArray(value) ? value[0] : value
  if (!file) return
  const reader = new FileReader()
  reader.onload = () => {
    bgImageModel.value = String(reader.result || '')
  }
  reader.readAsDataURL(file)
}
const resetUiPrefs = () => {
  resetAppearance()
  for (const key of Object.keys(uiPrefs.value)) localStorage.removeItem(key)
  uiPrefs.value = readUiPrefs()
  notifyUiPrefs()
}
const rangeStyle = (value: number, min: number, max: number) => {
  const percent = Math.min(100, Math.max(0, ((value - min) / (max - min)) * 100))
  return { '--ui-range-percent': `${percent}%` }
}
const loading:Ref = inject('loading')?? ref(false)
const oldSettings = ref<Record<string, string>>({})

const settings = ref({
	webListen: "",
	webDomain: "",
	webPort: "2095",
	webCertFile: "",
	webKeyFile: "",
  webPath: "/",
  webURI: "",
	sessionMaxAge: "0",
  trafficAge: "30",
  statsBucketSeconds: "60",
	timeLocation: "Asia/Shanghai",
  subListen: "",
	subPort: "2096",
	subPath: "/sub/",
	subDomain: "",
	subCertFile: "",
	subKeyFile: "",
	subUpdates: "12",
	subEncode: "true",
	subShowInfo: "false",
	subURI: "", deploymentSignedSub: "",
  subJsonExt: "",
  subClashExt: "",
  subClashNoDefGrp: "false",
  subClashSprtAll: "false",
  globalReset: "",
  congestionAlgo: "",
  qdisc: "",
  githubMirror: "",
  updateSource: "stable",
  downloadLine: "auto",
})

const releaseTrack=ref<InstanceType<typeof ReleaseTrack>>()
const sourceDirty=computed(()=>!!oldSettings.value.updateSource && settings.value.updateSource!==oldSettings.value.updateSource)
const sourceStale=computed(()=>!!versionInfo.value.source && versionInfo.value.source!==settings.value.updateSource)
const releasePage=computed(()=>/^https:\/\/github\.com\/Hhz0823\/1s-ui\/releases\/tag\/[\w.+-]+$/.test(versionInfo.value.release_url)?versionInfo.value.release_url:'')
const fetchBranches=async()=> (await HttpUtils.get('api/version',{view:'branches'})).obj
const noRelease=ref(false)
const downloadLineOptions = computed(() => [
  { title: i18n.global.t('setting.downloadLineAuto'), value: 'auto' },
  { title: i18n.global.t('setting.downloadLineCN'), value: 'cn' },
  { title: i18n.global.t('setting.downloadLineGitHub'), value: 'github' },
])

const reverseProxyLoading = ref(false)
const reverseProxyStatus = ref<ReverseProxyStatus>(emptyReverseProxyStatus())
const reverseProxyConfig = ref({
  engine: 'caddy',
  domain: '',
})
const reverseProxyEngineOptions = [
  { title: 'Caddy', value: 'caddy' },
  { title: 'Nginx', value: 'nginx' },
]

const frontendLocation = new URL(resolveFrontendUrl())
const frontendAddress = frontendLocation.hostname
const frontendPort = frontendLocation.port || (frontendLocation.protocol === 'https:' ? '443' : '80')
const frontendPath = runtimeConfig.basePath
const backendApiURL = backendBaseUrl()

const reverseProxyUpstream = computed(() => {
  return reverseProxyStatus.value.apiListen || '-'
})

const reverseProxyPublicURL = computed(() => {
  const domain = reverseProxyConfig.value.domain.trim()
  if (domain) {
    const protocol = reverseProxyConfig.value.engine === 'caddy' ? 'https' : 'http'
    return `${protocol}://${domain}/`
  }
  return backendApiURL
})

const selectedReverseProxyInstalled = computed(() => {
  return reverseProxyConfig.value.engine === 'caddy'
    ? reverseProxyStatus.value.caddyInstalled
    : reverseProxyStatus.value.nginxInstalled
})

const canApplyReverseProxy = computed(() => {
  return reverseProxyStatus.value.supported &&
    selectedReverseProxyInstalled.value &&
    !(reverseProxyStatus.value.running && !reverseProxyStatus.value.managed)
})

onMounted(async () => {
  window.addEventListener('beforeunload', handleBeforeUnload)
  refreshSection(tab.value)
  await loadData()
  if(!disposed && tab.value==='updates' && !versionLoading.value) void loadVersion()
})

let proxyLoaded = false
function refreshSection(value:string) {
  if (value === 't0') {
    void loadControllerMode()
    void loadXrayInstall()
  }
  // Preserve edits to the reverse proxy form across tab switches.
  if (value === 't7' && !proxyLoaded && !reverseProxyLoading.value) void loadReverseProxy()
}
watch(tab,value=>{
  refreshSection(value)
  if(value!==queryTab())void router.replace({query:{...route.query,tab:value,target:value==='t5'?route.query.target:undefined}})

  if(value==='updates' && !loading.value && !versionLoading.value && !sourceDirty.value && !versionUpdating.value) void loadVersion()
})

onBeforeUnmount(() => {
  disposed = true
  window.removeEventListener('beforeunload', handleBeforeUnload)
  if (versionPollTimer !== undefined) window.clearTimeout(versionPollTimer)
  if (xrayInstallPollTimer !== undefined) window.clearTimeout(xrayInstallPollTimer)
})

const formatMemory = (value: number) => value > 0 ? `${(value / (1024 ** 3)).toFixed(2)} GiB` : '-'

const loadControllerMode = async () => {
  controllerModeLoading.value = true
  await dataStore.loadControllerMode(true)
  controllerModeLoading.value = false
}

const setControllerMode = async (profile: string) => {
  if (controllerModeLoading.value || profile === selectedProfile.value) return
  if (profile==='monitor' && controllerMode.value.can_control && !window.confirm(i18n.global.t('topo.leaveController'))) return
  if (profile === 'client' && controllerMode.value.agent_count > 0) {
    const confirmed = window.confirm(i18n.global.t('setting.roleDisableConfirm', { count: controllerMode.value.agent_count }))
    if (!confirmed) return
  }
  controllerModeLoading.value = true
  pendingControllerProfile.value = profile
  const msg = await HttpUtils.post('api/controller-mode', { profile })
  if (msg.success && msg.obj) {
    dataStore.assignControllerMode(msg.obj)
    push.success({ message: i18n.global.t('setting.roleUpdated') })
    // A lite controller may have just turned Xray-core off.
    if (msg.obj.lite) await loadXrayInstall()
  }
  pendingControllerProfile.value = ''
  controllerModeLoading.value = false
}

const loadXrayInstall = async (): Promise<boolean> => {
  if (xrayInstallLoading.value) return false
  xrayInstallLoading.value = true
  const [msg,status] = await Promise.all([
    HttpUtils.get('api/xray-install'),
    HttpUtils.get('api/status', {r:'sbd'})
  ])
  singboxRunning.value = status.success ? status.obj?.sbd?.running : undefined
  if (msg.success && msg.obj) {
    assignXrayInstallStatus(msg.obj)
  }
  xrayInstallLoading.value = false
  return msg.success
}

const pollXrayInstall = async () => {
  const loaded = await loadXrayInstall()
  if (!loaded || xrayInstallRunning.value) {
    xrayInstallPollTimer = window.setTimeout(pollXrayInstall, 1500)
    return
  }
  if (xrayInstall.value.install.state === 'success') {
    push.success({ message: i18n.global.t(xrayInstall.value.disabled ? 'setting.xrayInstallSuccessDisabled' : 'setting.xrayInstallSuccess') })
  }
}

const requestXrayInstall = async () => {
  const confirmed = window.confirm(i18n.global.t('setting.xrayInstallConfirm'))
  if (!confirmed) return
  xrayInstallLoading.value = true
  const msg = await HttpUtils.post('api/xray-install', {})
  xrayInstallLoading.value = false
  if (!msg.success) return
  if (msg.obj) {
    assignXrayInstallStatus(msg.obj)
  }
  await pollXrayInstall()
}

const assignXrayInstallStatus = (value: any) => {
  if (!value) return
  xrayInstall.value = {
    ...emptyXrayInstall(),
    ...value,
    install: { ...emptyXrayInstall().install, ...(value.install || {}) },
  }
}

const setXrayEnabled = async (enabled: boolean) => {
  if (!enabled) {
    const confirmed = window.confirm(i18n.global.t('setting.xrayDisableConfirm'))
    if (!confirmed) return
  }
  xrayInstallAction.value = 'enabled'
  const msg = await HttpUtils.post('api/xray-enabled', { enabled })
  if (msg.success) {
    assignXrayInstallStatus(msg.obj)
    push.success({ message: i18n.global.t(enabled ? 'setting.xrayEnabledSuccess' : 'setting.xrayDisabledSuccess') })
    await dataStore.loadControllerMode(true)
  }
  xrayInstallAction.value = ''
}

const startXray = async () => {
  if (xrayInstall.value.exclusive_run) {
    const confirmed = window.confirm(i18n.global.t('setting.xrayStartExclusiveConfirm'))
    if (!confirmed) return
  }
  xrayInstallAction.value = 'runtime'
  const msg = await HttpUtils.post('api/restartXray', {})
  if (msg.success) await loadXrayInstall()
  xrayInstallAction.value = ''
}

const stopXray = async () => {
  xrayInstallAction.value = 'runtime'
  const msg = await HttpUtils.post('api/stopXray', {})
  if (msg.success) await loadXrayInstall()
  xrayInstallAction.value = ''
}

const uninstallXray = async () => {
  if (xrayInstall.value.has_inbounds) return
  const confirmed = window.confirm(i18n.global.t('setting.xrayUninstallConfirm'))
  if (!confirmed) return
  xrayInstallAction.value = 'uninstall'
  const msg = await HttpUtils.post('api/xray-uninstall', {})
  if (msg.success) {
    assignXrayInstallStatus(msg.obj)
    push.success({ message: i18n.global.t('setting.xrayUninstalledSuccess') })
  }
  xrayInstallAction.value = ''
}

const openXrayInbounds = async () => {
  await router.push('/inbounds')
}

type SettingsConflict = {
  revision: number | null
  fields: string[]
  confirmed: boolean
  loadFailed: boolean
}
const settingsRevision = ref<number | null>(null)
const conflict = ref<SettingsConflict | null>(null)
let allowUnload = false

const corePrefs = computed<Record<string, string>>(() => settings.value)
const coresChanged = computed(() => configurableProtocols.some(({ value }) =>
  corePrefs.value[coreSetting(value)] !== oldSettings.value[coreSetting(value)]))
const resetCores = (factory: boolean) => {
  for (const { value } of configurableProtocols) {
    const key = coreSetting(value)
    corePrefs.value[key] = factory ? factoryCore(value) : oldSettings.value[key]
  }
}

const settingFieldLabel = (key: string) => {
  const protocol = configurableProtocols.find(p => coreSetting(p.value) === key)
  if (protocol) return protocol.title
  const keys: Record<string, string | [string, string]> = {
    webListen: ['setting.serverPanel', 'setting.addr'],
    webDomain: ['setting.serverPanel', 'setting.domain'],
    webPort: ['setting.serverPanel', 'setting.port'],
    webCertFile: ['setting.serverPanel', 'setting.sslCert'],
    webKeyFile: ['setting.serverPanel', 'setting.sslKey'],
    webPath: 'setting.webPath',
    webURI: 'setting.webUri',
    sessionMaxAge: 'setting.sessionAge',
    trafficAge: 'setting.trafficAge',
    statsBucketSeconds: 'setting.statsBucketSeconds',
    timeLocation: 'setting.timeLoc',
    globalReset: 'setting.globalReset',
    updateSource: 'fleet.source',
    downloadLine: 'setting.downloadLine',
    githubMirror: 'setting.githubMirror',
    subEncode: 'setting.subEncode',
    subShowInfo: 'setting.subInfo',
    subListen: ['setting.sub', 'setting.addr'],
    subPort: ['setting.sub', 'setting.port'],
    subPath: ['setting.sub', 'setting.path'],
    subDomain: ['setting.sub', 'setting.domain'],
    subCertFile: ['setting.sub', 'setting.sslCert'],
    subKeyFile: ['setting.sub', 'setting.sslKey'],
    subUpdates: ['setting.sub', 'setting.update'],
    subURI: 'setting.subUri',
    subJsonExt: 'setting.jsonSub',
    subClashExt: 'setting.clashSub',
    subClashNoDefGrp: 'setting.clashNoDefGrp',
    subClashSprtAll: 'setting.clashSprtAll',
    congestionAlgo: 'setting.bbrVersion',
    qdisc: 'setting.qdisc',
  }
  const entry = keys[key]
  if (!entry) return key
  return Array.isArray(entry)
    ? `${i18n.global.t(entry[0])} · ${i18n.global.t(entry[1])}`
    : i18n.global.t(entry)
}
const conflictFieldLabels = computed(() => (conflict.value?.fields ?? []).map(settingFieldLabel))

const loadData = async () => {
  loading.value = true
  const msg = await HttpUtils.get('api/settings', { snapshot: 1 })
  loading.value = false
  if (msg.success && msg.obj?.settings) {
    settingsRevision.value = msg.obj.revision
    conflict.value = null
    setData(msg.obj.settings)
  }
}

const syncConflict = async () => {
  const msg = await HttpUtils.get('api/settings', { snapshot: 1 }).catch(()=>null)
  if (!msg?.success || !msg.obj?.settings || !Number.isInteger(msg.obj.revision)) {
    conflict.value = { revision: null, fields: [], confirmed: false, loadFailed: true }
    return
  }
  const prevBase = oldSettings.value as Record<string, unknown>
  const draft = settings.value as Record<string, unknown>
  const latest = msg.obj.settings as Record<string, string>
  const keys = Array.from(new Set([...Object.keys(prevBase), ...Object.keys(draft), ...Object.keys(latest)]))
  const overlapping: string[] = []
  const remoteChanged: string[] = []
  const merged: Record<string, unknown> = { ...latest }
  for (const key of keys) {
    const userEdited = draft[key] !== prevBase[key]
    const serverChanged = latest[key] !== prevBase[key]
    if (serverChanged) remoteChanged.push(key)
    if (userEdited) {
      merged[key] = draft[key]
      if (serverChanged && draft[key] !== latest[key]) overlapping.push(key)
    }
  }
  settings.value = merged as typeof settings.value
  oldSettings.value = { ...latest }
  if (!stateChange.value) {
    settingsRevision.value = msg.obj.revision
    conflict.value = null
    return
  }
  conflict.value = {
    revision: msg.obj.revision,
    fields: overlapping.length ? overlapping : remoteChanged,
    confirmed: false,
    loadFailed: false,
  }
}

const retrySyncConflict = async () => {
  if (loading.value) return
  loading.value = true
  try { await syncConflict() }
  finally { loading.value = false }
}

const discardConflict = async () => {
  if (conflict.value?.loadFailed) {
    conflict.value = null
    await loadData()
    return
  }
  if (conflict.value?.revision != null) settingsRevision.value = conflict.value.revision
  settings.value = { ...(oldSettings.value as typeof settings.value) }
  conflict.value = null
}

const setData = (data: any) => {
  settings.value = data
  oldSettings.value = { ...data }
}

const loadReverseProxy = async () => {
  reverseProxyLoading.value = true
  const msg = await HttpUtils.get('api/reverse-proxy')
  if (msg.success && msg.obj) {
    reverseProxyStatus.value = { ...emptyReverseProxyStatus(), ...msg.obj }
    proxyLoaded = true
    reverseProxyConfig.value = {
      engine: reverseProxyStatus.value.engine || 'caddy',
      domain: reverseProxyStatus.value.domain || '',
    }
  }
  reverseProxyLoading.value = false
}

const versionCheckFailed = ref(false)
// Install and lookup errors from GitHub say "lookup failed" or "download failed".
const githubFailure = /(lookup|download) failed/
const xrayGitHubFailed = computed(() => xrayInstall.value.install.state === 'failed'
  && githubFailure.test(xrayInstall.value.install.message || ''))
const versionGitHubFailed = computed(() => versionCheckFailed.value
  || (versionInfo.value.update.state === 'failed' && githubFailure.test(versionInfo.value.update.message || '')))

const canRequestUpdate = computed(() =>
  versionInfo.value.update_available && versionInfo.value.can_update && !!versionInfo.value.check_id &&
  !versionLoading.value && !versionUpdating.value && !hasUnsaved.value && !sourceDirty.value && !sourceStale.value
)

let versionRequest = 0
const scheduleStatus = (delay = 2000) => {
  window.clearTimeout(versionPollTimer)
  versionPollTimer = window.setTimeout(() => loadVersion(true), delay)
}

const loadVersion = async (poll = false): Promise<void> => {
  if (disposed || submittingUpdate.value) return
  const request = ++versionRequest
  window.clearTimeout(versionPollTimer)
  versionLoading.value = !poll
  const msg = await HttpUtils.get('api/version', poll ? { view: 'status' } : {}, {
    silent: poll, timeout: poll ? 10000 : 45000,
  })
  if (disposed || request !== versionRequest) return
  versionLoading.value = false
  if (!msg.obj?.update && (poll || versionUpdating.value)) {
    // A restart may briefly take the API offline. Never resubmit the update.
    pollFailures.value++
    if (!pollPaused.value) scheduleStatus(2000 * 2 ** (pollFailures.value - 1))
    return
  }
  pollFailures.value = 0
  const update = { ...emptyVersionInfo().update, ...msg.obj?.update }
  if (poll) {
    // The lightweight status response omits release details and the confirmation ID.
    versionInfo.value = { ...versionInfo.value, current: msg.obj.current, update }
  } else {
    noRelease.value = !msg.success && /no matching published release|404 Not Found/.test(msg.msg || '')
    versionCheckFailed.value = !msg.success
    versionInfo.value = { ...emptyVersionInfo(), ...msg.obj, update }
  }
  if (isRunning(update.state)) {
    versionTarget = update.version || versionTarget
    scheduleStatus()
    return
  }
  const completed = versionTarget && (versionInfo.value.current === versionTarget || update.state === 'success')
  versionTarget = ''
  if (completed) {
    versionInfo.value.update = { ...update, state: 'success' }
    versionInfo.value.update_available = false
    versionPollTimer = window.setTimeout(() => {
      if (disposed || hasUnsaved.value) return
      allowUnload = true
      window.location.reload()
    }, 2500)
  } else if (poll && (!versionInfo.value.check_id || sourceStale.value || update.state === 'idle')) {
    // A page opened mid-update has no checked release to retry.
    await loadVersion()
  }
}

const requestUpdate = async () => {
  if (!canRequestUpdate.value || !versionInfo.value.latest) return
  const version = versionInfo.value.latest
  if (!window.confirm(i18n.global.t('setting.versionUpdateConfirm', { version }))) return
  submittingUpdate.value = true
  const msg = await HttpUtils.post('api/update', { check_id: versionInfo.value.check_id }, { silent: true, timeout: 45000 })
  submittingUpdate.value = false
  if (disposed) return
  // Older panels return the running job alongside a duplicate-request error.
  if (!msg.success && !isRunning(msg.obj?.state)) {
    if (msg.msg === 'Invalid login') return
    // A dropped HTTP response doesn't tell us whether the server started work.
    await loadVersion()
    if (!disposed && !versionUpdating.value && versionInfo.value.current !== version) {
      push.error({ title: i18n.global.t('setting.versionUpdateFailed'), message: msg.msg })
    }
    return
  }
  versionInfo.value.update = { ...emptyVersionInfo().update, ...msg.obj }
  versionTarget = msg.obj?.version || version
  await loadVersion(true)
}

const applyReverseProxy = async () => {
  reverseProxyLoading.value = true
  const msg = await HttpUtils.post('api/reverse-proxy', {
    engine: reverseProxyConfig.value.engine,
    domain: reverseProxyConfig.value.domain.trim(),
  })
  reverseProxyLoading.value = false
  if (!msg.success || !msg.obj) return

  reverseProxyStatus.value = { ...emptyReverseProxyStatus(), ...msg.obj }
  push.success({
    title: i18n.global.t('success'),
    duration: 2500,
    message: i18n.global.t('setting.reverseProxyApplied'),
  })

  await sleep(3200)
  allowUnload = true
  window.location.replace(resolveFrontendUrl('settings'))
}

const save = async () => {
  if (loading.value || !canSave.value) return
  loading.value = true
  try {
    const original = oldSettings.value as Record<string, unknown>
    const changes = Object.fromEntries(Object.entries(settings.value).filter(([key, value]) => original[key] !== value))
    if (!Object.keys(changes).length) return
    if (changes.trafficAge === '0' && !window.confirm(i18n.global.t('fleet.clearTraffic'))) return
    const expectedRevision = conflict.value ? conflict.value.revision : settingsRevision.value
    const ok = await dataStore.save('settings', 'set', changes, undefined, expectedRevision)
    if (ok) {
      conflict.value = null
      await loadData()
      if('updateSource' in changes || 'downloadLine' in changes || 'githubMirror' in changes) void loadVersion()
    } else if (dataStore.lastSaveConflict) {
      await syncConflict()
    }
  } finally {
    loading.value = false
  }
}

const sleep = (ms: number) => new Promise(resolve => setTimeout(resolve, ms))

const restartApp = async () => {
  loading.value = true
  const msg = await HttpUtils.post('api/restartApp',{})
  if (msg.success) {
    await sleep(3000)
    allowUnload = true
    window.location.replace(resolveFrontendUrl('settings'))
  }
  loading.value = false
}

const subEncode = computed({
  get: () => { return settings.value.subEncode == "true" },
  set: (v:boolean) => { settings.value.subEncode = v ? "true" : "false" }
})

const subShowInfo = computed({
  get: () => { return settings.value.subShowInfo == "true" },
  set: (v:boolean) => { settings.value.subShowInfo = v ? "true" : "false" }
})

const numericKeys = Object.keys(integerSettings) as NumericSetting[]
function integerError(key: NumericSetting) {
  const value = settings.value[key]
  if (value === oldSettings.value[key] || validInteger(key, value)) return ''
  const [min, max] = integerSettings[key]
  return i18n.global.t('fleet.numberRange', {min, max})
}
const invalidNumbers = computed(() => numericKeys.filter(k => integerError(k)))

const stateChange = computed(() => {
  return Object.keys(oldSettings.value).length > 0 && !FindDiff.deepCompare(settings.value, oldSettings.value)
})
const hasUnsaved = computed(() => stateChange.value || Boolean(conflict.value))
const canSave = computed(() => settingsRevision.value !== null && !invalidNumbers.value.length && releaseTrack.value?.valid!==false && stateChange.value && (!conflict.value || (conflict.value.confirmed && !conflict.value.loadFailed)))

watch(stateChange, changed => {
  if (!changed && conflict.value && !conflict.value.loadFailed) {
    if (conflict.value.revision != null) settingsRevision.value = conflict.value.revision
    conflict.value = null
  }
})

const handleBeforeUnload = (event: BeforeUnloadEvent) => {
  if (!allowUnload && hasUnsaved.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
onBeforeRouteLeave(() => !hasUnsaved.value || window.confirm(i18n.global.t('net.discard')))

</script>

<style scoped>
.core-preferences { max-width:580px; }
.core-preferences label {
  position:relative; display:grid; grid-template-columns:minmax(110px, 1fr) minmax(0, 2.4fr);
  max-width:500px; gap:10px; align-items:center; margin-bottom:8px; font-size:.95rem;
}
.core-preferences select {
  appearance:none; width:100%; min-height:44px; padding-inline:12px 30px; cursor:pointer;
  border:0; color:inherit; background-color:rgba(var(--v-theme-on-surface),.055);
  border-radius:var(--ui-radius-control);
}
.core-preferences label .v-icon { position:absolute; inset-inline-end:10px; pointer-events:none; opacity:.65; }
.core-preferences select:focus-visible { outline:2px solid var(--ui-link); }
.core-preferences option { background:rgb(var(--v-theme-surface)); }
.settings-grid{display:grid;grid-template-columns:clamp(185px,18%,230px) minmax(0,1fr);align-items:start;gap:20px;--edge:1px solid var(--ui-separator)}
.settings-rail{position:sticky;top:82px;min-width:0;max-height:calc(100dvh - 100px);overflow:auto;background:var(--ui-surface);border:var(--edge);border-radius:16px;padding:10px}
.setting-filter,.setting-role,.settings-rail button{display:flex;align-items:center;gap:10px;font-size:.88rem;line-height:1.4;padding:11px 12px;text-align:start;color:var(--ui-label)}
.setting-filter{background:var(--ui-control);border-radius:10px;color:var(--ui-secondary);padding:10px;margin-bottom:9px}
.setting-filter input{appearance:none;border:0;background:none;padding:0;font:inherit;min-width:0;width:100%;outline:none;color:var(--ui-label)}
.setting-filter input::placeholder{color:var(--ui-secondary);opacity:1}
.setting-filter:focus-within,.settings-rail button:focus-visible{outline:2px solid var(--ui-link);outline-offset:1px}
.settings-rail button{width:100%;border-radius:10px;font-weight:500;min-height:44px;overflow-wrap:anywhere}
.settings-rail button .v-icon{opacity:.76}
.settings-rail button[aria-current]{box-shadow:inset 3px 0 var(--ui-link);color:var(--ui-link);background:rgba(var(--v-theme-primary),.095);font-weight:620}
@media(hover:hover){.settings-rail button:not([aria-current]):hover{background:var(--ui-control)}}
.setting-role{margin-top:9px;border-top:var(--edge);padding:14px 10px 4px;color:var(--ui-secondary);font-size:.78rem}
.settings-rail p{padding:14px 6px;font-size:.84rem;color:var(--ui-secondary)}
.settings-body{min-width:0}
.settings-pages:not(.bare){border:var(--edge);background:var(--ui-surface);border-radius:16px}
.settings-pages:not(.bare)>:deep(.v-window__container>.v-window-item){padding:clamp(16px,2vw,25px)}
.settings-actions{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin-bottom:12px;min-height:38px}
.settings-actions h2{font-size:1.1rem;font-weight:620;margin:0}
.settings-actions.dirty{position:sticky;top:68px;z-index:6;padding:8px 12px;border:var(--edge);background:var(--ui-surface);border-radius:12px;box-shadow:0 5px 18px #12335310}
.settings-actions .v-tabs{min-width:0;max-width:100%}
.settings-body .settings-mobile{display:none}
.panel-endpoints,.xray-install-section{margin-top:24px;padding-top:21px;border-top:var(--edge)}
.role-section,.panel-endpoints{container-type:inline-size}
.role-profiles{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:10px;margin-top:16px}
.role-profiles button{display:grid;grid-template-columns:1fr auto;justify-items:start;align-items:center;gap:10px;padding:14px 15px;color:var(--ui-secondary);background:var(--ui-control);border:1px solid transparent;border-radius:var(--ui-radius-control);text-align:start;font-size:.88rem;font-weight:550;transition:background-color .16s,border-color .16s}
.role-profiles span{grid-column:1/-1;overflow-wrap:anywhere}
.role-profiles button[aria-pressed=true]{color:var(--ui-link);border-color:rgba(var(--v-theme-primary),.56);background:linear-gradient(120deg,rgba(var(--v-theme-primary),.16),rgba(var(--v-theme-primary),.035))}
.role-profiles button:disabled:not([aria-pressed=true]){opacity:.55}
.role-profiles button:focus-visible{outline:2px solid var(--ui-link);outline-offset:2px}
@media(hover:hover){.role-profiles button:hover:not(:disabled){border-color:var(--ui-link)}}
.role-description,.role-capacity span{display:flex;align-items:center;gap:7px}
.role-description,.endpoint-hint{line-height:1.65;font-size:.86rem;margin:12px 0 0;color:var(--ui-secondary)}
.role-description{color:var(--ui-label);align-items:flex-start}
.role-description .v-icon{margin-top:3px;color:var(--ui-link)}
.endpoint-facts{display:grid;grid-template-columns:1.2fr .7fr 1fr 2fr;gap:14px;padding:16px;margin:14px 0 22px;border:var(--edge);background:var(--ui-control);border-radius:var(--ui-radius-control)}
.endpoint-facts dt{color:var(--ui-secondary);font-size:.78rem}
.endpoint-facts dd{margin:5px 0 0;font: .86rem/1.35 ui-monospace,monospace;overflow-wrap:anywhere;user-select:all}
@container (max-width:650px){
 .role-profiles,.endpoint-facts{grid-template-columns:repeat(2,minmax(0,1fr))}
 .role-profiles button{padding:11px;gap:6px}
}
@media(max-width:1110px){
 .settings-grid{display:block}
 .settings-rail,.settings-actions h2{display:none}
 .settings-body .settings-mobile{display:grid;margin-bottom:13px}
 .settings-actions{min-height:0;margin-bottom:0}
 .settings-actions:has(.v-btn),.settings-actions:has(.v-tabs){margin-bottom:12px}
 .settings-actions.dirty{top:58px}
}
@media(max-width:600px){.core-preferences label{font-size:.89rem}}
.role-section,
.xray-install-section,
.version-section { width:100%; container-type:inline-size; }
.version-section .version-header {
  align-items:center; padding:20px; gap:16px; border-radius:var(--ui-radius-card);
  border:1px solid var(--ui-separator); background:var(--instrument);
}
.version-pair { display:grid; flex:1; grid-template-columns:minmax(0,1fr) auto minmax(0,1fr); gap:14px; align-items:center; color:var(--ui-secondary); font-size:.8rem; }
.version-pair label { display:grid; gap:3px; }
.version-pair input { appearance:none; background:transparent; padding:0; border:0;
  font-family:inherit; min-width:0; width:100%; cursor:text; font-size:clamp(1.05rem,3cqi,1.46rem); font-weight:610;
  color:var(--ui-link); font-variant-numeric:tabular-nums; text-overflow:ellipsis; line-height:1.35; }
.version-pair input:focus-visible {outline:2px solid var(--ui-link);outline-offset:2px}
.version-pair input[data-current] { color:var(--ui-label); }
:dir(rtl) .version-pair .v-icon {transform:scaleX(-1)}
.release-info { display:flex; align-items:center; gap:7px; margin-top:14px; font-size:.9rem; color:var(--ui-link); }
.release-info.matched { color:rgb(var(--v-theme-success)) }
.version-channel { margin-block:20px; padding-top:6px; border-top:1px solid var(--ui-separator); }
.version-channel p,.version-source :deep(.v-messages) { color:var(--ui-secondary); font-size:.8rem; line-height:1.6; }
.version-channel p { margin-top:5px; }
.version-source { display:grid; gap:16px; }
.version-source summary { cursor:pointer; color:var(--ui-link); font-size:.87rem; font-weight:530; padding:6px 0; }
.version-source details[open] summary { margin-bottom:10px }
@container(max-width:560px) {
  .version-section .version-header { align-items:stretch; flex-direction:column; padding:14px; }
  .version-pair { gap:8px; }
  .version-pair input { font-size:1rem; }
}

.role-header,
.xray-install-header,
.version-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.role-capacity {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 18px;
  margin-top: 14px;
  color: rgba(var(--v-theme-on-surface), 0.68);
  font-size: 0.82rem;
}

.version-alert {
  width: 100%;
  overflow-wrap: anywhere;
}

.xray-install-facts {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 14px;
  margin-top: 14px;
  color: rgba(var(--v-theme-on-surface), 0.68);
  font-size: 0.82rem;
}

.xray-install-status {
  display: flex;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 8px;
}

.xray-install-actions,
.version-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  margin-top: 16px;
}

.reverse-proxy-section {
  width: 100%;
}

.reverse-proxy-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.reverse-proxy-status {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 8px;
}

.reverse-proxy-actions {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 16px;
}

@media (max-width: 600px) {
  .role-header,
  .xray-install-header,
  .xray-install-actions,
  .version-header,
  .version-actions {
    align-items: stretch;
    flex-direction: column;
  }

  .role-header :deep(.v-btn),
  .xray-install-header :deep(.v-btn),
  .xray-install-actions :deep(.v-btn),
  .version-header :deep(.v-btn),
  .version-actions :deep(.v-btn) {
    width: 100%;
  }

  .xray-install-status {
    justify-content: flex-start;
  }

  .reverse-proxy-header,
  .reverse-proxy-actions {
    align-items: stretch;
    flex-direction: column;
  }

  .reverse-proxy-status {
    justify-content: flex-start;
  }

  .reverse-proxy-actions :deep(.v-btn) {
    width: 100%;
  }
}

:deep(.ui-choice-field),
.ui-range-field {
  min-height: 64px;
  padding: 4px 0;
}

:deep(.ui-choice-label),
.ui-range-header {
  color: rgba(var(--v-theme-on-surface), 0.68);
  font-size: 12px;
  line-height: 1.2;
  margin-bottom: 7px;
}

.ui-range-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 9px;
}

.ui-range-value {
  flex: 0 0 auto;
  min-width: 48px;
  border-radius: 999px;
  background: rgba(var(--v-theme-primary), 0.14);
  color: rgb(var(--v-theme-primary));
  font-size: 12px;
  font-weight: 700;
  padding: 3px 8px;
  text-align: center;
}

.ui-range {
  --ui-range-percent: 0%;
  display: block;
  width: 100%;
  height: 24px;
  margin: 0;
  appearance: none;
  background: transparent;
  cursor: pointer;
}

.ui-range::-webkit-slider-runnable-track {
  height: 6px;
  border-radius: 999px;
  background: linear-gradient(
    90deg,
    rgb(var(--v-theme-primary)) 0 var(--ui-range-percent),
    rgba(var(--v-theme-on-surface), 0.16) var(--ui-range-percent) 100%
  );
}

.ui-range::-webkit-slider-thumb {
  width: 18px;
  height: 18px;
  border: 3px solid rgb(var(--v-theme-surface));
  border-radius: 50%;
  appearance: none;
  background: rgb(var(--v-theme-primary));
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
  margin-top: -6px;
}

.ui-range::-moz-range-track {
  height: 6px;
  border-radius: 999px;
  background: rgba(var(--v-theme-on-surface), 0.16);
}

.ui-range::-moz-range-progress {
  height: 6px;
  border-radius: 999px;
  background: rgb(var(--v-theme-primary));
}

.ui-range::-moz-range-thumb {
  width: 14px;
  height: 14px;
  border: 3px solid rgb(var(--v-theme-surface));
  border-radius: 50%;
  background: rgb(var(--v-theme-primary));
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
}

.ui-range:focus-visible {
  outline: 2px solid rgba(var(--v-theme-primary), 0.35);
  outline-offset: 4px;
}
</style>
