<template>
  <v-dialog transition="dialog-bottom-transition" width="min(580px, calc(100vw - 24px))">
    <v-card class="rounded-lg hub-card" id="qrcode-modal" :loading="loading">
      <v-card-title class="hub-head">
        <div class="hub-title">
          <span class="hub-title__icon" aria-hidden="true"><v-icon icon="mdi-qrcode-scan" size="18" /></span>
          <div class="hub-title__text">
            <span>{{ $t('client.importHub') }}</span>
            <span v-if="client.name" class="hub-client-pill">{{ client.name }}</span>
          </div>
        </div>
        <div class="hub-actions">
          <v-btn
            size="small"
            variant="tonal"
            color="primary"
            prepend-icon="mdi-refresh"
            :loading="refreshing"
            :disabled="loading || !client.id"
            @click="refreshLinks"
          >
            {{ $t('client.refreshLinks') }}
          </v-btn>
          <v-btn icon="mdi-close" size="small" variant="text" :aria-label="$t('actions.close')" @click="$emit('close')" />
        </div>
      </v-card-title>
      <v-divider></v-divider>
      <v-skeleton-loader
        class="mx-auto my-4 border rounded-lg"
        width="88%"
        type="text, image, divider, text, image"
        v-if="loading"
      ></v-skeleton-loader>
      <v-alert v-else-if="!client.id" type="warning" variant="tonal">{{ $t('topo.qrMissing') }}</v-alert>
      <v-card-text v-else class="hub-body">
        <v-tabs
          v-model="tab"
          density="compact"
          fixed-tabs
          align-tabs="center"
          class="hub-tabs"
        >
          <v-tab value="sub" prepend-icon="mdi-rss">{{ $t('setting.sub') }}</v-tab>
          <v-tab value="link" prepend-icon="mdi-link-variant">
            {{ $t('client.links') }}
            <span v-if="clientLinks.length" class="hub-tab-count">{{ clientLinks.length }}</span>
          </v-tab>
        </v-tabs>
        <div class="hub-subtip">{{ $t('client.tapQrToCopy') }}</div>
        <v-alert v-if="hasMasqueLink" type="info" variant="tonal" density="compact" class="hub-masque-alert">
          {{ $t('client.masqueCoreHint') }}
        </v-alert>
        <v-window v-model="tab" class="hub-window">
          <v-window-item value="sub">
            <div class="hub-stack">
              <article v-for="item in subscriptions" :key="item.key" class="hub-item">
                <div class="hub-item__head">
                  <span class="hub-badge" :data-tone="item.tone">{{ item.label }}</span>
                  <v-btn
                    size="x-small"
                    variant="tonal"
                    :color="copiedKey === item.key ? 'success' : 'primary'"
                    :prepend-icon="copiedKey === item.key ? 'mdi-check' : 'mdi-content-copy'"
                    @click="copyToClipboard(item.value, item.key)"
                  >
                    {{ $t('client.copyUrl') }}
                  </v-btn>
                </div>
                <p class="hub-hint">{{ item.hint }}</p>
                <button v-if="qrLevel(item.value)" type="button" class="hub-qr-frame" :aria-label="$t('client.copyUrl') + ' · ' + item.label"
                  @click="copyToClipboard(item.value, item.key)">
                  <QrcodeVue render-as="svg" :level="qrLevel(item.value)" :value="item.value" :size="qrSize" :margin="4" />
                </button>
                <p v-else class="hub-hint">{{ $t('topo.qrTooLong') }}</p>
                <code class="hub-uri" dir="ltr">{{ item.value }}</code>
              </article>

              <article class="hub-item hub-item--accent">
                <div class="hub-item__head">
                  <span class="hub-badge" data-tone="mint">{{ $t('client.singboxImport') }}</span>
                  <div class="hub-item__btns">
                    <v-btn
                      size="x-small"
                      variant="tonal"
                      :color="copiedKey === 'singbox' ? 'success' : 'primary'"
                      :prepend-icon="copiedKey === 'singbox' ? 'mdi-check' : 'mdi-content-copy'"
                      @click="copyToClipboard(singbox, 'singbox')"
                    >
                      {{ $t('client.copyUrl') }}
                    </v-btn>
                    <v-btn :href="singbox" variant="flat" color="primary" size="x-small" prepend-icon="mdi-open-in-app">
                      {{ $t('client.openInSingbox') }}
                    </v-btn>
                  </div>
                </div>
                <p class="hub-hint">{{ $t('client.singboxImportHint') }}</p>
                <button v-if="qrLevel(singbox)" type="button" class="hub-qr-frame" :aria-label="$t('client.copyUrl') + ' · ' + $t('client.singboxImport')"
                  @click="copyToClipboard(singbox, 'singbox')">
                  <QrcodeVue render-as="svg" :level="qrLevel(singbox)" :value="singbox" :size="qrSize" :margin="4" />
                </button>
                <p v-else class="hub-hint">{{ $t('topo.qrTooLong') }}</p>
              </article>
            </div>
          </v-window-item>

          <v-window-item value="link">
            <div class="hub-link-bar">
              <div class="hub-filters" role="group">
                <button
                  v-for="f in linkFilters"
                  :key="f.value"
                  type="button"
                  class="hub-filter-btn"
                  :class="{ active: linkFilter === f.value }"
                  @click="linkFilter = f.value"
                >
                  <span>{{ f.label }}</span>
                  <strong>{{ f.count }}</strong>
                </button>
              </div>
              <v-btn
                v-if="filteredLinks.length"
                size="small"
                variant="tonal"
                :color="copiedKey === 'all-links' ? 'success' : 'primary'"
                :prepend-icon="copiedKey === 'all-links' ? 'mdi-check' : 'mdi-content-copy'"
                @click="copyAllLinks"
              >
                {{ $t('client.copyAllLinks', { n: filteredLinks.length }) }}
              </v-btn>
            </div>

            <v-pagination v-if="pageCount>1" v-model="page" :length="pageCount" :total-visible="5" size="small" />
            <div v-if="filteredLinks.length" class="hub-stack">
              <article v-for="(l, idx) in visibleLinks" :key="idx" class="hub-item">
                <div class="hub-item__head">
                  <div class="hub-node-title">
                    <span class="hub-badge" :data-tone="linkTone(l)">{{ linkProtocol(l.uri) }}</span>
                    <span class="hub-node-remark">{{ linkRemark(l) }}</span>
                  </div>
                  <v-btn
                    size="x-small"
                    variant="tonal"
                    :color="copiedKey === 'link-' + idx ? 'success' : 'primary'"
                    :prepend-icon="copiedKey === 'link-' + idx ? 'mdi-check' : 'mdi-content-copy'"
                    @click="copyToClipboard(l.uri, 'link-' + idx)"
                  >
                    {{ $t('client.copyUrl') }}
                  </v-btn>
                </div>
                <button v-if="qrLevel(l.uri)" type="button" class="hub-qr-frame" :aria-label="$t('client.copyUrl') + ' · ' + linkRemark(l)"
                  @click="copyToClipboard(l.uri, 'link-' + idx)">
                  <QrcodeVue render-as="svg" :level="qrLevel(l.uri)" :value="l.uri" :size="qrSize" :margin="4" />
                </button>
                <p v-else class="hub-hint">{{ $t('topo.qrTooLong') }}</p>
                <code class="hub-uri" dir="ltr">{{ shortUri(l.uri) }}</code>
              </article>
            </div>
            <div v-else class="hub-empty">
              <v-icon icon="mdi-link-off" size="28" />
              <span>{{ $t('client.noLinksInFilter') }}</span>
            </div>
          </v-window-item>
        </v-window>
      </v-card-text>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import QrcodeVue from 'qrcode.vue'
