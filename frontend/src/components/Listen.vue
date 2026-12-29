<template>
  <ProtocolFields v-model="data" mode="listen" :protocol="stun?'stun':'service'" @valid="emit('valid',$event)">
    <div class="listen-fields">
      <template v-if="stun">
        <v-text-field v-model="data.listen" :label="$t('in.addr')" hide-details dir="ltr"/>
        <v-text-field v-model.number="data.listen_port" type="number" min="1" max="65535" :label="$t('in.port')" hide-details dir="ltr"/>
      </template>
      <v-select v-if="inTags.length || data.detour" :model-value="data.detour" :items="inTags" clearable
        :label="$t('listen.detourText')" hide-details @update:model-value="data.detour=$event||undefined"/>
    </div>
  </ProtocolFields>
</template>

<script setup lang="ts">
import ProtocolFields from './ProtocolFields.vue'
defineProps<{inTags:string[],stun?:boolean}>()
const data=defineModel<Record<string,any>>({required:true})
const emit=defineEmits<{valid:[boolean]}>()
</script>

<style scoped>
.listen-fields{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,188px),1fr));gap:12px}
.listen-fields:empty{display:none}
</style>
