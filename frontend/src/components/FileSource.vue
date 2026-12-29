<template>
  <v-btn-toggle :model-value="model" :disabled="disabled" density="compact" variant="tonal"
    color="primary" mandatory @update:model-value="select">
    <v-btn>{{ $t('tls.usePath') }}</v-btn>
    <v-btn>{{ $t('tls.useText') }}</v-btn>
  </v-btn-toggle>
</template>

<script setup lang="ts">
const props=defineProps<{data:Record<string,any>;field:string;pathField?:string;list?:boolean;disabled?:boolean}>()
const model=defineModel<number>({required:true})
// Only the active source is serialized. The other lives until the editor closes.
let previous:unknown
function select(next:number) {
  if(next===model.value)return
  const {data,field}=props
  const path=props.pathField??field+'_path'
  const from=next===1?path:field, to=next===1?field:path
  const value=data[from]
  data[to]=previous??data[to]??(next===1 && props.list?[]:'')
  delete data[from]
  previous=value
  model.value=next
}
</script>
