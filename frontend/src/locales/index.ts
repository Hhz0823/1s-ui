import {deskEn,deskZh} from './desk'
import {routesEn,routesZh,atlasZh,atlasEn,atlasTw,atlasRu,atlasVi,atlasFa} from './atlas'
import {topologyZh,topologyEn} from './topology'
import {flowZh,flowEn} from './routing'
import {networkCenterZh,networkCenterEn} from './networkCenter'
import { createI18n } from 'vue-i18n'
import en from './en'
import fa from './fa'
import vi from './vi'
import zhcn from './zhcn'
import zhtw from './zhtw'
import ru from './ru'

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

const initialLocale = normalizeLocale(localStorage.getItem("locale"))
if (localStorage.getItem("locale") !== initialLocale) {
  localStorage.setItem("locale", initialLocale)
}

export const i18n = createI18n({
  legacy: false,
  locale: initialLocale,
  fallbackLocale: 'zhHans',
  messages: {
    en: {...en, atlas:atlasEn, routes:routesEn, fleet:deskEn, topo:topologyEn, networkCenter:networkCenterEn, flow:flowEn},
    fa: {...fa, monitor:{...en.monitor,...fa.monitor}, atlas:atlasFa, routes:routesEn, fleet:deskEn, topo:topologyEn, networkCenter:networkCenterEn, flow:flowEn},
    vi: {...vi, monitor:{...en.monitor,...vi.monitor}, atlas:atlasVi, routes:routesEn, fleet:deskEn, topo:topologyEn, networkCenter:networkCenterEn, flow:flowEn},
    zhHans: {...zhcn, atlas:atlasZh, routes:routesZh, fleet:deskZh, topo:topologyZh, networkCenter:networkCenterZh, flow:flowZh},
    zhHant: {...zhtw, atlas:atlasTw, routes:routesZh, fleet:deskZh, topo:topologyZh, networkCenter:networkCenterZh, flow:flowZh},
    ru: {...ru, monitor:{...en.monitor,...ru.monitor}, atlas:atlasRu, routes:routesEn, fleet:deskEn, topo:topologyEn, networkCenter:networkCenterEn, flow:flowEn}
  },
})

export const locale = (() => {
  const l = i18n.global.locale.value
  switch (l) {
    case "zhHans":
      return "zh-cn"
    case "zhHant":
      return "zh-tw"
    default:
      return l
  }
})()

export const languages = [
  { title: 'English', value: 'en' },
  { title: 'فارسی', value: 'fa' },
  { title: 'Tiếng Việt', value: 'vi' },
  { title: '简体中文', value: 'zhHans' },
  { title: '繁體中文', value: 'zhHant' },
  { title: 'Русский', value: 'ru' },
]