import { linkProtocol, qrLevel, subscriptionURL } from '@/utils/shareLinks'
import Data from '@/store/modules/data'
import { copyText } from '@/utils/clipboard'
import { i18n } from '@/locales'
import { push } from 'notivue'

const linksPerPage = 4

export default {
  props: ['id', 'visible'],
  emits: ['close'],
  data() {
    return {
      tab: 'sub',
      page: 1,
      linkFilter: 'all' as 'all' | 'v2rayn' | 'standard',
      client: <any>{},
      loading: false,
      refreshing: false,
      copiedKey: '',
      copiedTimer: 0 as any,
    }
  },
  methods: {
    qrLevel,
    linkProtocol,
    async load() {
      const id = this.clientId
      this.client = {}
      this.loading = !!id
      if (!id) return
      try {
        const data = await Data().loadClients(id)
        if (id === this.clientId && data?.id === id) this.client = data
      } finally {
        if (id === this.clientId) this.loading = false
      }
    },
    async refreshLinks() {
      if (this.refreshing) return
      this.refreshing = true
      try {
        const id=this.clientId
        if (await Data().refreshClientLinks(id) && id===this.clientId) await this.load()
      } finally {
        this.refreshing = false
      }
    },
    async copyToClipboard(txt: string, key = '') {
      try {
        await copyText(txt)
        if (key) {
          clearTimeout(this.copiedTimer)
          this.copiedKey = key
          this.copiedTimer = setTimeout(() => { this.copiedKey = '' }, 1800)
        }
        push.success({
          message: i18n.global.t('success') + ': ' + i18n.global.t('copyToClipboard'),
          duration: 3500,
        })
      } catch {
        push.error({
          message: i18n.global.t('failed') + ': ' + i18n.global.t('copyToClipboard'),
          duration: 4000,
        })
      }
    },
    copyAllLinks() {
      const payload = this.filteredLinks.map((l: any) => String(l.uri || '').trim()).filter(Boolean).join('\n')
      if (payload) void this.copyToClipboard(payload, 'all-links')
    },
    linkTone(link: any) {
      const uri = String(link.uri || '')
      if (uri.startsWith('v2rayn://')) return 'violet'
      if (uri.startsWith('hysteria2://') || uri.startsWith('hy2://') || uri.startsWith('tuic://')) return 'mint'
      if (uri.startsWith('vless://') || uri.startsWith('anytls://')) return 'blue'
      return 'cyan'
    },
    linkRemark(link: any) {
      return link.remark || i18n.global.t('client.' + (link.type || 'local'))
    },
    shortUri(uri: string) {
      const s = String(uri || '')
      if (s.length <= 92) return s
      return s.slice(0, 56) + ' … ' + s.slice(-26)
    },
  },
  computed: {
    clientId(): number {
      const id=Number(this.id)
      return this.visible && Number.isSafeInteger(id) && id>0 ? id : 0
    },
    pageCount(): number {
      return Math.ceil(this.filteredLinks.length / linksPerPage)
    },
    visibleLinks(): any[] {
      const offset=(this.page-1)*linksPerPage
      return this.filteredLinks.slice(offset,offset+linksPerPage)
    },
    clientSub() {
      return this.client.subscription_url || (Data().subURI + encodeURIComponent(this.client.name ?? ''))
    },
    subscriptions() {
      return [
        { key: 'sub-links', tone: 'blue', label: i18n.global.t('setting.sub'), hint: i18n.global.t('client.subForLinks'), value: this.clientSub },
        { key: 'sub-v2rayn', tone: 'violet', label: 'v2rayN', hint: i18n.global.t('client.subForV2rayn'), value: subscriptionURL(this.clientSub, 'v2rayn') },
        { key: 'sub-json', tone: 'cyan', label: i18n.global.t('setting.jsonSub'), hint: i18n.global.t('client.subForJson'), value: subscriptionURL(this.clientSub, 'json') },
        { key: 'sub-clash', tone: 'violet', label: i18n.global.t('setting.clashSub'), hint: i18n.global.t('client.subForClash'), value: subscriptionURL(this.clientSub, 'clash') },
      ]
    },
    // sing-box apps open this link (the desktop app registers sing-box://)
    // and add the JSON subscription as a remote profile.
    singbox() {
      const url = subscriptionURL(this.clientSub, 'json')
      return 'sing-box://import-remote-profile?url=' + encodeURIComponent(url) + '#' + encodeURIComponent(this.client.name ?? '')
    },
    clientLinks(): any[] {
      return (this.client.links ?? []).filter((l:any) => typeof l?.uri==='string' && l.uri.trim())
    },
    v2raynCount(): number {
      return this.clientLinks.filter((l: any) => String(l.uri || '').startsWith('v2rayn://')).length
    },
    standardCount(): number {
      return this.clientLinks.length - this.v2raynCount
    },
    linkFilters() {
      return [
        { value: 'all' as const, label: i18n.global.t('client.filterAll'), count: this.clientLinks.length },
        { value: 'v2rayn' as const, label: i18n.global.t('client.filterV2rayn'), count: this.v2raynCount },
        { value: 'standard' as const, label: i18n.global.t('client.filterStandard'), count: this.standardCount },
      ]
    },
    filteredLinks(): any[] {
      if (this.linkFilter === 'v2rayn') {
        return this.clientLinks.filter((l: any) => String(l.uri || '').startsWith('v2rayn://'))
      }
      if (this.linkFilter === 'standard') {
        return this.clientLinks.filter((l: any) => !String(l.uri || '').startsWith('v2rayn://'))
      }
      return this.clientLinks
    },
    hasMasqueLink(): boolean {
      return this.clientLinks.some((l: any) => {
        const u = String(l.uri || '')
        return u.startsWith('v2rayn://masque/') || u.startsWith('masque://')
      })
    },
    qrSize() {
      if (this.$vuetify.display.width > 460) return 216
      if (this.$vuetify.display.width > 360) return 196
      return 172
    },
  },
  watch: {
    clientId: {
      immediate: true,
      handler() {
        this.tab = 'sub'
        this.linkFilter = 'all'
        this.page = 1
        this.copiedKey = ''
        void this.load()
      },
    },
    linkFilter() { this.page = 1; this.copiedKey = '' },
    page() { this.copiedKey = '' },
    pageCount(n: number) { if (this.page > n) this.page = Math.max(n, 1) },
  },
  beforeUnmount() {
    clearTimeout(this.copiedTimer)
  },
  components: { QrcodeVue },
}
</script>

