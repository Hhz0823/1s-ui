<template>
  <v-card subtitle="SSH">
    <v-switch v-model="optionKey" color="primary" label="SSH Key" hide-details />
    <template v-if="optionKey">
        <v-row>
          <v-col cols="auto">
            <FileSource v-model="usePath" :data="data" field="private_key" />
          </v-col>
        </v-row>
        <v-row v-if="usePath == 0">
          <v-col cols="12" sm="6">
            <v-text-field
              :label="$t('tls.keyPath')"
              hide-details
              v-model="data.private_key_path">
            </v-text-field>
          </v-col>
        </v-row>
        <v-row v-else>
          <v-col cols="12" sm="6">
            <v-textarea
              :label="$t('tls.key')"
              hide-details
              v-model="data.private_key">
            </v-textarea>
          </v-col>
        </v-row>
        <v-row>
          <v-col cols="12" sm="6">
            <v-text-field
              :label="$t('types.ssh.passphrase')"
              hide-details
              type="password" autocomplete="new-password" v-model="data.private_key_passphrase">
            </v-text-field>
          </v-col>
        </v-row>
      </template>
    <v-row v-if="optionHostKey">
      <v-col cols="12" sm="6">
        <v-textarea
          :label="$t('types.ssh.hostKey')"
          hide-details
          v-model="host_key">
        </v-textarea>
      </v-col>
    </v-row>
    <v-row>
      <v-col cols="12" sm="6" md="4" v-if="data.host_key_algorithms != undefined">
        <v-text-field v-model="algorithms" :label="$t('types.ssh.algorithm') + ' ' + $t('commaSeparated')" hide-details></v-text-field>
      </v-col>
      <v-col cols="12" sm="6" md="4" v-if="data.client_version != undefined">
        <v-text-field v-model="data.client_version" :label="$t('types.ssh.clientVer')" hide-details></v-text-field>
      </v-col>
    </v-row>
    <v-card-actions>
      <v-spacer></v-spacer>
      <v-menu v-model="menu" :close-on-content-click="false" location="start">
          <template v-slot:activator="{ props }">
            <v-btn v-bind="props" hide-details variant="tonal">{{ $t('types.ssh.options') }}</v-btn>
          </template>
          <v-card>
            <v-list>
              <v-list-item>
                <v-switch v-model="optionHostKey" color="primary" :label="$t('types.ssh.hostKey')" hide-details></v-switch>
              </v-list-item>
              <v-list-item>
                <v-switch v-model="optionAlgorithms" color="primary" :label="$t('types.ssh.algorithm')" hide-details></v-switch>
              </v-list-item>
              <v-list-item>
                <v-switch v-model="optionVer" color="primary" :label="$t('types.ssh.clientVer')" hide-details></v-switch>
              </v-list-item>
            </v-list>
          </v-card>
        </v-menu>
    </v-card-actions>
  </v-card>
</template>

<script lang="ts">
import FileSource from '@/components/FileSource.vue'

export default {
  components:{ FileSource },
  props: ['data'],
  data() {
    return {
      menu: false,
      savedPassword:undefined as string|undefined,
      savedKey:{} as Record<string,unknown>,
      usePath: this.data.private_key != null ? 1 : 0,
    }
  },
  computed: {
    optionKey: {
      get(): boolean { return this.data.private_key != undefined || this.data.private_key_path != undefined },
      set(v:boolean) {
        if(v){
          this.savedPassword=this.data.password
          delete this.data.password
          Object.assign(this.data,this.savedKey)
          this.usePath=this.data.private_key!=null?1:0
          if(!this.usePath)this.data.private_key_path??=''
        }else{
          const {private_key_path,private_key,private_key_passphrase}=this.data
          this.savedKey={private_key_path,private_key,private_key_passphrase}
          delete this.data.private_key_path
          delete this.data.private_key
          delete this.data.private_key_passphrase
          this.data.password=this.savedPassword
        }
      }
    },
    optionHostKey: {
      get(): boolean { return this.data.host_key != undefined },
      set(v:boolean) { this.data.host_key = v ? [] : undefined }
    },
    optionAlgorithms: {
      get(): boolean { return this.data.host_key_algorithms != undefined },
      set(v:boolean) { this.data.host_key_algorithms = v ? [] : undefined }
    },
    optionVer: {
      get(): boolean { return this.data.client_version != undefined },
      set(v:boolean) { this.data.client_version = v ? 'SSH-2.0-OpenSSH_7.4p1' : undefined }
    },
    host_key: {
      get(): string { return this.$props.data.host_key ? this.$props.data.host_key.join('\n') : '' },
      set(v:string) { this.$props.data.host_key = v.split('\n') }
    },
    algorithms: {
      get() { return this.$props.data.host_key_algorithms ? this.$props.data.host_key_algorithms.join(',') : '' },
      set(v:string) { this.$props.data.host_key_algorithms = v.length > 0 ? v.split(',') : undefined }
    },
  },
}
</script>