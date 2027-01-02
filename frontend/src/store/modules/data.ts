import HttpUtils from '@/plugins/httputil'
import { defineStore } from 'pinia'
import { push } from 'notivue'
import { i18n } from '@/locales'
import type { Inbound } from '@/types/inbounds'
import type { Client } from '@/types/clients'
import { resolveFrontendUrl } from '@/utils/backend'

let pendingLoadData: Promise<void> | null = null
let pendingOverview: Promise<void> | null = null
let pendingControllerMode: Promise<boolean> | null = null
type Overview = {inbounds:number, sing:number, xray:number, outbounds:number, clients:number, traffic:number, online:number}

const emptyControllerMode = () => ({
  profile: 'full',
  enabled: true,
  monitor_only: false,
  can_control: true,
  configured: 'full',
  inherited: false,
  can_enable: true,
  agent_count: 0,
  cpu_cores: 0,
  memory_bytes: 0,
  min_cpu_cores: 1,
  min_memory_bytes: 512 * 1024 ** 2,
  lite: false,
  singbox_only: false,
  lite_min_cpu_cores: 1,
  lite_min_memory_bytes: 512 * 1024 ** 2,
})

const Data = defineStore('Data', {
  state: () => ({ 
    lastLoad: 0,
    lastSync: 0,
    lastEditorSync: 0,
    syncMs: 0,
    syncFailed: false,
    overview: null as Overview | null,
    revision: null as number | null,
    inboundNewUser: false,
    saveWarning: "",
    lastSaveConflict: false,
    nodeCores: {} as Record<string,string>,
    reloadItems: localStorage.getItem("reloadItems")?.split(',')?? <string[]>[],
    subURI: "",
    enableTraffic: false,
    onlines: {inbound: <string[]>[], outbound: <string[]>[], user: <string[]>[]},
    config: <any>{},
    routing: null as {xray: Record<string,any>[], exits: number[], shared?: boolean, bridges?: number[], networks?: Record<number,string>} | null,
    inbounds: <any[]>[],
    outbounds: <any[]>[],
    services: <any[]>[],
    endpoints: <any[]>[],
    clients: <any>[],
    tlsConfigs: <any[]>[],
    hostRequirements: <any>null,
    // Set when this page is older than the panel and no newer UI is served yet.
    uiOutdated: <{ ui: string, panel: string } | null>null,
    uiVersionChecked: '',
    controllerMode: <any>emptyControllerMode(),
    controllerModeLoaded: false,
    lastCoreLog: "",
  }),
  getters: {
    hostMeetsRequirements(state): boolean {
      // Normal panel: always OK. Cluster control plane: needs ok when applies.
      const r = state.hostRequirements
      if (!r) return true
      if (r.applies !== true) return true
      return r.ok !== false
    },
  },
  actions: {
    assignControllerMode(value: any) {
      const raw = value || {}
      this.controllerMode = {
        ...emptyControllerMode(),
        ...raw,
        profile: 'full',
        enabled: true,
        monitor_only: false,
        can_control: true,
        can_enable: true,
        configured: 'full',
      }
      this.controllerModeLoaded = true
    },
    async loadControllerMode(force = false): Promise<boolean> {
      if (this.controllerModeLoaded && !force) return true
      if (pendingControllerMode) return pendingControllerMode
      pendingControllerMode = (async () => {
        const msg = await HttpUtils.get('api/controller-mode')
        if (msg.success && msg.obj) this.assignControllerMode(msg.obj)
        return msg.success
      })()
      try {
        return await pendingControllerMode
      } finally {
        pendingControllerMode = null
      }
    },
    async loadData(view: 'overview' | 'shell' | 'editor' = 'editor') {
      // An in-flight summary cannot satisfy a request for the editor's data.
      if (view === 'editor') {
        return pendingLoadData ??= this.fetchData(view).finally(() => { pendingLoadData = null })
      }
      if (view === 'overview') {
        return pendingOverview ??= this.fetchData(view).finally(() => { pendingOverview = null })
      }
      return this.fetchData(view)
    },
    async fetchData(view: 'overview' | 'shell' | 'editor') {
      const cursor = this.revision !== null ? { revision: this.revision, lu: this.lastLoad } : {}
      const start = performance.now()
      const msg = await HttpUtils.get('api/load', view === 'editor' ? cursor : {view})
      this.syncFailed = !msg.success || !msg.obj
      if (!msg.success || !msg.obj) return
      this.lastSync = Date.now()
      this.syncMs = Math.round(performance.now() - start)
      const data = msg.obj
      if (data.panelVersion) this.checkPanelVersion(data.panelVersion)
      this.inboundNewUser=data.inboundNewUser===true
      if (data.hostRequirements) this.hostRequirements = data.hostRequirements
      const lastCoreLog = data.lastLog || ''
      if (lastCoreLog && lastCoreLog !== this.lastCoreLog) {
        push.error({ title: i18n.global.t('error.core'), duration: 5000, message: lastCoreLog })
      }
      this.lastCoreLog = lastCoreLog
      if (data.overview) this.overview = data.overview
      // Older panels ignore "view" and return the full record.
      if (view !== 'editor' && !data.config) return
      this.lastEditorSync = this.lastSync
      if (data.lastUpdate) this.lastLoad = data.lastUpdate
      if (data.onlines) this.onlines = data.onlines
      if (data.config && (this.revision === null || data.revision >= this.revision)) this.setNewData(data)
    },
    // The panel and its UI are released together. A page older than the
    // panel is either cached by the browser, when the server already serves
    // the matching UI (reload once), or waits for the panel to install it.
    async checkPanelVersion(panelVersion: string) {
      const panel = String(panelVersion).replace(/^v/, '')
      const ui = __APP_VERSION__.replace(/^v/, '')
      if (panel === ui) {
        this.uiOutdated = null
        return
      }
      if (this.uiVersionChecked === panel) return
      this.uiVersionChecked = panel
      try {
        const response = await fetch(resolveFrontendUrl('version.json') + '?t=' + Date.now(), { cache: 'no-store' })
        const served = response.ok ? String((await response.json())?.version || '').replace(/^v/, '') : ''
        const reloadKey = 'ui-reloaded-for'
        if (served === panel && sessionStorage.getItem(reloadKey) !== panel) {
          sessionStorage.setItem(reloadKey, panel)
          window.location.reload()
          return
        }
      } catch {
        // version.json is missing on UIs installed before it existed.
      }
      this.uiOutdated = { ui, panel }
    },
    setNewData(data: any) {
      this.overview = null
      if (typeof data.revision === "number") this.revision = data.revision
      if (data.hostRequirements) this.hostRequirements = data.hostRequirements
      if (Object.hasOwn(data, 'subURI')) this.subURI = data.subURI ?? ''
      if (Object.hasOwn(data, 'enableTraffic')) this.enableTraffic = data.enableTraffic
      if (data.nodeCores) this.nodeCores = data.nodeCores
      if (data.settings) {
        for (const [key, value] of Object.entries(data.settings)) {
          if (key.startsWith('nodeCore.') && typeof value === 'string') this.nodeCores[key.slice('nodeCore.'.length)] = value
        }
      }
      if (data.config) this.config = data.config
      if (data.routing) this.routing = data.routing
      if (Object.hasOwn(data, 'clients')) this.clients = data.clients ?? []
      if (Object.hasOwn(data, 'inbounds')) this.inbounds = data.inbounds ?? []
      if (Object.hasOwn(data, 'outbounds')) this.outbounds = data.outbounds ?? []
      if (Object.hasOwn(data, 'services')) this.services = data.services ?? []
      if (Object.hasOwn(data, 'endpoints')) this.endpoints = data.endpoints ?? []
      if (Object.hasOwn(data, 'tls')) this.tlsConfigs = data.tls ?? []
    },
    async loadInbounds(ids: number[]): Promise<Inbound[]> {
      const options = ids.length > 0 ? {id: ids.join(",")} : {}
      const msg = await HttpUtils.get('api/inbounds', options)
      if(msg.success) {
        return msg.obj.inbounds
      }
      return <Inbound[]>[]
    },
    async loadClients(id: number): Promise<Client> {
      const options = id > 0 ? {id: id} : {}
      const msg = await HttpUtils.get('api/clients', options)
      if(msg.success) {
        return <Client>msg.obj.clients[0]??{}
      }
      return <Client>{}
    },
    async refreshClientLinks(target: number | 'all'): Promise<boolean> {
      if (target !== 'all' && (!Number.isSafeInteger(target) || target <= 0)) return false
      const msg = await HttpUtils.post('api/clients/refresh-links', target === 'all' ? {} : {id: target},
        {headers: {'Content-Type': 'application/json'}})
      if (!msg.success) return false
      const {updated, skipped = []} = msg.obj
      if (skipped.length) {
        push.warning({message: i18n.global.t('client.refreshLinksPartial', {
          n: updated, ids: skipped.slice(0, 10).join(', ') + (skipped.length > 10 ? '…' : ''),
        })})
      } else {
        push.success({message: updated ? i18n.global.t('client.refreshLinksDone', { n: updated })
          : i18n.global.t('client.refreshLinksUpToDate')})
      }
      return true
    },
    async save (object: string, action: string, data: any, initUsers?: number[] | 'auto', draftRevision?: number | null): Promise<boolean> {
      const expected = draftRevision === undefined ? this.revision : draftRevision
      this.lastSaveConflict = false
      let postData = {
        expected_revision: expected,
        object: object,
        action: action,
        data: JSON.stringify(data),
        initUsers: initUsers==='auto' ? initUsers : initUsers?.join(',')
      }
      const msg = await HttpUtils.post('api/save', postData)
      this.lastSaveConflict = Boolean(msg.obj?.conflict)
      if (msg.obj?.conflict) {
        if (pendingLoadData) await pendingLoadData
        if (this.revision !== msg.obj.revision) await this.loadData()
      }
      if (msg.success) {
        const warning = msg.obj?.apply_error || msg.obj?.refresh_error
        if (warning) {
          this.saveWarning = i18n.global.t(msg.obj.apply_error ? 'review.applyFailed' : 'review.refreshFailed') + ' · ' + warning
          push.warning({ message: this.saveWarning })
        } else {
          this.saveWarning = ""
          const objectName = ['tls', 'config', 'settings'].includes(object) ? object : object.substring(0, object.length - 1)
          push.success({
            title: i18n.global.t('success'),
            duration: 5000,
            message: object === 'settings' ? i18n.global.t('review.settingsSaved')
              : i18n.global.t('actions.' + action) + " " + i18n.global.t(object === 'xrayRoutes' ? 'pages.rules' : 'objects.' + objectName)
          })
        }
        if (!msg.obj?.refresh_error && this.revision === expected) this.setNewData(msg.obj)
        else {
          if (pendingLoadData) await pendingLoadData
          await this.loadData()
        }
      }
      return msg.success
    },
    // Check duplicate client name
    checkClientName (id: number, newName: string): boolean {
      const oldName = id > 0 ? this.clients.findLast((i: any) => i.id == id)?.name : null
      if (newName != oldName && this.clients.findIndex((c: any) => c.name == newName) != -1) {
        push.error({
          message: i18n.global.t('error.dplData') + ": " + i18n.global.t('client.name')
        })
        return true
      }
      return false
    },
    // Check bulk client names
    checkBulkClientNames (names: string[]): boolean {
      const newNames = new Set(names)
      const oldNames = new Set(this.clients.map((c: any) => c.name))
      const allNames = new Set([...oldNames, ...newNames])
      if (newNames.size != names.length || oldNames.size + newNames.size != allNames.size) {
        push.error({
          message: i18n.global.t('error.dplData') + ": " + i18n.global.t('client.name')
        })
        return true
      }
      return false
    },
    // check duplicate tag
    checkTag (object: string, id: number, tag: string): boolean {
      let objects = <any[]>[]
      switch (object) {
        case 'inbound':
          objects = this.inbounds
          break
        case 'outbound':
          objects = this.outbounds
          break
        case 'service':
          objects = this.services
          break
        case 'endpoint':
          objects = this.endpoints
          break
        default:
          return false
      }
      const oldObject = id > 0 ? objects.findLast((i: any) => i.id == id) : null
      const shared = object === 'outbound' ? this.endpoints : object === 'endpoint' ? this.outbounds : []
      if (tag != oldObject?.tag && (objects.some(i => i.tag === tag) || shared.some(i => i.tag === tag))) {
        push.error({
          message: i18n.global.t('error.dplData') + ": " + i18n.global.t('objects.tag')
        })
        return true
      }
      return false
    },
  }
})

export default Data
