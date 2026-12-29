/**
 * plugins/vuetify.ts
 *
 * Framework documentation: https://vuetifyjs.com`
 */

// Styles
import { h } from 'vue'
import { aliases, mdi } from 'vuetify/iconsets/mdi-svg'
import paths from 'virtual:panel-icons'
import '@/styles/vuetify.scss'

import { palettes } from './palettes'
import { fa, en, vi, zhHans, zhHant, ru } from 'vuetify/locale'
import { normalizeLocale } from '@/locales'
import { resolveTheme } from './themes'

// Composables
import { createVuetify } from 'vuetify'

const field = { variant: 'solo-filled', rounded: 'lg', density: 'comfortable', flat: true }

export default createVuetify({
  icons: {
    defaultSet: 'panel',
    aliases,
    sets: {
      panel: { component: props => h(mdi.component, { ...props, icon: paths[String(props.icon)] ?? paths['mdi-help-circle-outline'] }) },
    },
  },
  defaults: {
    VRow: { density: 'comfortable' },
    VTextField: field,
    VSelect: field,
    VCombobox: field,
    VTextarea: field,
    VAutocomplete: field,
    VFileInput: field,
    VSwitch: { color: 'primary' },
    VBtn: {
      rounded: 'lg',
      elevation: 0,
    },
    VCard: {
      rounded: 'xl',
    },
    VSheet: {
      rounded: 'xl',
    },
  },
  theme: {
    defaultTheme: resolveTheme(),
    themes: palettes
  },
  locale: {
    locale: normalizeLocale(localStorage.getItem("locale")),
    fallback: 'zhHans',
    messages: { en, fa, vi, zhHans, zhHant, ru },
  },
})
