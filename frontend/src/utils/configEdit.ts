type Fields = Record<string, unknown>
const object = (v: unknown): v is Fields => !!v && typeof v === 'object' && !Array.isArray(v)

// Compare JSON as sent to the API. Unset object fields are omitted, while
// ordered rule lists must never compare equal to objects with numeric keys.
export function deepCompare(a: unknown, b: unknown): boolean {
  if (a === b) return true
  if (Array.isArray(a)) return Array.isArray(b) && a.length === b.length && a.every((v, i) => deepCompare(v, b[i]))
  if (!object(a) || !object(b)) return false
  const keys = Object.keys(a).filter(k => a[k] !== undefined)
  return keys.length === Object.keys(b).filter(k => b[k] !== undefined).length &&
    keys.every(k => Object.hasOwn(b, k) && deepCompare(a[k], b[k]))
}

// A list is an indivisible edit. Combining reordered rules by index would
// silently give them a different meaning.
export function mergeConfig(base: unknown, local: unknown, remote: unknown, conflicts: string[], path = ''): unknown {
  if (deepCompare(base, local)) return remote
  if (deepCompare(base, remote) || deepCompare(local, remote)) return local
  if (object(local) && object(remote) && (object(base) || base === undefined)) {
    const keys = new Set([...Object.keys(local), ...Object.keys(remote)])
    return Object.fromEntries([...keys].map(k => [k, mergeConfig(base?.[k], local[k], remote[k], conflicts, path ? path+'.'+k : k)]))
  }
  conflicts.push(path)
  return local
}

export const integerSettings = {
  sessionMaxAge: [0, Math.floor(2147483647 / 60)],
  trafficAge: [0, 2147483647],
  statsBucketSeconds: [1, 2147483647],
  subPort: [1, 65535],
  subUpdates: [0, 2147483647],
} as const

export type NumericSetting = keyof typeof integerSettings
export function validInteger(key: NumericSetting, value: string) {
  const [min, max] = integerSettings[key]
  return /^(0|[1-9]\d*)$/.test(value) && Number(value) >= min && Number(value) <= max
}

// datetime-local uses the offset at the selected instant, not today's offset.
export function localDateInput(value:Date, seconds=false) {
  if (!Number.isFinite(value.getTime())) return ''
  const local = new Date(value.getTime() - value.getTimezoneOffset()*60000)
  return local.toISOString().slice(0,seconds ? 19 : 16)
}
