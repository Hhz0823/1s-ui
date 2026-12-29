<template><img v-if="src" :src="src" class="region-flag" :alt="decorative?'':name" :aria-hidden="decorative || undefined" decoding="async" loading="lazy" width="20" height="15" /></template>
<script setup lang="ts">
import {computed} from 'vue'
const props=defineProps<{region?:string;decorative?:boolean}>()
const files=import.meta.glob('/node_modules/flag-icons/flags/4x3/[a-z][a-z].svg',{eager:true,import:'default',query:'?url&no-inline'}) as Record<string,string>
const name=computed(()=>(props.region||'').trim().toUpperCase())
const src=computed(()=>/^[A-Z]{2}$/.test(name.value)?files['/node_modules/flag-icons/flags/4x3/'+name.value.toLowerCase()+'.svg']:undefined)
</script>
<style scoped>.region-flag{display:inline-block;vertical-align:-.1em;width:1.25em;height:.9375em;object-fit:cover;border-radius:2px;box-shadow:0 0 0 .5px rgba(var(--v-theme-on-surface),.18)}</style>
