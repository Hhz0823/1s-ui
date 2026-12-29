import {deskEn,deskZh} from './desk'
import {routesEn,routesZh,atlasZh,atlasEn,atlasTw,atlasRu,atlasVi,atlasFa} from './atlas'
import {topologyZh,topologyEn} from './topology'
import {flowZh,flowEn} from './routing'
import {networkCenterZh,networkCenterEn} from './networkCenter'
import { createI18n } from 'vue-i18n'
import { computed } from 'vue'
import { push } from 'notivue'
import zhcn from './zhcn'

export const normalizeLocale = (value: string | null | undefined) => {
  switch ((value || '').toLowerCase()) {
    case 'zhcn':
    case 'zh-cn':
    case 'zh_hans':
    case 'zh-hans':
    case 'zhhans':
      return 'zhHans'
    case 'zhtw':
    case 'zh-tw':
    case 'zh_hant':
    case 'zh-hant':
    case 'zhhant':
      return 'zhHant'
    case 'en':
    case 'fa':
    case 'vi':
    case 'ru':
      return (value || '').toLowerCase()
    default:
      return 'zhHans'
  }
}

const chinese = {routes:routesZh, fleet:deskZh, topo:topologyZh, networkCenter:networkCenterZh, flow:flowZh}
const zhHans = {...zhcn, ...chinese, atlas:atlasZh}
const messages: Record<string, typeof zhHans> = {zhHans}
export const i18n = createI18n({
  legacy: false,
  locale: 'zhHans',
  fallbackLocale: 'zhHans',
  messages,
})

async function translations(lang: string) {
  if (lang === 'zhHant') return { ...(await import('./zhtw')).default, ...chinese, atlas:atlasTw }
  const common = {routes:routesEn, fleet:deskEn, topo:topologyEn, networkCenter:networkCenterEn, flow:flowEn}
  const english = import('./en')
  if (lang === 'en') return { ...(await english).default, ...common, atlas:atlasEn }
  const [base, other] = await Promise.all([english, lang === 'fa' ? import('./fa') : lang === 'vi' ? import('./vi') : import('./ru')])
  return { ...other.default, ...common, monitor:{...base.default.monitor,...other.default.monitor}, atlas:lang === 'fa' ? atlasFa : lang === 'vi' ? atlasVi : atlasRu }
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

export const languages = [
  { title: 'English', value: 'en' },
  { title: 'فارسی', value: 'fa' },
  { title: 'Tiếng Việt', value: 'vi' },
  { title: '简体中文', value: 'zhHans' },
  { title: '繁體中文', value: 'zhHant' },
  { title: 'Русский', value: 'ru' },
]
