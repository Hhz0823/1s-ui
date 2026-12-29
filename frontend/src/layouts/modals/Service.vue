<template>
  <v-dialog transition="dialog-bottom-transition" width="min(800px, calc(100vw - 24px))" scrollable>
    <v-card class="service-editor rounded-lg">
      <v-card-title>
        {{ $t('actions.' + title) + " " + $t('objects.service') }}
      </v-card-title>
      <v-divider></v-divider>
      <v-card-text>
        <v-row dense>
          <v-col cols="6">
            <v-select hide-details :label="$t('type')"
              :items="Object.entries(srvTypes).filter(([key,value]) => !['CCM','OCM'].includes(key) || value === srv.type).map(([title,value]) => ({title,value}))"
              :model-value="srv.type" @update:model-value="changeType"/>
          </v-col>
          <v-col cols="6">
            <v-text-field v-model="srv.tag" :label="$t('objects.tag')" hide-details></v-text-field>
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field v-model="srv.listen" :label="$t('in.addr')" dir="ltr" hide-details />
          </v-col>
          <v-col cols="12" sm="6">
            <v-text-field v-model.number="srv.listen_port" :label="$t('in.port')" type="number" min="1" max="65535" dir="ltr" hide-details />
          </v-col>
          <v-col v-if="srv.type===srvTypes.DERP" cols="12" sm="6">
            <v-text-field v-model="(srv as DERP).config_path" :label="$t('types.derp.configPath')" dir="ltr" hide-details/>
          </v-col>
          <v-col v-if="HasTls.includes(srv.type)" cols="12" sm="6">
            <v-select v-model="srv.tls_id" :label="$t('objects.tls')" hide-details
              :items="[{title:$t('none'),value:0},...(tlsConfigs||[]).map((t:any)=>({title:t.name,value:t.id}))]"/>
          </v-col>
        </v-row>
        <SSMapi v-if="srv.type == srvTypes.SSMAPI" :data="srv" :ssTags="ssTags" />
        <Ocm v-if="srv.type == srvTypes.OCM" :data="srv" />
        <Ccm v-if="srv.type == srvTypes.CCM" :data="srv" />
        <AdvancedOptions :hint="$t('listen.options')+(srv.type===srvTypes.DERP?' · '+$t('types.derp.options'):'')" :invalid="!listenValid||!stunValid||issue==='checkPort'">
          <Listen :key="srv.type" v-model="srv" :in-tags="inTags" @valid="listenValid=$event"/>
          <Derp v-if="srv.type===srvTypes.DERP" class="mt-3 pa-3" :data="srv" :inTags="inTags" :tsTags="tsTags" @valid="stunValid=$event" />
        </AdvancedOptions>
      </v-card-text>
      <v-divider/>
      <v-card-actions class="flex-wrap">
        <span v-if="issue" class="text-warning text-body-small" role="status">{{ $t('networkCenter.'+issue) }}</span>
        <v-spacer></v-spacer>
        <v-btn
          color="primary"
          variant="outlined"
          @click="closeModal"
        >
          {{ $t('actions.close') }}
        </v-btn>
        <v-btn
          color="primary"
          variant="tonal"
          :loading="loading" :disabled="!!issue"
          @click="saveChanges"
        >
          {{ $t('actions.save') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script lang="ts">
import { SrvTypes, createSrv, type Srv, type DERP } from '@/types/services'
import RandomUtil from '@/plugins/randomUtil'
import Listen from '@/components/Listen.vue'
import Derp from '@/components/services/Derp.vue'
import Ocm from '@/components/services/Ocm.vue'
import Ccm from '@/components/services/Ccm.vue'
import AdvancedOptions from '@/components/AdvancedOptions.vue'
import SSMapi from '@/components/services/SSMAPI.vue'
import Data from '@/store/modules/data'
export default {
  props: ['visible', 'data', 'id', 'inTags', 'tsTags', 'ssTags', 'tlsConfigs'],
  emits: ['close'],
  data() {
    return {
      draftRevision: null as number | null,
      srv: createSrv("derp",{ "tag": "" }),
      title: "add",
      drafts:new Map<string,Srv>(),
      listenValid:true,
      stunValid:true,
      generatedTag:'',
      loading: false,
      srvTypes: SrvTypes,
      HasTls: [SrvTypes.DERP, SrvTypes.SSMAPI, SrvTypes.OCM, SrvTypes.CCM],
    }
  },
  methods: {
    updateData(id: number) {
      if (id > 0) {
        const newData = JSON.parse(this.$props.data)
        this.srv = createSrv(newData.type, newData)
        this.title = "edit"
      }
      else {
        const port = RandomUtil.randomIntRange(10000, 60000)
        this.srv = createSrv("derp", {
          tag: "derp-" + RandomUtil.randomSeq(3),
          listen: '::',
          listen_port: port,
        })
        this.title = "add"
      }
      this.generatedTag=id?'':this.srv.tag
    },
    changeType(type:string) {
      const prev=this.srv
      if(type===prev.type)return
      this.drafts.set(prev.type,prev)
      let tag=prev.tag
      if(!this.id && tag===this.generatedTag)tag=this.generatedTag=type+'-'+RandomUtil.randomSeq(3)
      this.srv=this.drafts.get(type) ?? createSrv(type,{id:prev.id,listen:prev.listen,listen_port:prev.listen_port})
      this.srv.tag=tag
      this.listenValid=this.stunValid=true
    },
    closeModal() {
      this.$emit('close')
    },
    async saveChanges() {
      if (!this.$props.visible || this.loading || this.issue) return

      // check duplicate tag
      const isDuplicatedTag = Data().checkTag("service",this.srv.id, this.srv.tag)
      if (isDuplicatedTag) return

      // save data
      this.loading = true
      const success = await Data().save("services", this.$props.id == 0 ? "new" : "edit", this.srv, undefined, this.draftRevision)
      if (success) this.closeModal()
      this.loading = false
    },
  },
  computed:{
    issue():string{
      const s=this.srv
      const resolvedDefault=s.type===SrvTypes.Resolved && (s.listen_port==null || s.listen_port===0)
      if(!s.tag?.trim() || !resolvedDefault && (!Number.isInteger(s.listen_port) || s.listen_port<1 || s.listen_port>65535))return 'invalidListen'
      const stun=(s as DERP).stun
      const port=typeof stun==='object' ? (stun?.enabled===false?undefined:stun?.listen_port) : stun
      if(port!=null && (!Number.isInteger(port)||port<0||port>65535))return 'checkPort'
      return this.listenValid && this.stunValid?'':'reviewOptions'
    },
  },
  watch: {
    visible: {
      immediate: true,
      handler(v) {
        if (v) {
          this.draftRevision = Data().revision
          this.updateData(this.$props.id)
        }
      },
    },
  },
  components: { Listen, AdvancedOptions, Derp, Ocm, Ccm, SSMapi },
}
</script>
<style scoped>
.service-editor>.v-card-actions{padding:12px 16px}
.service-editor [role=status]{flex:1 0 150px}
@media(max-width:600px){
  .service-editor>.v-card-text{padding:12px}
  .service-editor>.v-card-actions{padding:8px}
}
</style>
