<template>
  <v-dialog transition="dialog-bottom-transition" width="min(760px, calc(100vw - 24px))" scrollable>
    <v-card class="dns-editor rounded-lg">
      <v-card-title>
        {{ $t('actions.' + title) + " " + $t('objects.dnsserver') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-card-text>
        <div class="dns-basics">
          <v-select :model-value="dnsServer.type" :items="dnsTypes" :label="$t('type')" hide-details @update:model-value="changeType" />
          <v-text-field v-model="dnsServer.tag" :label="$t('objects.tag')" hide-details />
          <template v-if="HasServer.includes(dnsServer.type)">
            <v-text-field v-model.trim="dnsServer.server" :label="$t('in.addr')" dir="ltr" hide-details />
            <v-text-field :model-value="dnsServer.server_port" type="number" min="1" max="65535" :label="$t('in.port')" dir="ltr"
              :placeholder="String(defaultPort)" persistent-placeholder hide-details
              @update:model-value="dnsServer.server_port=$event==null || $event==='' ? undefined : Number($event)" />
            <v-text-field v-if="hasTls && !dnsServer.tls.disable_sni" :model-value="dnsServer.tls.server_name"
              label="SNI" :placeholder="dnsServer.server" dir="ltr" hide-details @update:model-value="dnsServer.tls.server_name=$event?.trim()||undefined" />
          </template>
        </div>
        <p v-if="hasTls && dnsServer.tls.insecure" class="text-warning text-body-small" role="status">{{ $t('networkCenter.tlsUnchecked') }}</p>
        <template v-if="dnsServer.type == 'hosts'">
          <v-row>
            <v-col cols="12" sm="6">
              <v-text-field v-model="hostsPath" :label="$t('transport.path') + $t('commaSeparated')" hide-details />
            </v-col>
          </v-row>
          <v-card>
            <v-card-subtitle>Predefined
              <v-chip color="primary" density="compact" variant="elevated" @click="addHostsPredefined"><v-icon icon="mdi-plus" /></v-chip>
            </v-card-subtitle>
            <v-row v-for="(pd, index) in hostsPredefined">
              <v-col cols="12" sm="6" md="4">
                <v-text-field v-model="pd.name" :label="$t('setting.domain')" @input="update_pds_key(index,$event.target.value)" hide-details></v-text-field>
              </v-col>
              <v-col cols="12" sm="6">
                <v-text-field
                  v-model="pd.value"
                  :label="$t('types.tun.addr') + $t('commaSeparated')"
                  @input="update_pds_value(index,$event.target.value)"
                  hide-details>
                  <template v-slot:append>
                    <v-icon @click="delHostsPredefined(index)" color="error" icon="mdi-delete" />
                  </template>
                </v-text-field>
              </v-col>
            </v-row>
          </v-card>
        </template>
        <v-row v-if="dnsServer.type == 'dhcp'">
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="dnsServer.interface" :label="$t('types.tun.ifName')" hide-details />
          </v-col>
        </v-row>
        <v-row v-if="dnsServer.type == 'fakeip'">
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="dnsServer.inet4_range" :label="$t('dns.rule.inet4Range')" hide-details />
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model="dnsServer.inet6_range" :label="$t('dns.rule.inet6Range')" hide-details />
          </v-col>
        </v-row>
        <v-row v-if="dnsServer.type == 'tailscale' || dnsServer.type == 'resolved'">
          <v-col cols="12" sm="6" md="4" v-if="dnsServer.type == 'tailscale'">
            <v-select v-model="dnsServer.endpoint" :label="$t('objects.endpoint')" :items="tsTags" hide-details />
          </v-col>
          <v-col cols="12" sm="6" md="4" v-if="dnsServer.type == 'resolved'">
            <v-select v-model="dnsServer.service" :label="$t('objects.service')" :items="rslvdTags" hide-details />
          </v-col>
        </v-row>
        <AdvancedOptions v-if="hasDial || linked" :hint="moreHint" :invalid="!!advancedIssue">
          <div :key="dnsServer.type" class="dns-options">
            <v-switch v-if="linked" v-model="dnsServer.accept_default_resolvers" :label="$t('dns.rule.acceptDefault')" color="primary" hide-details />
            <v-switch v-if="dnsServer.type==='local'" v-model="dnsServer.prefer_go" color="primary" :label="$t('dns.local.preferGo')" hide-details />
            <v-text-field v-if="hasHeaders" :model-value="dnsServer.path" :label="$t('transport.path')" placeholder="/dns-query" persistent-placeholder dir="ltr"
              @update:model-value="dnsServer.path=$event||undefined" hide-details />
            <oTlsVue v-if="hasTls" :outbound="dnsServer" details-only />
            <Headers v-if="hasHeaders" :data="dnsServer" />
            <DialVue v-if="hasDial" :dial="dnsServer" />
          </div>
        </AdvancedOptions>
      </v-card-text>
      <v-divider />
      <v-card-actions class="flex-wrap">
        <span v-if="issue" role="status" class="text-warning text-body-small">{{ $t('networkCenter.'+issue) }}</span>
        <v-spacer />
        <v-btn color="primary" variant="outlined" @click="close">{{ $t('actions.close') }}</v-btn>
        <v-btn color="primary" variant="tonal" :disabled="!!issue" @click="save">{{ $t(index===-1?'flow.addDraft':'flow.updateDraft') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import DialVue from '@/components/Dial.vue'
import oTlsVue from '@/components/tls/OutTLS.vue'
import Headers from '@/components/Headers.vue'
import RandomUtil from '@/plugins/randomUtil'
import { DnsTypes, createDnsServer, dnsUsesTls, type DnsServer } from '@/types/dns'
export default {
  props: ['data', 'index', 'tsTags', 'rslvdTags'],
  emits: ['close', 'save'],
  data() {
    return {
      title: "add",
      dnsServer: createDnsServer("local",{tag: "dns-" + RandomUtil.randomSeq(3)}),
      dnsTypes: Object.keys(DnsTypes).map((key,index) => ({title: key, value: Object.values(DnsTypes)[index]})),
      HasServer: [DnsTypes.TCP, DnsTypes.UDP, DnsTypes.TLS, DnsTypes.QUIC, DnsTypes.HTTPS, DnsTypes.HTTP3],
      drafts: new Map<string,DnsServer>(),
      WithoutDial: [DnsTypes.Hosts, DnsTypes.Tailscale, DnsTypes.FakeIP, DnsTypes.Resolved],
    }
  },
  methods: {
    changeType(type:string) {
      const prev=this.dnsServer
      if(type===prev.type)return
      this.drafts.set(prev.type,prev)
      this.dnsServer=this.drafts.get(type) ?? createDnsServer(type)
      this.dnsServer.tag=prev.tag
    },
    close() {
      this.$emit('close')
    },
    save() {
      if(this.issue)return
      const data={...this.dnsServer}
      if(this.hasTls && !Object.values(data.tls).some(v=>v!=null))delete data.tls
      this.$emit('save',data)
    },
    addHostsPredefined() {
      const newPredefined = { name:'localhost', value: '127.0.0.1,::1' }
      this.hostsPredefined = [...this.hostsPredefined, newPredefined]
    },
    delHostsPredefined(i:number) {
      let pds = this.hostsPredefined
      pds.splice(i,1)
      this.hostsPredefined = pds
    },
    update_pds_key(i:number,k:string) {
      let pds = this.hostsPredefined
      pds[i].name = k
      this.hostsPredefined = pds
    },
    update_pds_value(i:number,v:string) {
      let pds = this.hostsPredefined
      pds[i].value = v
      this.hostsPredefined = pds
    },
  },
  computed:{
    hasTls():boolean{return dnsUsesTls(this.dnsServer.type)},
    hasHeaders():boolean{return [DnsTypes.HTTPS,DnsTypes.HTTP3].includes(this.dnsServer.type)},
    linked():boolean{return [DnsTypes.Tailscale,DnsTypes.Resolved].includes(this.dnsServer.type)},
    hasDial():boolean{return !this.WithoutDial.includes(this.dnsServer.type)},
    defaultPort():number{return createDnsServer(this.dnsServer.type).server_port},
    moreHint():string{
      if(this.linked)return this.$t('dns.rule.acceptDefault')
      if(this.hasHeaders)return this.$t('networkCenter.dnsDial')
      return (this.hasTls?'TLS · ':'')+this.$t('dial.options')
    },
    advancedIssue():string{
      const s=this.dnsServer
      if(this.hasHeaders && s.path && !s.path.startsWith('/'))return 'invalidPath'
      if(this.hasTls && Number(s.tls.min_version)>Number(s.tls.max_version))return 'tlsVersionOrder'
      return ''
    },
    issue():string{
      const s=this.dnsServer
      if(this.HasServer.includes(s.type)){
        if(!s.server?.trim?.())return 'needHost'
        if(/[\s/]/.test(s.server))return 'dnsAddress'
        if(s.server_port!=null && s.server_port!==0 && (!Number.isInteger(s.server_port)||s.server_port<1||s.server_port>65535))return 'checkPort'
      }
      return this.advancedIssue
    },
    hostsPath: {
      get() { return Array.isArray(this.dnsServer.path)?this.dnsServer.path.join(', '):this.dnsServer.path },
      set(v: string) {
        this.dnsServer.path = v.length > 0 ? v.split(',').map((item: string) => item.trim()) : undefined
      }
    },
    hostsPredefined: {
      get() :any[] {
        let pds :any[] = []
        const h = this.dnsServer.predefined
        if (h) {
          Object.keys(h).forEach(key => {
            if (Array.isArray(h[key])){
              pds.push({ name: key, value: h[key].join(',') })
            } else {
              pds.push({ name: key, value: h[key] })
            }
          })
        }
        return pds
       },
      set(v: any[]) {
        if (v.length>0) {
          let pds:any = {}
          v.forEach((pd:any) => {
            pds[pd.name] = pd.value.split(',').map((item: string) => item.trim())
          })
          this.dnsServer.predefined = pds
        } else {
          this.dnsServer.predefined = undefined
        }
      }
    },
  },
  created() {
    if(this.index!==-1){
      this.dnsServer=JSON.parse(this.data)
      this.title='edit'
      if(this.hasTls)this.dnsServer.tls??={}
    }
  },
  components: { AdvancedOptions, DialVue, oTlsVue, Headers }
}
</script>
<style scoped>
.dns-basics,.dns-options{display:grid;gap:12px;grid-template-columns:repeat(2,minmax(0,1fr))}
.dns-basics{margin-bottom:12px}
.dns-options{grid-template-columns:minmax(0,1fr)}
.dns-options>:deep(.v-card){padding:12px}
.dns-editor>.v-card-actions{padding:12px 16px}
.dns-editor [role=status]{flex:1 0 155px}
@media(max-width:530px){.dns-basics{grid-template-columns:minmax(0,1fr)}}
</style>
