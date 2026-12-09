import { watch } from 'vue'
import catalog from '../../../backend/service/quick_add_protocols.json' with { type: 'json' }

const options = (titles: string[]) => titles.map(title => ({ title, value: title.toLowerCase() }))
export const singBoxProtocolOptions = options(catalog['sing-box'])
export const xrayProtocolOptions = options(catalog.xray)

export function useQuickAddDraft(form: () => {
  core_type: string, protocol: string, vless: { variant: string }, advanced: Record<string, unknown>
}) {
  const drafts = new Map<string, Record<string, unknown>>()
  watch(() => {
    const { core_type, protocol, vless } = form()
    return [core_type, protocol, protocol === 'vless' ? vless.variant : ''].join('/')
  }, (key, previous) => {
    drafts.set(previous, form().advanced)
    form().advanced = drafts.get(key) ?? {}
  })
  return () => { drafts.clear(); form().advanced = {} }
}
