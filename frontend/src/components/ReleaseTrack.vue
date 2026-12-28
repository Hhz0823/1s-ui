<template>
  <div class="release-track">
    <v-select :label="t('fleet.source')" v-model="mode" :items="choices" :disabled="disabled" density="comfortable" hide-details/>
    <v-combobox v-if="mode==='branch'" v-model="branch" :items="names" :disabled="disabled"
      :label="t('fleet.pickBranch')" :loading="loading" placeholder="main" autocomplete="off" spellcheck="false"
      dir="ltr" density="comfortable" hide-details="auto" :error-messages="valid?'':t('fleet.invalid')" maxlength="128" no-filter>
      <template #append-inner>
        <v-btn variant="text" icon="mdi-refresh" :title="t('fleet.fetch')" :aria-label="t('fleet.fetch')" :loading="loading"
          size="small" @mousedown.prevent.stop @click.stop="load"/>
      </template>
    </v-combobox>
    <p class="text-body-small text-medium-emphasis">{{t('fleet.'+mode+'Hint')}} <span v-if="failed && mode==='branch'">{{t('fleet.offline')}}</span></p>
  </div>
</template>
<script setup lang="ts">
import {computed,ref} from 'vue'
import {useI18n} from 'vue-i18n'
const {t}=useI18n()
const props=defineProps<{fetchBranches:()=>Promise<string[]>,disabled?:boolean}>()
const source=defineModel<string>({required:true})
const choices=computed(()=>['stable','preview','branch'].map(value=>({value,title:t('fleet.'+value)})))
const names=ref(['main']),loading=ref(false),failed=ref(false)
const branch=computed({
  get:()=>source.value?.slice(7) || '',
  set:(value:string|null)=>{source.value='branch:'+(value||'').trim()},
})
const valid=computed(()=>!source.value?.startsWith('branch:')||/^[a-zA-Z0-9_][a-zA-Z0-9_.-]*(\/[a-zA-Z0-9_][a-zA-Z0-9_.-]*)*$/.test(branch.value) &&
  !/(^\s*HEAD$|\.\.|\.lock(\/|$)|\.$)/.test(branch.value) && branch.value.length<=128)
const mode=computed({
  get:()=>source.value?.startsWith('branch:')?'branch':source.value||'stable',
  set:(v:string)=>{ source.value=v==='branch'?'branch:main':v; if(v==='branch')void load() },
})
defineExpose({valid})
async function load(){
  if(loading.value)return
  loading.value=true
  try{
    const rows=await props.fetchBranches()
    if(!Array.isArray(rows)||!rows.length) throw Error()
    names.value=rows
    failed.value=false
  } catch {failed.value=true}finally{loading.value=false}
}
</script>
<style scoped>
.release-track{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,max(245px,50% - 8px)),1fr));gap:10px 16px;align-items:start;margin-top:16px}
.release-track p{grid-column:1/-1;line-height:1.6;margin:0;overflow-wrap:anywhere}
</style>
