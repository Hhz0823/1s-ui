export const uiPreferenceEvent = 'ui-preferences-changed'
export const notifyUiPrefs = () => window.dispatchEvent(new Event(uiPreferenceEvent))

export type UiPrefs = {
  menuPosition: string
  uiStyle: string
  uiDensity: string
  bgPreset: string
  bgImage: string
  bgBlur: string
  bgOpacity: string
  bgSaturate: string
  bgFit: string
  bgPosition: string
}

export const uiPrefChoices = {
  menuPosition: ['side', 'top'],
  uiStyle: ['panel', 'glass', 'solid', 'clear'],
  uiDensity: ['comfortable', 'compact'],
  bgPreset: ['default', 'none', 'custom'],
  bgFit: ['cover', 'contain', 'auto'],
  bgPosition: ['center', 'center top', 'center bottom'],
} as const

export const uiPrefValue = (value: unknown) => {
  if (value && typeof value === 'object' && 'value' in value) {
    return String((value as { value?: unknown }).value ?? '')
  }
  return String(value ?? '')
}

export const normalizeUiChoice = (value: unknown, fallback: string, choices: readonly string[]) => {
  const next = uiPrefValue(value)
  return choices.includes(next) ? next : fallback
}

export const readUiPrefs = (): UiPrefs => ({
  menuPosition: normalizeUiChoice(localStorage.getItem('menuPosition'), 'side', uiPrefChoices.menuPosition),
  uiStyle: normalizeUiChoice(localStorage.getItem('uiStyle'), 'panel', uiPrefChoices.uiStyle),
  uiDensity: normalizeUiChoice(localStorage.getItem('uiDensity'), 'comfortable', uiPrefChoices.uiDensity),
  bgPreset: normalizeUiChoice(localStorage.getItem('bgPreset'), localStorage.getItem('bgImage') ? 'custom' : 'default', uiPrefChoices.bgPreset),
  bgImage: localStorage.getItem('bgImage') || '',
  bgBlur: localStorage.getItem('bgBlur') || '6',
  bgOpacity: localStorage.getItem('bgOpacity') || '40',
  bgSaturate: localStorage.getItem('bgSaturate') || '1.3',
  bgFit: normalizeUiChoice(localStorage.getItem('bgFit'), 'cover', uiPrefChoices.bgFit),
  bgPosition: normalizeUiChoice(localStorage.getItem('bgPosition'), 'center', uiPrefChoices.bgPosition),
})
