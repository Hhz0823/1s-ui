<template>
  <section class="proxy-client">
    <header v-if="!desktop" class="page-heading pc-header">
      <div>
        <h1><v-icon icon="mdi-router-network" class="heading-icon"/>{{ $t('proxyClient.title') }}</h1>
        <v-menu :close-on-content-click="false" max-width="380">
          <template #activator="{ props }">
            <v-btn v-bind="props" icon="mdi-information-outline" size="small" variant="text" :aria-label="$t('proxyClient.title')"/>
          </template>
          <v-card class="pa-4 text-body-2">{{ $t('proxyClient.hint') }}</v-card>
        </v-menu>
      </div>
      <div class="pc-actions">
        <v-select :model-value="server" :disabled="!!busy" :items="deviceOptions" item-title="title" item-value="value" item-props="props"
          :label="$t('proxyClient.device')" density="compact" hide-details class="pc-device" @update:model-value="switchDevice" />
        <v-btn icon="mdi-refresh" :disabled="!!busy" :aria-label="$t('actions.update')" variant="tonal" :loading="refreshing" :title="$t('actions.update')" @click="load()" />
      </div>
    </header>

    <v-alert v-if="errorMessage" type="error" variant="tonal" density="compact" closable @click:close="errorMessage = ''">{{ errorMessage }}</v-alert>
    <v-progress-linear v-if="loading" indeterminate />

    <template v-if="state">
      <div class="pc-status telemetry-panel" :class="{'is-live':state.applied && state.settings.enabled,'is-editing':tab==='settings'}">
        <div class="pc-status__switch">
          <button type="button" class="pc-power" role="switch" :aria-checked="state.settings.enabled"
            :aria-label="$t('proxyClient.title')" :disabled="!!busy" @click="setEnabled(!state.settings.enabled)">
            <v-progress-circular v-if="busy==='mode'" indeterminate size="21" width="2"/>
            <v-icon v-else icon="mdi-power" size="26"/>
          </button>
          <div>
            <strong>{{ state.settings.enabled ? $t('proxyClient.on') : $t('proxyClient.off') }}</strong>
            <div class="pc-sub">
              <span class="pc-dot" :class="statusClass" />
              {{ statusText }}
            </div>
            <button v-if="state.settings.tun || state.settings.mixed" type="button" class="pc-access"
              :title="$t('proxyClient.tabs.settings')" @click="tab='settings'">
              <bdi v-if="state.settings.tun">TUN</bdi>
              <bdi v-if="state.settings.mixed">HTTP / SOCKS5 · {{ state.settings.mixed_port }}</bdi>
              <v-icon icon="mdi-chevron-right" size="14"/>
            </button>
          </div>
        </div>
        <div class="pc-status__mode">
          <div class="pc-label">{{ $t('proxyClient.mode') }}</div>
          <v-btn-toggle :model-value="state.settings.mode" mandatory density="compact" color="primary" variant="outlined" divided
            :disabled="!!busy" @update:model-value="setMode">
            <v-btn value="rule">{{ $t('proxyClient.modes.rule') }}</v-btn>
            <v-btn value="gfw">{{ $t('proxyClient.modes.gfw') }}</v-btn>
            <v-btn value="global">{{ $t('proxyClient.modes.global') }}</v-btn>
          </v-btn-toggle>
        </div>
        <div class="pc-status__exit">
          <IpCheckTarget v-model="ipTarget" compact :disabled="!!busy" @update:model-value="exit=null" class="pc-target"/>
          <div class="pc-exit">
            <span v-if="exit" :class="exit.ok ? '' : 'text-error'" dir="auto">
              <RegionFlag v-if="exit.ok" :region="exit.country" /> {{ exit.ok ? `${exit.ip} · ${exit.delay_ms} ms` : exit.error }}
            </span>
            <v-btn size="small" variant="tonal" prepend-icon="mdi-crosshairs-gps" :loading="busy === 'exit'" :disabled="!state.applied || !!busy" @click="checkExit">{{ $t('proxyClient.checkExit') }}</v-btn>
          </div>
        </div>
      </div>
      <v-alert v-if="state.settings.enabled && state.problem" type="warning" variant="tonal" density="compact">{{ problemText(state.problem) }}</v-alert>

      <slot name="proxy-tools"/>
      <v-tabs v-model="tab" color="primary" density="compact">
        <v-tab value="nodes">{{ $t('proxyClient.tabs.nodes') }} ({{ state.nodes.length }})</v-tab>
        <v-tab value="subscriptions">{{ $t('proxyClient.tabs.subscriptions') }} ({{ state.subscriptions.length }})</v-tab>
        <v-tab value="settings">{{ $t('proxyClient.tabs.settings') }}</v-tab>
      </v-tabs>

      <v-window v-model="tab">
        <v-window-item value="nodes">
          <div v-if="state.nodes.length" class="pc-toolbar pc-node-tools">
            <v-select :aria-label="$t('fleet.signals.source')" v-model="nodeFilter" :items="filterOptions" item-title="title" item-value="value" density="compact" hide-details class="pc-filter" />
            <v-text-field v-model="search" :placeholder="$t('fleet.signals.nodeSearch')" :aria-label="$t('fleet.signals.nodeSearch')" prepend-inner-icon="mdi-magnify" density="compact" hide-details clearable class="pc-search" />
            <v-spacer />
            <v-btn variant="tonal" prepend-icon="mdi-auto-fix" :color="state.settings.auto ? 'primary' : undefined" :disabled="!!busy" @click="select(0)">
              {{ $t('proxyClient.auto') }}
            </v-btn>
            <v-btn class="pc-test" variant="tonal" prepend-icon="mdi-timer-outline" :loading="busy === 'test'" :disabled="!!busy || state.testing || !testIds.length" @click="testNodes(testIds)">
              {{ state.testing ? $t('fleet.signals.testing') : $t('fleet.signals.test',{n:testIds.length}) }}
            </v-btn>
            <v-btn color="primary" prepend-icon="mdi-plus" :disabled="!!busy" @click="nodeDialog.visible = true">{{ $t('proxyClient.addNodes') }}</v-btn>
          </div>
          <div v-if="state.nodes.length" class="pc-results">
            <div class="telemetry-filters">
              <button v-for="key in results" :key="key" type="button" :data-state="key" :aria-pressed="resultFilter===key"
                @click="resultFilter=resultFilter===key?'all':key">
                {{ $t('fleet.signals.'+key) }} <b>{{ resultCounts[key] }}</b>
              </button>
            </div>
            <v-spacer/>
            <button v-if="activeId" type="button" class="pc-locate" :title="$t('fleet.signals.locate')" :aria-label="$t('fleet.signals.locate')" @click="locate">
              <v-icon icon="mdi-crosshairs-gps" size="18"/>
            </button>
            <v-select v-model="order" class="pc-order" :items="orders" :aria-label="$t('fleet.signals.order')" prepend-inner-icon="mdi-sort-variant" density="compact" hide-details/>
          </div>
          <v-alert v-if="state.nodes.some(n=>n.protocol==='tsubasa')" :type="state.platform.yamabiko?'info':'warning'" variant="tonal" density="compact" class="mb-3">
            {{ $t(state.platform.yamabiko?'fleet.tsubasaReady':'fleet.tsubasaMissing') }}
            <a v-if="!state.platform.yamabiko" href="https://github.com/AFK-in-RL/yamabiko/releases" target="_blank" rel="noopener noreferrer">Yamabiko ↗</a>
          </v-alert>
          <div v-if="!state.nodes.length" class="setup-actions my-4">
            <button type="button" :disabled="!!busy" @click="nodeDialog.visible=true">
              <v-icon icon="mdi-link-variant"/><span><strong>{{ $t('proxyClient.addNodes') }}</strong>sing-box · Xray · Tsubasa</span><v-icon icon="mdi-plus" size="18"/>
            </button>
            <button type="button" :disabled="!!busy" @click="openSubscription()">
              <v-icon icon="mdi-rss"/><span><strong>{{ $t('proxyClient.addSubscription') }}</strong>{{ $t('fleet.deploy.subscription') }}</span><v-icon icon="mdi-plus" size="18"/>
            </button>
          </div>
          <v-btn v-else-if="!visibleNodes.length" variant="text" @click="clearFilters">{{ $t('panelUX.noMatch') }} · {{ $t('panelUX.clear') }}</v-btn>
          <div ref="list" class="pc-nodes">
            <div v-for="node in pageNodes" :key="node.id" class="pc-node" tabindex="-1" :class="{ 'pc-node--active': activeId === node.id }">
              <v-icon :icon="activeId===node.id ? 'mdi-check-circle' : 'mdi-circle-outline'" size="17" />
              <div class="pc-node__main">
                <div class="pc-node__name" dir="auto" :title="node.name">{{ node.name }}</div>
                <div class="pc-node__meta">
                  <v-chip size="x-small" variant="tonal" label>{{ protocolName(node.protocol) }}</v-chip>
                  <span dir="ltr">{{ address(node) }}</span>
                  <span v-if="node.subscription">· {{ node.subscription }}</span>
                </div>
              </div>
              <div class="pc-node__delay" :title="testTitle(node)" :aria-label="testTitle(node)">
                <span v-if="node.tcp_ms" class="text-medium-emphasis">TCP {{ node.tcp_ms }} ms</span>
                <strong v-if="testState(node)==='passed'" :class="delayColor(node.delay_ms)"><v-icon :icon="node.delay_ms<300?'mdi-signal-cellular-3':node.delay_ms<800?'mdi-signal-cellular-2':'mdi-signal-cellular-1'" size="15"/> {{ node.delay_ms }} ms</strong>
                <strong v-else-if="node.tested_at" class="text-error">{{ /timed out|timeout/i.test(node.test_error) ? $t('proxyClient.timeout') : $t('proxyClient.failed') }}</strong>
                <span v-else>{{ $t('fleet.signals.untested') }}</span>
              </div>
              <div class="pc-node__actions">
                <v-btn v-if="typeof node.overrides==='string' && !externalNode(node)" size="small" variant="text" icon="mdi-tune-variant" :title="$t('networkCenter.advancedFor',{tag:node.name})" :aria-label="$t('networkCenter.advancedFor',{tag:node.name})" :disabled="!!busy" @click="editNode(node)" />
                <v-btn size="small" variant="text" icon="mdi-timer-outline" :loading="testingNode===node.id" :aria-label="$t('proxyClient.test')+' '+node.name" :title="canTest(node)?$t('proxyClient.test'):$t('fleet.nativeTest')" :disabled="!!busy || state.testing || !canTest(node)" @click="testNodes([node.id])" />
                <v-btn size="small" :variant="activeId === node.id ? 'flat' : 'tonal'" color="primary" :disabled="!!busy || (!state.settings.auto && state.settings.node_id === node.id)" @click="select(node.id)">
                  {{ $t('proxyClient.use') }}
                </v-btn>
                <v-btn v-if="!node.subscription_id" size="small" variant="text" icon="mdi-delete-outline" color="error" :aria-label="$t('actions.del')" :title="$t('actions.del')" :disabled="!!busy" @click="deleteNode(node)" />
              </div>
            </div>
          </div>
          <div class="pc-pages" v-if="pageCount>1">
            <small>{{ $t('topo.portCount',{shown:pageNodes.length,count:visibleNodes.length}) }}</small>
            <v-pagination v-model="pageNumber" :length="pageCount" density="compact" :total-visible="5"/>
          </div>
        </v-window-item>

        <v-window-item value="subscriptions">
          <div class="pc-toolbar">
            <v-spacer />
            <v-btn variant="tonal" prepend-icon="mdi-cloud-sync-outline" :loading="busy === 'update'" :disabled="!!busy || !state.subscriptions.length" @click="updateSubscription(0)">
              {{ $t('proxyClient.updateAll') }}
            </v-btn>
            <v-btn color="primary" prepend-icon="mdi-plus" :disabled="!!busy" @click="openSubscription()">{{ $t('proxyClient.addSubscription') }}</v-btn>
          </div>
          <v-alert v-if="!state.subscriptions.length" type="info" variant="tonal" density="compact">{{ $t('proxyClient.noSubscriptions') }}</v-alert>
          <div v-for="item in state.subscriptions" :key="item.id" class="pc-sub-card">
            <div class="pc-sub-card__head">
              <strong dir="auto">{{ item.name }}</strong>
              <v-chip v-if="!item.enabled" size="x-small" variant="tonal" label>{{ $t('proxyClient.disabled') }}</v-chip>
              <v-spacer />
              <v-btn size="small" variant="text" icon="mdi-cloud-sync-outline" :aria-label="$t('proxyClient.update')" :title="$t('proxyClient.update')" :disabled="!!busy" @click="updateSubscription(item.id)" />
              <v-btn size="small" variant="text" icon="mdi-pencil-outline" :aria-label="$t('actions.edit')" :title="$t('actions.edit')" :disabled="!!busy" @click="openSubscription(item)" />
              <v-btn size="small" variant="text" icon="mdi-delete-outline" color="error" :aria-label="$t('actions.del')" :title="$t('actions.del')" :disabled="!!busy" @click="deleteSubscription(item)" />
            </div>
            <div class="pc-sub-card__meta" dir="ltr">{{ maskUrl(item.url) }}</div>
            <div class="pc-sub-card__meta">
              <span>{{ $t('proxyClient.nodeCount', { n: item.node_count }) }}</span>
              <span v-if="item.total">· {{ $t('proxyClient.traffic') }} {{ bytes(item.upload + item.download) }} / {{ bytes(item.total) }}</span>
              <span v-if="item.expire">· {{ $t('proxyClient.expire') }} {{ date(item.expire) }}</span>
              <span v-if="item.updated_at">· {{ $t('proxyClient.updatedAt') }} {{ dateTime(item.updated_at) }}</span>
              <span>· {{ item.auto_update ? $t('proxyClient.everyHours', { n: item.auto_update }) : $t('proxyClient.manualUpdate') }}</span>
            </div>
            <div v-if="item.total" class="pc-quota"><span :style="{ width: Math.min(100, (item.upload + item.download) * 100 / item.total) + '%' }" /></div>
            <div v-if="item.last_error" class="text-error pc-sub-card__meta">{{ item.last_error }}</div>
          </div>
        </v-window-item>

        <v-window-item value="settings">
          <form v-if="form" class="pc-settings" autocomplete="off" @submit.prevent>
            <section>
              <h3>{{ $t('proxyClient.access') }}</h3>
              <template v-if="!desktop">
                <v-switch v-model="form.tun" color="primary" hide-details :label="$t('proxyClient.tun')" />
                <div v-if="form.tun" class="pc-help">{{ $t('proxyClient.tunHint') }}</div>
                <v-alert v-if="form.tun && tunProblem" type="warning" variant="tonal" density="compact" class="mt-2">{{ tunProblem }}</v-alert>
                <template v-if="state.platform.openwrt && form.tun">
                  <v-switch v-model="form.dns_hijack" color="primary" hide-details :label="$t('proxyClient.dnsHijack')" />
                  <div class="pc-help">{{ $t('proxyClient.dnsHijackHint') }}</div>
                </template>
                <v-switch v-model="form.mixed" color="primary" hide-details :label="$t('proxyClient.mixed')" class="mt-2" />
              </template>
              <p v-else class="pc-help">{{ t('fleet.mixed') }}</p>
              <v-row v-if="form.mixed" dense class="mt-1">
                <v-col cols="12" sm="5">
                  <v-select v-model="form.mixed_listen" :disabled="!!desktop" :items="listenOptions" item-title="title" item-value="value" :label="$t('proxyClient.mixedListen')" density="compact" />
                </v-col>
                <v-col cols="12" sm="3">
                  <v-text-field v-model.number="form.mixed_port" type="number" min="1" max="65535" :label="$t('proxyClient.port')" density="compact" dir="ltr" />
                </v-col>
                <v-col cols="6" sm="2">
                  <v-text-field v-model="form.mixed_username" :label="$t('proxyMonitor.username')" density="compact" autocomplete="off" />
                </v-col>
                <v-col cols="6" sm="2">
                  <v-text-field v-model="form.mixed_password" type="password" :label="$t('proxyMonitor.password')" density="compact" autocomplete="new-password" />
                </v-col>
              </v-row>
            </section>

            <AdvancedOptions :hint="t('networkCenter.clientMore')" :invalid="!!settingsError.advanced">
              <div class="pc-options">
                <section>
                  <h3>{{ $t('proxyClient.autoSection') }}</h3>
                  <v-row dense>
                    <v-col cols="12" sm="6">
                      <v-select v-model="form.auto_subscription" :items="autoSubscriptionOptions" item-title="title" item-value="value" :label="$t('proxyClient.autoFrom')" density="compact" />
                    </v-col>
                    <v-col cols="12" sm="6">
                      <v-text-field v-model="form.auto_filter" :label="$t('proxyClient.autoFilter')" :placeholder="$t('proxyClient.autoFilterHint')" persistent-placeholder density="compact" />
                    </v-col>
                    <v-col cols="6">
                      <v-select v-model="form.auto_interval" :items="[60, 180, 300, 600, 1800]" :item-title="(value: number) => $t('proxyMonitor.everyMinutes', { n: value / 60 })" :label="$t('proxyClient.autoInterval')" density="compact" />
                    </v-col>
                    <v-col cols="6">
                      <v-text-field v-model.number="form.auto_tolerance" type="number" min="0" max="1000" suffix="ms" :label="$t('proxyClient.autoTolerance')" density="compact" />
                    </v-col>
                    <v-col cols="12">
                      <IpCheckTarget v-model="form.test_url" placeholder="https://www.gstatic.com/generate_204" :label="$t('proxyClient.testUrl')" custom compact/>
                    </v-col>
                  </v-row>
                </section>

                <section>
                  <h3>DNS</h3>
                  <v-row dense>
                    <v-col cols="12" sm="6">
                      <v-text-field v-model="form.direct_dns" :label="$t('proxyClient.directDns')" :hint="$t('proxyClient.directDnsHint')" persistent-hint density="compact" dir="ltr" />
                    </v-col>
                    <v-col cols="12" sm="6">
                      <v-text-field v-model="form.remote_dns" :label="$t('proxyClient.remoteDns')" :hint="$t('proxyClient.remoteDnsHint')" persistent-hint density="compact" dir="ltr" />
                    </v-col>
                    <v-col cols="6" sm="3">
                      <v-text-field v-model.number="form.dns_port" type="number" min="1" max="65535" :label="$t('proxyClient.dnsPort')" density="compact" dir="ltr" />
                    </v-col>
                    <v-col cols="6" sm="9">
                      <v-switch v-model="form.ipv6" color="primary" hide-details :label="$t('proxyClient.ipv6')" density="compact" />
                    </v-col>
                  </v-row>
                </section>

                <section>
                  <h3>{{ $t('proxyClient.routing') }}</h3>
                  <v-switch v-model="form.block_quic" color="primary" hide-details :label="$t('proxyClient.blockQuic')" />
                  <v-row dense class="mt-1">
                    <v-col cols="12" sm="6">
                      <v-textarea v-model="lists.bypass_ips" :label="$t('proxyClient.bypassIps')" :hint="$t('proxyClient.ipsHint')" persistent-hint rows="3" auto-grow density="compact" dir="ltr" />
                    </v-col>
                    <v-col cols="12" sm="6">
                      <v-textarea v-model="lists.proxy_ips" :label="$t('proxyClient.proxyIps')" :hint="$t('proxyClient.proxyIpsHint')" persistent-hint rows="3" auto-grow density="compact" dir="ltr" />
                    </v-col>
                    <v-col cols="12" sm="6">
                      <v-textarea v-model="lists.direct_domains" :label="$t('proxyClient.directDomains')" :hint="$t('proxyClient.domainsHint')" persistent-hint rows="3" auto-grow density="compact" dir="ltr" />
                    </v-col>
                    <v-col cols="12" sm="6">
                      <v-textarea v-model="lists.proxy_domains" :label="$t('proxyClient.proxyDomains')" :hint="$t('proxyClient.domainsHint')" persistent-hint rows="3" auto-grow density="compact" dir="ltr" />
                    </v-col>
                  </v-row>
                </section>

                <section>
                  <h3>{{ $t('proxyClient.ruleFiles') }}</h3>
                  <div v-for="rule in state.rule_sets" :key="rule.tag" class="pc-rule">
                    <span>{{ $t('proxyClient.rules.' + rule.tag.replace('client-', '')) }}</span>
                    <small v-if="rule.ready" class="text-medium-emphasis">{{ bytes(rule.size) }} · {{ dateTime(rule.updated_at) }}</small>
                    <small v-else class="text-warning">{{ $t('proxyClient.notDownloaded') }}</small>
                  </div>
                  <div class="pc-help">{{ $t('proxyClient.ruleFilesHint') }}</div>
                  <v-btn variant="tonal" size="small" prepend-icon="mdi-download-outline" class="mt-2" :loading="busy === 'rules'" :disabled="!!busy" @click="updateRules">{{ $t('proxyClient.updateRules') }}</v-btn>
                </section>
              </div>
            </AdvancedOptions>

            <div class="pc-save">
              <span v-if="settingsError.basic || settingsError.advanced" class="text-warning text-body-small" role="status">{{ settingsError.basic || settingsError.advanced }}</span>
              <v-btn variant="text" :disabled="!!busy" @click="resetForm">{{ $t('proxyClient.revert') }}</v-btn>
              <v-btn color="primary" variant="tonal" :loading="busy === 'settings'" :disabled="!!busy || !!settingsError.basic || !!settingsError.advanced" @click="saveSettings">{{ $t('actions.save') }}</v-btn>
            </div>
          </form>
        </v-window-item>
      </v-window>
    </template>

    <v-dialog v-model="nodeEdit.visible" max-width="680" scrollable>
      <v-card><v-card-title>{{ $t('networkCenter.advancedFor',{tag:nodeEdit.name}) }}</v-card-title>
        <v-card-text><ProtocolFields v-if="nodeEdit.visible" :key="nodeEdit.id" v-model="nodeEdit.options" mode="client" :protocol="nodeEdit.protocol" @valid="nodeEdit.valid=$event" /></v-card-text>
        <v-card-actions><v-spacer/><v-btn @click="nodeEdit.visible=false">{{ $t('actions.close') }}</v-btn><v-btn color="primary" :disabled="!nodeEdit.valid || !!busy" @click="saveNode">{{ $t('actions.save') }}</v-btn></v-card-actions>
      </v-card></v-dialog>
    <v-dialog v-model="nodeDialog.visible" max-width="620">
      <v-card>
        <v-card-title>{{ $t('proxyClient.addNodes') }}</v-card-title>
        <v-card-text>
          <v-alert v-if="errorMessage" class="mb-3" type="error" density="compact" variant="tonal">{{errorMessage}}</v-alert>
          <v-textarea v-model="nodeDialog.links" spellcheck="false" autocomplete="off" :label="$t('proxyClient.links')" :hint="desktop?$t('fleet.nativeHint'):$t('proxyClient.linksHint')" persistent-hint rows="6" dir="ltr" />
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="nodeDialog.visible = false">{{ $t('actions.close') }}</v-btn>
          <v-btn color="primary" variant="tonal" :loading="busy === 'nodes'" :disabled="!nodeDialog.links.trim()" @click="addNodes">{{ $t('actions.add') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="subDialog.visible" max-width="620" scrollable>
      <v-card>
        <v-card-title>{{ subDialog.form.id ? $t('proxyClient.editSubscription') : $t('proxyClient.addSubscription') }}</v-card-title>
        <v-card-text>
          <v-text-field v-model="subDialog.form.name" :label="$t('proxyMonitor.name')" />
          <v-text-field v-model="subDialog.form.url" autocomplete="off" spellcheck="false" :label="$t('proxyClient.subscriptionUrl')" :hint="$t('proxyClient.subscriptionUrlHint')" persistent-hint dir="ltr" class="mb-3" />
          <v-row dense align="center">
            <v-col cols="12" sm="8">
              <v-select v-model="subDialog.form.auto_update" :items="autoUpdateOptions" item-title="title" item-value="value" :label="$t('proxyClient.autoUpdate')" hide-details />
            </v-col>
            <v-col cols="12" sm="4">
              <v-switch v-model="subDialog.form.enabled" color="primary" hide-details :label="$t('proxyClient.enabled')" />
            </v-col>
          </v-row>
          <AdvancedOptions :hint="t('networkCenter.subscriptionMore')">
            <v-text-field v-model="subDialog.form.user_agent" :label="$t('proxyClient.userAgent')" placeholder="v2rayN/7.13.8" persistent-placeholder dir="ltr" hide-details/>
            <v-switch v-model="subDialog.form.proxy_update" color="primary" hide-details :label="$t('proxyClient.proxyUpdate')" />
          </AdvancedOptions>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="subDialog.visible = false">{{ $t('actions.close') }}</v-btn>
          <v-btn color="primary" variant="tonal" :loading="busy === 'subscription'" :disabled="!subDialog.form.url.trim()" @click="saveSubscription">{{ $t('actions.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </section>
</template>

<script lang="ts" setup>
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import IpCheckTarget from '@/components/IpCheckTarget.vue'
import RegionFlag from '@/components/RegionFlag.vue'
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { hostPort } from '@/utils/listTable'
import { compareMetric, testState, testFilters as results } from '@/utils/proxyPanel'
import { useRoute, useRouter } from 'vue-router'
import { i18n } from '@/locales'
import { fetchBackendObject } from '@/utils/backend'

const ProtocolFields = defineAsyncComponent(() => import('@/components/ProtocolFields.vue'))

type Settings = {
  enabled: boolean, mode: string, node_id: number, auto: boolean, auto_subscription: number, auto_filter: string
  auto_interval: number, auto_tolerance: number, test_url: string, tun: boolean, mixed: boolean, mixed_listen: string
  mixed_port: number, mixed_username: string, mixed_password: string, direct_dns: string, remote_dns: string
  dns_port: number, dns_hijack: boolean, ipv6: boolean, block_quic: boolean
  bypass_ips: string[], proxy_ips: string[], direct_domains: string[], proxy_domains: string[]
}
type Node = {
  overrides?:string
  id: number, subscription_id: number, subscription?: string, name: string, protocol: string, host: string, port: number
  tcp_ms: number, delay_ms: number, tested_at: number, test_error: string
}
type Subscription = {
  id: number, name: string, url: string, user_agent: string, auto_update: number, enabled: boolean, updated_at: number
  last_error: string, node_count: number, upload: number, download: number, total: number, expire: number, proxy_update: boolean
}
type State = {
  settings: Settings
  platform: { yamabiko?: boolean, os: string, openwrt: boolean, root: boolean, tun_device: boolean, nftables: boolean, dnsmasq: boolean }
  running: boolean, applied: boolean, problem?: string, current?: string, current_id?: number
  subscriptions: Subscription[], nodes: Node[], rule_sets: { tag: string, ready: boolean, size: number, updated_at: number }[]
  dns_hijacked: boolean, testing: boolean
}
type Exit = { ok: boolean, delay_ms: number, ip?: string, country?: string, error?: string }

const props=defineProps<{desktop?:(action:string,raw:string)=>Promise<any>,ask?:(message:string)=>Promise<boolean>}>()
const emit=defineEmits<{status:[active:boolean,port:number,auth:boolean,current:string]}>()
const t = (key: string, values?: Record<string, unknown>) => i18n.global.t(key, values ?? {})
const route = useRoute()
const router = useRouter()

const requestedServer=computed(()=>{
  const value=Number(route.query.server)
  return !props.desktop && Number.isSafeInteger(value) && value>0 ? value : 0
})
const server=ref(requestedServer.value)
const devices = ref<{ id: number, name: string, online: boolean, supported: boolean }[]>([])
const state = shallowRef<State | null>(null)
const form = ref<Settings | null>(null)
const lists = reactive({ bypass_ips: '', proxy_ips: '', direct_domains: '', proxy_domains: '' })
const loading = ref(true)
const refreshing = ref(false)
const busy = ref('')
const errorMessage = ref('')
const exit = ref<Exit | null>(null)
const ipTarget=ref('')
const tab = ref('nodes')
const nodeFilter = ref(-1)
const search = ref('')
const nodeEdit=reactive({visible:false,id:0,name:'',protocol:'',expected:'',options:{} as Record<string,any>,valid:true})
const editNode=(node:Node)=>Object.assign(nodeEdit,{visible:true,id:node.id,name:node.name,protocol:node.protocol,expected:node.overrides??'',options:JSON.parse(node.overrides||'{}'),valid:true})
const saveNode=async()=>{if(await call('node-settings','nodes.settings',{id:nodeEdit.id,expected:nodeEdit.expected,options:nodeEdit.options}))nodeEdit.visible=false}
const nodeDialog = reactive({ visible: false, links: '' })
const emptySubscription = () => ({ id: 0, name: '', url: '', user_agent: '', auto_update: 24, enabled: true, proxy_update: false })
const subDialog = reactive({ visible: false, form: emptySubscription() })
let timer: number | undefined

const endpoint = computed(() => server.value ? `api/proxy-client?server=${server.value}` : 'api/proxy-client')

const deviceOptions = computed(() => [
  { value: 0, title: t('proxyClient.thisDevice'), props: {} },
  ...devices.value.filter(device => device.id).map(device => ({
    value: device.id,
    title: device.name + (!device.online ? ` (${t('agent.offline')})` : !device.supported ? ` (${t('relaySpeedtest.needsUpdate')})` : ''),
    props: { disabled: !device.online || !device.supported },
  })),
])
const listenOptions = computed(() => [
  { value: 'lan', title: t('proxyClient.listen.lan') },
  { value: 'local', title: t('proxyClient.listen.local') },
  { value: 'all', title: t('proxyClient.listen.all') },
])
const autoUpdateOptions = computed(() => [
  { value: 0, title: t('proxyClient.manualUpdate') },
  ...[6, 12, 24, 48, 168].map(value => ({ value, title: t('proxyClient.everyHours', { n: value }) })),
])
const filterOptions = computed(() => [
  { value: -1, title: t('proxyClient.allNodes') },
  { value: 0, title: t('proxyClient.manualNodes') },
  ...(state.value?.subscriptions || []).map(item => ({ value: item.id, title: item.name })),
])
const autoSubscriptionOptions = computed(() => [
  { value: 0, title: t('proxyClient.allNodes') },
  ...(state.value?.subscriptions || []).map(item => ({ value: item.id, title: item.name })),
])
const resultFilter = ref<typeof results[number]>('all')
const order = ref('default')
const orders = computed(() => ['default','delay','recent','name'].map(value=>({value,title:t('fleet.signals.'+value)})))
const address=(node:Node)=>hostPort(node.host,node.port)
const candidates = computed(() => {
  const keyword = (search.value || '').trim().toLowerCase()
  return (state.value?.nodes || []).filter(node =>
    (nodeFilter.value < 0 || node.subscription_id === nodeFilter.value) &&
    (!keyword || [node.name,address(node),node.protocol,protocolName(node.protocol),node.subscription].join(' ').toLowerCase().includes(keyword)))
})
const resultCounts = computed(() => {
  const counts = {all:candidates.value.length,passed:0,failed:0,untested:0}
  for (const node of candidates.value) counts[testState(node)]++
  return counts
})
const visibleNodes = computed(() => {
  const nodes = candidates.value.filter(n=>resultFilter.value==='all' || testState(n)===resultFilter.value)
  switch(order.value) {
    case 'delay': return nodes.sort((a,b)=>compareMetric(testState(a)==='passed'?a.delay_ms:undefined,testState(b)==='passed'?b.delay_ms:undefined))
    case 'recent': return nodes.sort((a,b)=>(b.tested_at||0)-(a.tested_at||0))
    case 'name': return nodes.sort((a,b)=>a.name.localeCompare(b.name))
    default: return nodes
  }
})
const testIds = computed(()=>visibleNodes.value.filter(canTest).map(n=>n.id))
const list = ref<HTMLElement>()
function clearFilters() {
  nodeFilter.value=-1
  search.value=''
  resultFilter.value='all'
}
async function locate() {
  clearFilters()
  await nextTick()
  const index=visibleNodes.value.findIndex(node=>node.id===activeId.value)
  if(index<0)return
  pageNumber.value=Math.floor(index/pageSize)+1
  await nextTick()
  const row=list.value?.querySelector<HTMLElement>('.pc-node--active')
  row?.focus({preventScroll:true})
  row?.scrollIntoView({block:'center'})
}
// Keep node tests and filtering scoped to the full result, but only mount one page.
const pageSize = 40
const pageNumber = ref(1)
const pageCount = computed(() => Math.max(1, Math.ceil(visibleNodes.value.length / pageSize)))
const pageNodes = computed(() => visibleNodes.value.slice((pageNumber.value-1)*pageSize, pageNumber.value*pageSize))
watch([nodeFilter,search,resultFilter,order], () => { pageNumber.value = 1 })
watch(pageCount, count => { pageNumber.value = Math.min(pageNumber.value,count) })
const activeId = computed(() => {
  if (!state.value) return 0
  if (state.value.current_id) return state.value.current_id
  return state.value.settings.auto ? 0 : state.value.settings.node_id
})
const statusClass = computed(() => {
  if (!state.value?.settings.enabled) return 'pc-dot--off'
  return state.value.applied ? 'pc-dot--on' : 'pc-dot--warn'
})
const statusText = computed(() => {
  const value = state.value
  if (!value) return ''
  if (!value.settings.enabled) return t('proxyClient.stateOff')
  if (!value.applied) return t('proxyClient.stateNotRunning')
  const node = value.nodes.find(item => item.id === value.current_id)
  const name = node?.name || value.current || ''
  return value.settings.auto ? t('proxyClient.stateAuto', { name }) : t('proxyClient.stateNode', { name })
})
const tunProblem = computed(() => {
  const platform = state.value?.platform
  if (!platform) return ''
  if (platform.os !== 'linux') return t('proxyClient.problems.needLinux')
  if (!platform.root) return t('proxyClient.problems.needRoot')
  if (!platform.tun_device) return t('proxyClient.problems.needTun')
  if (!platform.nftables) return t('proxyClient.problems.noNftables')
  return ''
})

const problemText = (problem: string) => {
  const known: Record<string, string> = {
    'no node is selected': 'noNode',
    'no node matches the automatic selection': 'noAutoNode',
    'the transparent proxy needs Linux': 'needLinux',
    'the transparent proxy needs the panel to run as root': 'needRoot',
    'sing-box is not running': 'notRunning',
  }
  const key = known[problem] || (problem.startsWith('/dev/net/tun') ? 'needTun' : '')
  return key ? t('proxyClient.problems.' + key) : problem
}

const protocolNames: Record<string, string> = {
  vless: 'VLESS', vmess: 'VMess', trojan: 'Trojan', shadowsocks: 'SS', hysteria: 'Hysteria', hysteria2: 'Hysteria2',
  tsubasa: 'Tsubasa', tuic: 'TUIC', anytls: 'AnyTLS', naive: 'Naive', socks: 'SOCKS5', http: 'HTTP', shadowtls: 'ShadowTLS',
}
const protocolName = (type: string):string => type.startsWith('xray-')?'Xray · '+protocolName(type.slice(5)):protocolNames[type] || type.toUpperCase()
const delayColor = (delay: number) => delay < 300 ? 'text-success' : delay < 800 ? 'text-warning' : 'text-error'
const flag = (country?: string) => country && /^[A-Z]{2}$/.test(country)
  ? String.fromCodePoint(...[...country].map(c => 0x1F1E6 + c.charCodeAt(0) - 65))
  : ''
const bytes = (value: number) => {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let index = 0
  while (value >= 1024 && index < units.length - 1) { value /= 1024; index++ }
  return `${value.toFixed(index ? 1 : 0)} ${units[index]}`
}
const date = (seconds: number) => new Date(seconds * 1000).toLocaleDateString()
const dateTime = (seconds: number) => seconds ? new Date(seconds * 1000).toLocaleString() : ''
// Subscription addresses usually carry an account token; show the host only.
const testTitle = (node:Node) => !node.tested_at ? t('fleet.signals.untested') :
  [t('fleet.signals.tested',{time:dateTime(node.tested_at)}),node.test_error].filter(Boolean).join(' · ')
const maskUrl = (value: string) => {
  try {
    const parsed = new URL(value)
    return `${parsed.protocol}//${parsed.host}/…`
  } catch {
    return '…'
  }
}

const resetForm = () => {
  if (!state.value) return
  form.value = JSON.parse(JSON.stringify(state.value.settings))
  for (const key of ['bypass_ips', 'proxy_ips', 'direct_domains', 'proxy_domains'] as const) {
    lists[key] = (state.value.settings[key] ?? []).join('\n')
  }
}

const applyState = (next: State | null, resetSettings = false) => {
  if (!next) return
  const first = !state.value
  if (state.value?.current_id !== next.current_id || state.value?.settings.mode !== next.settings.mode ||
      !next.applied || !next.settings.enabled) exit.value = null
  state.value = next
  if (nodeFilter.value>0 && !next.subscriptions.some(s=>s.id===nodeFilter.value)) nodeFilter.value=-1
  const cfg=next.settings
  emit('status',next.applied && cfg.enabled,cfg.mixed_port,!!(cfg.mixed_username||cfg.mixed_password),next.nodes.find(n=>n.id===(next.current_id||cfg.node_id))?.name||'')
  if (first || resetSettings || !form.value) resetForm()
}

let read: AbortController | undefined
function cancelRead() {
  read?.abort()
  read = undefined
  refreshing.value = false
}
const load = async (resetSettings = false) => {
  if (busy.value || read) return
  const request = read = new AbortController()
  refreshing.value = true
  try {
    const next = props.desktop ? await props.desktop('state','{}') : await fetchBackendObject<State>(endpoint.value,{signal:request.signal})
    if (request.signal.aborted) return
    applyState(next, resetSettings)
    errorMessage.value = ''
  } catch (error: any) {
    if (!request.signal.aborted) errorMessage.value = error?.message || (typeof error==='string'?error:t('failed'))
  } finally {
    if (read === request) {
      read = undefined
      loading.value = refreshing.value = false
    }
  }
}

const loadDevices = async () => {
  try {
    devices.value = await fetchBackendObject<any[]>('api/proxy-client/devices') || []
  } catch {
    devices.value = []
  }
}

const switchDevice = (id:number) => {
  if (busy.value || id === server.value) return
  cancelRead()
  server.value = id
  if (!props.desktop && requestedServer.value!==id) {
    void router.replace({query:{...route.query,server:id || undefined}})
  }
  nodeEdit.visible = nodeDialog.visible = subDialog.visible = false
  nodeDialog.links = ''
  subDialog.form = emptySubscription()
  nodeEdit.options = {}
  clearFilters()
  order.value='default'
  ipTarget.value = errorMessage.value = ''
  pageNumber.value = 1
  state.value = null
  form.value = null
  exit.value = null
  loading.value = true
  void load(true)
}

watch([requestedServer,busy],([id,pending])=>{
  if(!props.desktop && !pending && route.path.endsWith('/proxy-client')) switchDevice(id)
})

// call runs one client action; a state comes back for most of them.
const call = async (name: string, action: string, data?: unknown, resetSettings = false) => {
  if (busy.value) return null
  cancelRead()
  busy.value = name
  try {
    const result = props.desktop?await props.desktop(action,JSON.stringify(data??{})):await fetchBackendObject<any>(endpoint.value, { method: 'POST', body: JSON.stringify({ action, data }) })
    if (result?.settings) applyState(result as State, resetSettings)
    errorMessage.value = ''
    return result
  } catch (error: any) {
    errorMessage.value = error?.message || (typeof error==='string'?error:t('failed'))
    return null
  } finally {
    busy.value = ''
  }
}

defineExpose({load})
const setEnabled = (enabled: boolean) => call('mode', 'mode', { enabled })
const setMode = (mode: string) => call('mode', 'mode', { mode })
const select = (nodeId: number) => call('select', 'select', { node_id: nodeId })
const externalNode = (node:Node) => node.protocol.startsWith('xray-') || node.protocol==='tsubasa'
const canTest = (node:Node) => !externalNode(node) || (state.value?.applied && activeId.value===node.id)
const testingNode = ref(0)
async function testNodes(ids:number[]) {
  // The server interprets an empty list as a request to test the entire device.
  if (!ids.length || busy.value || state.value?.testing) return
  testingNode.value=ids.length===1?ids[0]:0
  try {
    const result=await call('test','test',{ids})
    // Older agents return a snapshot taken before their latency test finishes.
    if(result?.testing)void load()
  } finally {
    testingNode.value=0
  }
}
const updateSubscription = (id: number) => call('update', 'subscription.update', { id })
const updateRules = () => call('rules', 'rules.update')
const checkExit = async () => {
  const id=server.value
  const result = await call('exit', 'exit', {target:ipTarget.value})
  if (result && id===server.value) exit.value = result as Exit
}

const addNodes = async () => {
  const result = await call('nodes', 'nodes.add', { links: nodeDialog.links })
  if (result) {
    nodeDialog.visible = false
    nodeDialog.links = ''
  }
}

const ask = (message:string) => props.ask ? props.ask(message) : confirm(message)
const deleteNode = async (node: Node) => {
  if (!await ask(t('proxyClient.deleteNodeConfirm', { name: node.name }))) return
  await call('nodes', 'nodes.delete', { ids: [node.id] })
}

const openSubscription = (item?: Subscription) => {
  subDialog.form = item
    ? { id: item.id, name: item.name, url: item.url, user_agent: item.user_agent, auto_update: item.auto_update, enabled: item.enabled, proxy_update: item.proxy_update }
    : emptySubscription()
  subDialog.visible = true
}

const saveSubscription = async () => {
  const result = await call('subscription', 'subscription', subDialog.form)
  if (result) subDialog.visible = false
}

const deleteSubscription = async (item: Subscription) => {
  if (!await ask(t('proxyClient.deleteSubscriptionConfirm', { name: item.name }))) return
  await call('update', 'subscription.delete', { id: item.id })
}

const splitLines = (value: string) => value.split(/[\n,]/).map(item => item.trim()).filter(Boolean)

const settingsError = computed(() => {
  const v=form.value
  let basic='',advanced=''
  if(v){
    const validPort=(n:number)=>Number.isInteger(n) && n>=1 && n<=65535
    if(v.mixed && !validPort(v.mixed_port))basic=t('networkCenter.checkPort')
    else if(v.mixed && v.mixed_listen==='all' && (!v.mixed_username || !v.mixed_password))basic=t('networkCenter.proxyAuth')
    else if(v.mixed && v.mixed_password && !v.mixed_username)basic=t('networkCenter.authPair')
    if(v.dns_port!=null && !validPort(v.dns_port))advanced='DNS · '+t('networkCenter.checkPort')
    else if(v.mixed && v.dns_port===v.mixed_port)advanced=t('networkCenter.portOverlap')
    else if(v.auto_tolerance!=null && (!Number.isInteger(v.auto_tolerance)||v.auto_tolerance<0||v.auto_tolerance>1000))advanced=t('networkCenter.badTolerance')
    else if(v.test_url?.trim() && !/^https?:\/\//.test(v.test_url.trim()))advanced=t('networkCenter.testHttp')
  }
  return {basic,advanced}
})

const saveSettings = async () => {
  if (!form.value || !state.value || settingsError.value.basic || settingsError.value.advanced) return
  const settings: Settings = {
    ...form.value,
    // The status bar owns these; keep what the device has now.
    enabled: state.value.settings.enabled, mode: state.value.settings.mode,
    node_id: state.value.settings.node_id, auto: state.value.settings.auto,
    mixed_port: form.value.mixed ? Number(form.value.mixed_port) : state.value.settings.mixed_port, dns_port: Number(form.value.dns_port) || 0,
    auto_tolerance: Number(form.value.auto_tolerance) || 0,
    bypass_ips: splitLines(lists.bypass_ips), proxy_ips: splitLines(lists.proxy_ips),
    direct_domains: splitLines(lists.direct_domains), proxy_domains: splitLines(lists.proxy_domains),
  }
  await call('settings', 'settings', settings, true)
}

onMounted(() => {
  if(!props.desktop)void loadDevices()
  void load(true)
  document.addEventListener('visibilitychange',resume)
  timer = window.setInterval(() => { if (!document.hidden && !busy.value) void load() }, 10000)
})
function resume(){
  if(document.hidden)return
  if(!props.desktop)void loadDevices()
  void load()
}
onBeforeUnmount(() => {
  cancelRead()
  document.removeEventListener('visibilitychange',resume)
  if(timer)window.clearInterval(timer)
})
</script>

<style scoped>
.proxy-client { display:grid; grid-template-columns:minmax(0,1fr); gap:16px; container-type:inline-size; }
.pc-header { align-items:center; flex-wrap:wrap; }
.pc-header > div:first-child { display:flex; gap:5px; align-items:center; }
.pc-actions { display:flex; align-items:center; gap:10px; width:min(302px,100%); }
.pc-device { min-width:0; flex:1; }
.pc-status {
  display:grid; grid-template-columns:minmax(212px,1fr) minmax(244px,auto) minmax(230px,1fr);
  gap:20px; align-items:center; padding:22px 24px;
}
.pc-status.is-live { --signal:var(--mint); }
.pc-status__mode { padding-inline:clamp(14px,1.6vw,28px); border-inline:1px solid var(--ui-separator); min-width:0; }
.pc-status__mode :deep(.v-btn-toggle) { height:auto; flex-wrap:wrap; max-width:100%; }
.pc-status__mode :deep(.v-btn) { min-height:36px; }
.pc-status__switch { display:flex; align-items:center; gap:21px; min-width:0; }
.pc-status__switch>div { min-width:0; }
.pc-power {
  position:relative; margin-inline-start:6px; color:var(--signal); width:56px; height:56px; flex:none; display:grid; place-items:center;
  border-radius:50%; border:1px solid color-mix(in srgb,currentColor 44%,transparent);
  background:color-mix(in srgb,currentColor 9%,var(--ui-surface));
  box-shadow:0 0 0 5px color-mix(in srgb,currentColor 6%,transparent);
}
.pc-power::before,.pc-power::after {
  content:""; position:absolute; inset:-8px; border-radius:50%; pointer-events:none;
  background:repeating-conic-gradient(currentColor 0deg 2deg,transparent 2deg 9deg);
  mask-image:radial-gradient(closest-side,transparent 89%,#000 91%); opacity:.48;
}
.pc-power::after {
  inset:-10px; opacity:.85; background:conic-gradient(from 20deg,currentColor 45deg,transparent 45deg 180deg,currentColor 180deg 225deg,transparent 225deg);
  mask-image:radial-gradient(closest-side,transparent 95%,#000 96%);
}
.pc-power:hover,.pc-power:focus-visible { border-color:currentColor; }
.pc-power:active { transform:scale(.96); }
.pc-power[aria-checked=true] { color:rgb(var(--v-theme-warning)); }
.is-live .pc-power { color:var(--mint); box-shadow:0 0 0 5px rgba(var(--v-theme-success),.1),0 0 24px rgba(var(--v-theme-success),.14); }
.pc-access { display:flex; gap:5px; align-items:center; flex-wrap:wrap; color:var(--ui-link); font-size:.76rem; min-height:27px; }
.pc-access:hover { text-decoration:underline; }
.pc-pages { display:flex; justify-content:flex-end; gap:10px; flex-wrap:wrap; align-items:center; margin-top:14px; color:var(--ui-secondary); }
.pc-sub { display: flex; align-items: center; gap: 6px; font-size: .82rem; color: rgba(var(--v-theme-on-surface), .66); overflow-wrap: anywhere; }
.pc-label { font-size: .75rem; color: rgba(var(--v-theme-on-surface), .6); margin-bottom: 4px; }
.pc-target {width:228px;max-width:100%;margin-bottom:8px}
.pc-status__exit { min-width:0; overflow-wrap:anywhere; }
.pc-exit { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; font-size: .88rem; }
.pc-dot { width: 9px; height: 9px; border-radius: 50%; flex: none; background: rgba(var(--v-theme-on-surface), .3); }
.pc-dot--on { background: rgb(var(--v-theme-success)); }
.pc-dot--warn { background: rgb(var(--v-theme-warning)); }
.pc-toolbar { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; margin: 12px 0; }
.pc-filter { flex:1 1 142px; min-width:0; max-width:195px; }
.pc-search { flex:3 1 196px; min-width:0; max-width:356px; }
.pc-results { display:flex; gap:8px; flex-wrap:wrap; margin:4px 0 12px; align-items:center; }
.pc-order { max-width:180px; min-width:0; flex:0 1 172px; }
.pc-locate { display:grid; place-items:center; width:38px; height:38px; border-radius:var(--ui-radius-control); color:var(--ui-link); }
.pc-locate:hover { background:var(--ui-control); }
.pc-nodes:not(:empty) { overflow:hidden; border:1px solid var(--ui-separator); border-radius:var(--ui-radius-card); background:var(--ui-surface); }
.pc-node { display:grid; grid-template-columns:auto minmax(0,1fr) auto 186px; gap:14px; align-items:center; padding:11px 16px; scroll-margin-block:90px; }
.pc-node + .pc-node { border-top:1px solid var(--ui-separator); }
.pc-node > .v-icon { color:var(--ui-tertiary); }
.pc-node--active > .v-icon { color:var(--ui-link); }
.pc-node:first-child { border-start-start-radius:inherit; border-start-end-radius:inherit; }
.pc-node:last-child { border-end-start-radius:inherit; border-end-end-radius:inherit; }
.pc-node:focus { outline:2px solid var(--ui-link); outline-offset:-2px; }
.pc-node:hover { background:rgba(var(--v-theme-primary),.03); }
.pc-node--active { box-shadow:inset 3px 0 0 var(--ui-link); background:linear-gradient(100deg,rgba(var(--v-theme-primary),.11),rgba(var(--v-theme-primary),.025)); }
.pc-node__main { min-width:0; }
.pc-node__name { font-weight:590; overflow:hidden; text-overflow:ellipsis; white-space:nowrap; }
.pc-node__meta { display:flex; align-items:center; gap:7px; margin-top:2px; font-size:.77rem; color:var(--ui-secondary); overflow:hidden; white-space:nowrap; }
.pc-node__meta span { overflow:hidden; text-overflow:ellipsis; }
.pc-node__meta .v-chip { flex:none; font-size:.68rem; color:var(--ui-link); }
.pc-node__delay { display:flex; flex-direction:column-reverse; align-items:flex-end; color:var(--ui-secondary); font-size:.74rem; font-variant-numeric:tabular-nums; }
.pc-node__delay strong { font-size:.92rem; font-weight:610; }
.pc-node__actions {display:flex;align-items:center;justify-content:flex-end;gap:4px;color:var(--ui-secondary)}
@container(min-width:601px){
  .pc-node__actions { display:grid; grid-template-columns:36px 36px 62px 36px; justify-content:end; }
  .pc-node__actions .v-btn:not(.v-btn--icon) { grid-column:3; }
  .pc-node__actions .v-btn:has(+.v-btn:not(.v-btn--icon)) { grid-column:2; }
}
.pc-sub-card { padding: 10px 14px; margin-bottom: 8px; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius:var(--ui-radius-control); background:var(--ui-surface); }
.pc-sub-card__head { display: flex; align-items: center; gap: 8px; }
.pc-sub-card__meta { font-size: .8rem; color: rgba(var(--v-theme-on-surface), .64); overflow-wrap: anywhere; }
.pc-quota { height: 4px; margin: 6px 0 2px; border-radius: 2px; background: rgba(var(--v-theme-on-surface), .08); overflow: hidden; }
.pc-quota span { display: block; height: 100%; background: rgb(var(--v-theme-primary)); }
.pc-settings,.pc-options { display:grid; gap:14px; grid-template-columns:minmax(0,1fr); }
.pc-settings { margin-top:12px; }
.pc-settings>.advanced-options { margin:0; border:0; padding:0; }
.pc-settings>section:first-child,.pc-options>section { padding: 12px 16px; border: 1px solid rgba(var(--v-border-color), var(--v-border-opacity)); border-radius:var(--ui-radius-control); background:var(--ui-surface); }
.pc-settings h3 { margin: 0 0 6px; font-size: .98rem; }
.pc-help { font-size: .8rem; color: rgba(var(--v-theme-on-surface), .62); margin: 0 0 4px 2px; }
.pc-rule { display: flex; justify-content: space-between; gap: 12px; padding: 4px 0; }
.pc-save { display:flex; flex-wrap:wrap; align-items:center; justify-content:flex-end; gap:10px; }
.pc-save [role=status] {flex:1 0 150px}
@container (max-width:835px) {
  .proxy-client .pc-status { grid-template-columns:1fr; gap:13px; padding:18px; }
  .pc-status__mode { padding:12px 0; border-inline:0; border-block:1px solid var(--ui-separator); }
  .pc-status__exit { display:flex; flex-wrap:wrap; align-items:center; gap:10px; }
  .pc-target { margin-bottom:0; flex:1 1 175px; }
}
@container (min-width:601px) and (max-width:835px) {
  .proxy-client .pc-status {grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:15px}
  .pc-status__mode {border:0;border-inline-start:1px solid var(--ui-separator);padding:0 0 0 14px}
  .pc-status__mode :deep(.v-btn) {min-width:0;padding-inline:9px}
  .pc-status__exit {grid-column:1/-1;padding-top:12px;border-top:1px solid var(--ui-separator)}
  .pc-target {max-width:245px}
  .pc-node-tools {display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:9px}
  .pc-node-tools .v-spacer {display:none}
  .pc-node-tools .pc-filter {grid-column:1;max-width:none}
  .pc-node-tools .pc-search {grid-column:2/-1;max-width:none}
  .pc-node-tools>.v-btn {min-width:0;padding-inline:9px}
}
@container (max-width:600px) {
  .proxy-client .pc-status { padding:13px; gap:10px; }
  .pc-power { width:44px; height:44px; }
  .pc-status__mode :deep(.v-btn) { min-width:0; padding-inline:9px; font-size:.78rem; }
  .pc-status.is-editing .pc-status__exit { display:none; }
  .pc-status.is-editing .pc-status__mode { border-bottom:0; padding-block:9px 0; }
  .pc-status.is-editing .pc-label { display:none }
  .pc-settings>section:first-child,.pc-options>section { padding:10px 12px; }
  .pc-header { flex-direction: column; align-items: stretch; }
  .pc-filter, .pc-search { flex:1 1 130px; max-width:none; }
  .pc-search :deep(input){text-overflow:ellipsis}
  .pc-node-tools {display:grid;grid-template-columns:repeat(6,minmax(0,1fr))}
  .pc-node-tools .pc-filter,.pc-node-tools .pc-search {grid-column:span 3}
  .pc-node-tools>.v-btn {grid-column:span 2;min-width:0;height:auto;white-space:normal}
  .pc-node-tools>.v-btn :deep(.v-btn__content) {overflow-wrap:anywhere}
  .pc-node-tools>.v-btn :deep(.v-btn__prepend) {display:none}
  .pc-target {max-width:100%}
  .pc-toolbar { gap:8px; }
  .pc-toolbar .v-spacer {display:none}
  .pc-toolbar .v-btn { flex:auto; padding-inline:9px; font-size:.81rem; min-height:38px; }
  .pc-results .telemetry-filters { flex:1 0 100%; gap:2px; }
  .pc-results .telemetry-filters button { flex:auto; padding:5px; gap:4px; font-size:.79rem; }
  .pc-results .telemetry-filters b { font-size:.85rem; }
  .pc-header > div:first-child { flex: none; }
  .pc-actions { width:100%; }
  .pc-node { grid-template-columns:minmax(0,1fr) auto; gap:5px 8px; padding:11px 12px; }
  .pc-node > .v-icon { display:none; }
  .pc-node--active .pc-node__name { color:var(--ui-link); }
  .pc-node__delay strong {font-size:.84rem}
  .pc-node__actions .v-btn { min-height:38px; }
  .pc-node__actions { grid-column:1/-1; justify-content:flex-end; flex-wrap:wrap; }
  .pc-pages { justify-content:center; }
}
</style>