<style scoped>
.hub-card {
  border: 1px solid var(--card-glass-border, var(--ui-separator));
  background: var(--card-glass, var(--ui-surface));
  backdrop-filter: var(--card-blur, blur(16px));
  -webkit-backdrop-filter: var(--card-blur, blur(16px));
  position: relative;
  overflow: hidden;
}
.hub-card::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 2px;
  pointer-events: none;
  background: linear-gradient(90deg, var(--signal-cyan, #22d3ee), var(--signal-blue, #5bc4ff) 48%, var(--signal-purple, #a78bfa));
  opacity: .72;
}
.hub-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 14px 18px !important;
}
.hub-title {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.hub-title__icon {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 9px;
  color: var(--signal-blue, var(--ui-link));
  background: color-mix(in srgb, var(--signal-blue, var(--ui-link)) 14%, transparent);
  border: 1px solid color-mix(in srgb, var(--signal-blue, var(--ui-link)) 28%, transparent);
  flex: none;
}
.hub-title__text {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 1rem;
  font-weight: 640;
}
.hub-client-pill {
  font-size: .75rem;
  font-weight: 560;
  font-family: ui-monospace, "SFMono-Regular", Menlo, monospace;
  padding: 2px 9px;
  border-radius: 999px;
  color: var(--ui-link);
  background: color-mix(in srgb, var(--ui-link) 11%, transparent);
  border: 1px solid color-mix(in srgb, var(--ui-link) 24%, transparent);
}
.hub-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}
.hub-body {
  overflow-y: auto;
  max-height: min(76vh, 680px);
  padding: 0 16px 18px !important;
}
.hub-tabs {
  margin-inline: -16px;
  border-bottom: 1px solid var(--ui-separator);
}
.hub-tab-count {
  margin-inline-start: 6px;
  font-size: .72rem;
  font-variant-numeric: tabular-nums;
  padding: 1px 6px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--ui-link) 14%, transparent);
  color: var(--ui-link);
}
.hub-subtip {
  text-align: center;
  font-size: .74rem;
  color: var(--ui-secondary);
  margin: 10px 0 6px;
}
.hub-window {
  margin-top: 6px;
}
.hub-stack {
  display: grid;
  gap: 12px;
}
.hub-item {
  display: grid;
  gap: 10px;
  padding: 14px;
  border-radius: 14px;
  border: 1px solid color-mix(in srgb, var(--ui-separator) 88%, transparent);
  background: color-mix(in srgb, var(--ui-control) 55%, var(--ui-surface));
  transition: border-color var(--ui-duration) var(--ui-ease);
}
.hub-item:hover {
  border-color: color-mix(in srgb, var(--signal-blue, var(--ui-link)) 42%, var(--ui-separator));
}
.hub-item--accent {
  background: linear-gradient(140deg, color-mix(in srgb, var(--mint, #2ee6b8) 8%, transparent), transparent 62%),
    color-mix(in srgb, var(--ui-control) 55%, var(--ui-surface));
}
.hub-item__head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.hub-item__btns {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}
.hub-node-title {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex: 1 1 auto;
}
.hub-node-remark {
  font-size: .84rem;
  font-weight: 560;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hub-badge {
  --tone: var(--signal-blue, var(--ui-link));
  display: inline-flex;
  align-items: center;
  padding: 3px 9px;
  border-radius: 999px;
  font-size: .73rem;
  font-weight: 620;
  letter-spacing: .01em;
  color: var(--tone);
  background: color-mix(in srgb, var(--tone) 13%, transparent);
  border: 1px solid color-mix(in srgb, var(--tone) 28%, transparent);
  flex: none;
}
.hub-badge[data-tone=cyan] { --tone: var(--signal-cyan, #0891b2); }
.hub-badge[data-tone=violet] { --tone: var(--violet, #a78bfa); }
.hub-badge[data-tone=mint] { --tone: var(--mint, #2ee6b8); }
.hub-hint {
  margin: 0;
  font-size: .77rem;
  color: var(--ui-secondary);
  line-height: 1.45;
}
.hub-qr-frame {
  justify-self: center;
  display: inline-flex;
  padding: 10px;
  border-radius: 14px;
  background: #ffffff;
  border: 1px solid rgba(15, 23, 42, .08);
  box-shadow: 0 6px 20px rgba(2, 6, 23, .16);
  cursor: copy;
  transition: transform .16s ease, box-shadow .16s ease;
}
.hub-qr-frame:hover {
  transform: translateY(-1px);
  box-shadow: 0 10px 26px color-mix(in srgb, var(--signal-blue, #5bc4ff) 24%, rgba(2, 6, 23, .2));
}
.hub-uri {
  display: block;
  font-size: .72rem;
  font-family: ui-monospace, "SFMono-Regular", Menlo, monospace;
  color: var(--ui-secondary);
  padding: 6px 10px;
  border-radius: 8px;
  background: rgba(var(--v-theme-on-surface), .045);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.hub-link-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 10px;
}
.hub-filters {
  display: inline-flex;
  gap: 4px;
  padding: 3px;
  border-radius: 10px;
  background: var(--ui-control);
  border: 1px solid var(--ui-separator);
}
.hub-filter-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  border-radius: 7px;
  font-size: .76rem;
  color: var(--ui-secondary);
  cursor: pointer;
  transition: color var(--ui-duration), background-color var(--ui-duration);
}
.hub-filter-btn strong {
  font-variant-numeric: tabular-nums;
  font-weight: 640;
  opacity: .8;
}
.hub-filter-btn.active {
  color: var(--ui-link);
  background: var(--ui-segment-fill);
  box-shadow: var(--ui-segment-shadow);
  font-weight: 580;
}
.hub-masque-alert {
  margin-bottom: 10px;
  font-size: .78rem;
}
.hub-empty {
  display: grid;
  justify-items: center;
  gap: 8px;
  padding: 34px 16px;
  color: var(--ui-secondary);
  font-size: .85rem;
}
</style>
