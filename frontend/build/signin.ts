// Only the labels used before signing in are needed by the small entry page.
import zhHans from '../src/locales/zhcn.ts'
import zhHant from '../src/locales/zhtw.ts'
import en from '../src/locales/en.ts'
import fa from '../src/locales/fa.ts'
import ru from '../src/locales/ru.ts'
import vi from '../src/locales/vi.ts'
import { atlasEn, atlasFa, atlasRu, atlasTw, atlasVi, atlasZh } from '../src/locales/atlas.ts'
import { deskEn, deskZh } from '../src/locales/desk.ts'

const passwords = { zhHans:atlasZh, zhHant:atlasTw, en:atlasEn, fa:atlasFa, ru:atlasRu, vi:atlasVi }

export const signInText = Object.fromEntries(Object.entries({zhHans, zhHant, en, fa, ru, vi}).map(([key, v]) => {
  const desk = key.startsWith('zh') ? deskZh : deskEn
  return [key, {
    ...v.login, theme: {...en.theme,...v.theme}, show: passwords[key as keyof typeof passwords].password,
    submit: v.pages.login, invalid: v.invalidLogin, heading: desk.pulse.auth, motion: desk.motion,
    ssh: v.installFlow.sshOnly, help: v.workspace.sshHelp, tunnel: v.workspace.tunnel,
    language: v.ops.language, appearance: v.ops.appearance, failed: v.failed,
  }]
}))
