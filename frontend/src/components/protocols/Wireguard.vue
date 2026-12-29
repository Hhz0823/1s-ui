<template>
  <template v-if="detailsOnly">
    <div v-for="(peer,index) in data.peers" :key="index" class="mb-3">
      <p class="text-body-small mb-2">{{ $t('types.wg.peer') }} #{{ Number(index)+1 }}</p>
      <v-row dense>
        <v-col cols="12" sm="6">
          <v-text-field v-model.number="peer[endpoint?'persistent_keepalive_interval':field(peer,'keep_alive','keepAlive')]" :label="$t('wireguard.keepAlive')" type="number" min="0" max="4294967295" hide-details />
        </v-col>
        <v-col cols="12" sm="6">
          <v-text-field type="password" autocomplete="new-password" v-model="peer[field(peer,'pre_shared_key','preSharedKey')]" :label="$t('wireguard.preSharedKey')" hide-details dir="ltr" />
        </v-col>
      </v-row>
    </div>
  </template>
  <v-card v-else subtitle="WireGuard">
    <v-row>
      <v-col cols="12">
        <v-text-field
          :type="reveal?'text':'password'" autocomplete="new-password" v-model="data[keyName]"
          :label="$t(endpoint?'types.wg.privKey':'wireguard.secretKey')"
          @update:model-value="clearStaleKey"
          hide-details
          dir="ltr"
        >
          <template #append-inner>
            <v-btn :icon="reveal?'mdi-eye-off':'mdi-eye'" size="small" variant="text" :aria-label="$t('networkCenter.reveal')" @click="reveal=!reveal" />
            <v-btn icon="mdi-refresh" :aria-label="$t('actions.generate')" size="small" variant="text" @click="endpoint?$emit('newWgKey'):genKey()" :title="$t('actions.generate')" />
          </template>
        </v-text-field>
      </v-col>
      <template v-if="endpoint">
        <v-col cols="12" sm="8">
          <v-combobox v-model="data.address" :label="$t('types.wg.localIp')" multiple chips closable-chips hide-details dir="ltr" />
        </v-col>
        <v-col cols="12" sm="4">
          <v-text-field v-model.number="data.listen_port" :label="$t('in.port')" type="number" min="0" max="65535" hide-details />
        </v-col>
      </template>
    </v-row>

    <v-card-subtitle class="mt-2 px-0">
      {{ $t('wireguard.peers') }}
      <v-chip color="primary" density="compact" variant="elevated" class="ms-2" :aria-label="$t('actions.add')" @click="endpoint?$emit('addPeer'):addPeer()">
        <v-icon icon="mdi-plus" />
      </v-chip>
    </v-card-subtitle>

    <v-card v-for="(peer, index) in data.peers" :key="index" variant="outlined" class="mb-3 pa-3">
      <div class="d-flex justify-space-between align-center mb-2">
        <span>{{ $t('types.wg.peer') }} #{{ Number(index) + 1 }}</span>
        <v-btn icon="mdi-delete" :aria-label="$t('actions.del')" size="small" color="error" variant="text" :disabled="!endpoint && data.peers.length <= 1" @click="endpoint?$emit('delPeer',index):data.peers.splice(index,1)" />
      </div>
      <v-row>
        <v-col cols="12">
          <v-text-field v-model="peer[field(peer,'public_key','publicKey')]" :label="$t('wireguard.publicKey')" hide-details dir="ltr" />
        </v-col>
        <v-col cols="12" sm="6">
          <v-combobox
            v-model="peer[field(peer,'allowed_ips','allowedIPs')]"
            :label="$t('wireguard.allowedIPs')"
            multiple
            chips
            closable-chips
            hide-details
            dir="ltr"
          />
          <small v-if="!endpoint && !(peer.allowed_ips ?? peer.allowedIPs)?.length" class="text-warning">{{ $t('networkCenter.wgNoRange') }}</small>
        </v-col>
        <template v-if="endpoint">
          <v-col cols="12" sm="4">
            <v-text-field v-model="peer.address" :label="$t('out.addr')" hide-details dir="ltr" />
          </v-col>
          <v-col cols="12" sm="2">
            <v-text-field v-model.number="peer.port" :label="$t('out.port')" type="number" min="0" max="65535" hide-details />
          </v-col>
        </template>
        <v-col v-else cols="12" sm="6">
          <v-text-field v-model="peer.endpoint" :label="$t('wireguard.endpoint')" placeholder="host:port" hide-details dir="ltr" />
        </v-col>
      </v-row>
    </v-card>
  </v-card>
</template>

<script lang="ts">
import HttpUtils from '@/plugins/httputil'

export default {
  props: {data:{type:Object,required:true},endpoint:Boolean,native:Boolean,detailsOnly:Boolean},
  emits: ['addPeer','delPeer','newWgKey'],
  computed:{
    keyName():string{return this.endpoint?'private_key':this.field(this.data,'secret_key','secretKey')},
  },
  data:()=>({reveal:false}),
  methods: {
    clearStaleKey() {
      if(this.endpoint && this.data.ext)delete this.data.ext.public_key
    },
    field(obj:Record<string,unknown>, key:string, alias:string) {
      if(this.native)return alias
      return obj[key]==null && obj[alias]!=null ? alias : key
    },
    addPeer() {
      if (!this.$props.data.peers) this.$props.data.peers = []
      this.$props.data.peers.push(this.native ? {publicKey:'',endpoint:''} : { public_key: '', allowed_ips: ['0.0.0.0/0', '::/0'] })
    },
    async genKey() {
      try {
        const msg = await HttpUtils.get('api/keypairs', { k: 'wireguard' })
        if (msg.success && msg.obj?.length) {
          // Server returns: PrivateKey: xxx / PublicKey: yyy
          for (const line of msg.obj) {
            const text = String(line || '').trim()
            if (text.startsWith('PrivateKey:')) {
              this.data[this.keyName] = text.replace(/^PrivateKey:\s*/i, '').trim()
              break
            }
          }
        }
      } catch (e) {
        console.error(e)
      }
    },
  },
}
</script>
