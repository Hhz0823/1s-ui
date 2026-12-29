<template>
  <v-overlay
    :model-value="loading"
    persistent
    content-class="text-center"
    class="align-center justify-center"
  >
    <v-progress-circular
      indeterminate
      size="64"
    ></v-progress-circular>
    <br />
    {{ $t('loading') }}
  </v-overlay>
  <Message />
  <router-view />
</template>

<script lang="ts" setup>
import Message from '@/components/message.vue'
import { inject, ref, Ref, watchEffect } from 'vue'
import { useTheme, useLocale } from 'vuetify'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { setupAppearance } from '@/plugins/themes'

const loading:Ref = inject('loading')?? ref(false)

setupAppearance(useTheme())

const { locale, t } = useI18n()
const vuetifyLocale = useLocale()
const route = useRoute()
const panelName = window.__SUI_CONFIG__?.panelName?.trim() || document.location.hostname
watchEffect(() => {
  vuetifyLocale.current.value = locale.value
  document.documentElement.lang = locale.value.replace(/^zh(Hans|Hant)$/, 'zh-$1')
  document.documentElement.dir = locale.value === 'fa' ? 'rtl' : 'ltr'
  const title = route.name ? t(String(route.name)) : ''
  document.title = [title, '1S-UI', panelName === '1S-UI' ? '' : panelName].filter(Boolean).join(' · ')
})
</script>
