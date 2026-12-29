<template>
  <v-card subtitle="DERP">
    <div class="derp-options">
      <v-switch v-model="optionVerifyCE" color="primary" :label="$t('types.derp.verifyClientEndpoint')" hide-details />
      <v-switch v-model="optionVerifyCU" color="primary" :label="$t('types.derp.verifyClientUrl')" hide-details />
      <v-switch v-model="optionHome" color="primary" :label="$t('pages.home')" hide-details />
      <v-switch v-model="optionMesh" color="primary" :label="$t('types.derp.meshWith')" hide-details />
      <v-switch v-model="optionStun" color="primary" :label="$t('types.derp.stun')" hide-details />
    </div>
    <v-row v-if="optionHome">
      <v-col cols="12" sm="8">
        <v-text-field
        :label="$t('pages.home')"
        hide-details
        placeholder="blank | http[s]://example.com:port/path"
        v-model="data.home">
        </v-text-field>
      </v-col>
    </v-row>
    <v-row v-if="optionVerifyCE">
      <v-col cols="12" sm="8">
        <v-select
        :label="$t('types.derp.verifyClientEndpoint')"
        hide-details
        :items="tsTags"
        multiple
        v-model="data.verify_client_endpoint">
        </v-select>
      </v-col>
    </v-row>
    <template v-if="optionVerifyCU">
      <v-card-title>
        <v-row>
          <v-col>{{ $t('types.derp.verifyClientUrl') }}</v-col>
          <v-col cols="auto" align-self="center" justify-self="center">
            <v-chip color="primary" density="compact" variant="elevated" @click="data.verify_client_url.push({url: ''})"><v-icon icon="mdi-plus" /></v-chip>
          </v-col>
        </v-row>
      </v-card-title>
      <v-card v-for="clientUrl, index in data.verify_client_url" :key="index" class="border" style="padding: 8px;" rounded="xl">
        <v-row>
          <v-col cols="auto" align-self="center" justify-self="center">
            <v-icon @click="data.verify_client_url.splice(index, 1)" color="error" icon="mdi-delete" />
          </v-col>
          <v-col cols="11">
            <v-text-field
            :label="$t('types.derp.verifyClientUrl')"
            hide-details
            v-model="clientUrl.url">
            </v-text-field>
            <Dial :dial="clientUrl" />     
          </v-col>
        </v-row>
      </v-card>
    </template>
    <template v-if="optionMesh">
      <v-card-title>
        <v-row>
          <v-col>{{ $t('types.derp.meshWith') }}</v-col>
          <v-col cols="auto" align-self="center" justify-self="center">
            <v-chip color="primary" density="compact" variant="elevated" @click="data.mesh_with.push({tls: {}})"><v-icon icon="mdi-plus" /></v-chip>
          </v-col>
        </v-row>
      </v-card-title>
      <v-card v-for="mesh, index in data.mesh_with" :key="index" class="border" style="padding: 8px;" rounded="xl">
        <v-row>
          <v-col cols="auto" align-self="center" justify-self="center">
            <v-icon @click="data.mesh_with.splice(index, 1)" color="error" icon="mdi-delete" />
          </v-col>
          <v-col cols="11">
            <v-row>
              <v-col cols="12" sm="6" md="4">
                <v-text-field
                :label="$t('out.addr')"
                hide-details
                v-model="mesh.server">
                </v-text-field>
              </v-col>
              <v-col cols="12" sm="6" md="4">
                <v-text-field
                :label="$t('out.port')"
                hide-details
                type="number"
                v-model.number="mesh.server_port">
                </v-text-field>
              </v-col>
              <v-col cols="12" sm="6" md="4">
                <v-text-field
                :label="$t('transport.host')"
                hide-details
                v-model="mesh.host">
                </v-text-field>
              </v-col>
            </v-row>
            <Dial :dial="mesh" />     
            <OutTLS :outbound="mesh" />
          </v-col>
        </v-row>
      </v-card>
      <v-row>
        <v-col cols="auto">
          <FileSource v-model="usePskText" :data="data" field="mesh_psk" path-field="mesh_psk_file"/>
        </v-col>
      </v-row>
      <v-row v-if="usePskText === 0">
        <v-col cols="12">
          <v-text-field
            :label="$t('types.derp.meshPskFile')"
            hide-details
            v-model="data.mesh_psk_file">
          </v-text-field>
        </v-col>
      </v-row>
      <v-row v-else>
        <v-col cols="12">
          <v-text-field
            :label="$t('types.derp.meshPsk')"
            hide-details
            type="password" autocomplete="new-password" v-model="data.mesh_psk">
          </v-text-field>
        </v-col>
      </v-row>
    </template>
    <template v-if="optionStun">
      <v-card :title="$t('types.derp.stun')" class="border" style="padding: 8px;" rounded="xl">
        <v-text-field v-if="typeof data.stun!=='object'" v-model.number="data.stun" type="number" min="1" max="65535" :label="$t('in.port')" hide-details/>
        <Listen v-else v-model="data.stun" stun :in-tags="inTags" @valid="$emit('valid',$event)"/>
      </v-card>
    </template>
  </v-card>
</template>

<script lang="ts">
import FileSource from '../FileSource.vue'
import Dial from '@/components/Dial.vue'
import OutTLS from '../tls/OutTLS.vue'
import Listen from '../Listen.vue'
export default {
  props: ['data', 'tsTags', 'inTags'],
  emits: ['valid'],
  data() {
    return {
      usePskText: this.$props.data.mesh_psk_file != null ? 0 : 1,
    }
  },
  computed: {
    optionVerifyCE: {
      get() { return this.$props.data.verify_client_endpoint != undefined },
      set(v: boolean) { this.$props.data.verify_client_endpoint = v ? [] : undefined }
    },
    optionVerifyCU: {
      get() { return this.$props.data.verify_client_url != undefined },
      set(v: boolean) { this.$props.data.verify_client_url = v ? [{ url: '' }] : undefined }
    },
    optionHome: {
      get() { return this.$props.data.home != undefined },
      set(v: boolean) { this.$props.data.home = v ? '' : undefined }
    },
    optionMesh: {
      get() { return this.$props.data.mesh_with != undefined },
      set(v: boolean) {
        if (v) {
          this.usePskText=1
          this.$props.data.mesh_with = [{tls: {}}]
          delete this.$props.data.mesh_psk_file
          this.$props.data.mesh_psk = ''
        } else {
          delete this.$props.data.mesh_with
          delete this.$props.data.mesh_psk_file
          delete this.$props.data.mesh_psk
        }
      }
    },
    optionStun: {
      get() { return this.data.stun!=null && this.data.stun.enabled!==false },
      set(v:boolean) {
        if(v && !this.data.stun)this.data.stun={enabled:true}
        else if(typeof this.data.stun==='object')this.data.stun.enabled=v
        else this.data.stun=v?{enabled:true}:{enabled:false,listen_port:this.data.stun}
        this.$emit('valid',true)
      }
    }
  },
  components: { Dial, Listen, OutTLS, FileSource },
}
</script>
<style scoped>
.derp-options{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,220px),1fr));gap:4px 12px}
</style>
