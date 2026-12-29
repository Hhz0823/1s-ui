<template>
  <v-card subtitle="Warp">
    <template v-if="data.id>0 && data.ext">
      <table dir="ltr" width="100%">
        <tbody>
          <tr>
            <td>Device ID</td>
            <td>{{ data.ext.device_id }}</td>
          </tr>
          <tr>
            <td>{{ $t('networkCenter.reveal') }}</td>
            <td><details>
              <summary>Access Token / {{ $t('types.wg.privKey') }}</summary>
              <div>{{ data.ext.access_token }}</div>
              <div>{{ data.private_key }}</div>
            </details></td>
          </tr>
          <tr>
            <td>{{ $t('types.wg.localIp') }}</td>
            <td>{{ data.address.join(',') }}</td>
          </tr>
          <tr>
            <td colspan="2">
              <v-text-field
                v-model="data.ext.license_key"
                label="License Key" type="password" autocomplete="new-password"
                hide-details>
              </v-text-field>
            </td>
          </tr>
        </tbody>
      </table>
      <v-card v-if="data.peers?.[0]" :subtitle="$t('types.wg.peer')">
        <v-row>
          <v-col cols="12" md="8">
            <v-text-field
              :label="$t('out.warpCustomEndpoint')"
              placeholder="engage.cloudflareclient.com:2408"
              hide-details
              v-model="customEndpoint">
            </v-text-field>
          </v-col>
          <v-col cols="12" md="4">
            <v-btn block variant="tonal" color="primary" @click="applyCustomEndpoint">
              {{ $t('actions.set') }}
            </v-btn>
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field
              :label="$t('out.addr')"
              hide-details
              v-model="data.peers[0].address">
            </v-text-field>
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field
              :label="$t('out.port')"
              hide-details
              type="number"
              min=1
              v-model.number="data.peers[0].port">
            </v-text-field>
          </v-col>
        </v-row>
        <table dir="ltr" width="100%">
          <tbody>
            <tr>
              <td>{{ $t('types.wg.pubKey') }}</td>
              <td>{{ data.peers[0].public_key }}</td>
            </tr>
            <tr>
              <td>{{ $t('types.wg.allowedIp') }}</td>
              <td>{{ data.peers[0].allowed_ips?.join(',') }}</td>
            </tr>
            <tr>
              <td>Reserved</td>
              <td>[{{ data.peers[0].reserved?.join(',') }}]</td>
            </tr>
          </tbody>
        </table>
      </v-card>
    </template>
    <v-row>
      <v-col cols="12" sm="6" md="4">
        <v-switch v-model="data.system" color="primary" :label="$t('types.wg.sysIf')" hide-details></v-switch>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="data.system">
        <v-text-field
          :label="$t('types.wg.ifName')"
          hide-details
          v-model="ifName">
        </v-text-field>
      </v-col>
    </v-row>
  </v-card>
</template>

<script lang="ts">

export default {
  props: ['data'],
  methods: {
    ensureExt() {
      if (!this.$props.data.ext) {
        this.$props.data.ext = {}
      }
    },
    parseEndpoint(value:string) {
      const input = value.trim()
      if (!input) return null
      if (input.startsWith('[')) {
        const match = input.match(/^\[([^\]]+)\](?::(\d+))?$/)
        if (!match) return null
        return { host: match[1], port: match[2] ? Number(match[2]) : 2408 }
      }
      const lastColon = input.lastIndexOf(':')
      if (lastColon > 0 && input.indexOf(':') === lastColon) {
        const port = Number(input.slice(lastColon + 1))
        return { host: input.slice(0, lastColon), port: Number.isFinite(port) && port > 0 ? port : 2408 }
      }
      return { host: input, port: 2408 }
    },
    applyCustomEndpoint() {
      const parsed = this.parseEndpoint(this.customEndpoint)
      if (!parsed || !this.$props.data.peers?.[0]) return
      this.$props.data.peers[0].address = parsed.host
      this.$props.data.peers[0].port = parsed.port
    },
  },
  computed: {
    customEndpoint: {
      get() {
        this.ensureExt()
        if (this.$props.data.ext.custom_endpoint) {
          return this.$props.data.ext.custom_endpoint
        }
        const peer = this.$props.data.peers?.[0]
        if (!peer?.address) return ''
        return `${peer.address}${peer.port ? ':' + peer.port : ''}`
      },
      set(v:string) {
        this.ensureExt()
        const value = v.trim()
        if (value.length > 0) {
          this.$props.data.ext.custom_endpoint = value
        } else {
          delete this.$props.data.ext.custom_endpoint
        }
      }
    },
    ifName: {
      get() { return this.$props.data.name?? '' },
      set(v:string) { this.$props.data.name = v.length > 0 ? v : undefined }
    },
  }
}
</script>

<style scoped>
table{table-layout:fixed;overflow-wrap:anywhere}
summary{cursor:pointer;color:var(--ui-link)}
</style>
