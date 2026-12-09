<template>
  <Main v-if="Data().controllerMode.profile!=='full'" />
  <Sdwan v-else />
</template>
<script setup lang="ts">
import {defineAsyncComponent} from 'vue'
import Data from '@/store/modules/data'
import Sdwan from './Sdwan.vue'
const Main=defineAsyncComponent(()=>import('@/components/Main.vue'))
</script>
