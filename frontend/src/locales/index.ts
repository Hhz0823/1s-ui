import {deskEn,deskZh} from './desk'
import {routesEn,routesZh,atlasZh,atlasEn,atlasTw,atlasRu,atlasVi,atlasFa} from './atlas'
import {topologyZh,topologyEn} from './topology'
import {flowZh,flowEn} from './routing'
import {networkCenterZh,networkCenterEn} from './networkCenter'
import { createI18n } from 'vue-i18n'
import { computed } from 'vue'
import { push } from 'notivue'
import zhcn from './zhcn'

import { normalizeLocale } from './languages'
export { languages, normalizeLocale } from './languages'

const chinese = {routes:routesZh, fleet:deskZh, topo:topologyZh, networkCenter:networkCenterZh, flow:flowZh}
const zhHans = {...zhcn, ...chinese, atlas:atlasZh}
const messages: Record<string, typeof zhHans> = {zhHans}
export const i18n = createI18n({
  legacy: false,
  locale: 'zhHans',
  fallbackLocale: 'zhHans',
  messages,
})

function mergeLocaleMessages(base: Record<string, any>, override: Record<string, any>): Record<string, any> {
  const out: Record<string, any> = { ...base }
  for (const [key, val] of Object.entries(override)) {
    const prev = out[key]
    if (
      val && typeof val === 'object' && !Array.isArray(val) &&
      prev && typeof prev === 'object' && !Array.isArray(prev)
    ) {
      out[key] = mergeLocaleMessages(prev, val)
    } else {
      out[key] = val
    }
  }
  return out
}

async function translations(lang: string) {
  if (lang === 'zhHant') return { ...(await import('./zhtw')).default, ...chinese, atlas:atlasTw }
  const common = {routes:routesEn, fleet:deskEn, topo:topologyEn, networkCenter:networkCenterEn, flow:flowEn}
  const english = import('./en')
  if (lang === 'en') return { ...(await english).default, ...common, atlas:atlasEn }
  const [base, other] = await Promise.all([english, lang === 'fa' ? import('./fa') : lang === 'vi' ? import('./vi') : import('./ru')])
  return { ...mergeLocaleMessages(base.default, other.default), ...common, atlas:lang === 'fa' ? atlasFa : lang === 'vi' ? atlasVi : atlasRu }
}

let request = 0
export async function changeLocale(value: string) {
  const lang = normalizeLocale(value)
  const id = ++request
  const api = i18n.global
  if (!api.availableLocales.includes(lang)) {
    try {
      const loaded = await translations(lang)
      if (id !== request) return
      api.setLocaleMessage(lang, loaded)
    } catch {
      if (id === request) push.error({ message: api.t('fleet.languageFailed') })
      return
    }
  }
  api.locale.value = lang
  localStorage.setItem('locale', lang)
}

export const initialLocaleReady = changeLocale(localStorage.getItem('locale') || 'zhHans')
export const locale = computed(() => {
  const lang = i18n.global.locale.value
  return lang === 'zhHans' ? 'zh-cn' : lang === 'zhHant' ? 'zh-tw' : lang
})
