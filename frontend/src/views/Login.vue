<template>
  <main class="signin" :class="{ night }" :style="palette">
    <header class="signin-top">
      <div class="wordmark"><PanelBrand/>1S-UI</div>
      <div class="choices">
        <label>
          <svg viewBox="0 0 24 24"><path :d="mdiTranslate"/></svg>
          <select v-model="locale" :aria-label="copy.language">
            <option v-for="item in languages" :key="item.value" :value="item.value">{{ item.title }}</option>
          </select>
          <svg viewBox="0 0 24 24"><path :d="mdiChevronDown"/></svg>
        </label>
        <label class="appearance" :title="copy.appearance">
          <svg viewBox="0 0 24 24"><path :d="night ? mdiWeatherNight : mdiWhiteBalanceSunny"/></svg>
          <select :value="appearance.theme" :aria-label="copy.appearance" @change="setAppearance('theme', ($event.target as HTMLSelectElement).value)">
            <option value="system">{{ copy.theme.system }}</option>
            <option v-for="theme in themeChoices" :key="theme.value" :value="theme.value">{{ themeNames[theme.value] || theme.value }}</option>
          </select>
        </label>
      </div>
    </header>
    <div class="signin-shell">
      <div class="signal">
        <div class="orbit" aria-hidden="true"><i/><i/><i/></div>
        <div class="art"><SpectrumWave/></div>
        <div class="signal-caption">
          <div dir="ltr"><b>sing-box</b><svg viewBox="0 0 24 24"><path :d="mdiSwapHorizontal"/></svg><b>Xray-core</b></div>
          <button type="button" :aria-label="paused ? copy.motion.play : copy.motion.pause"
            @click="setAppearance('motion', paused ? 'auto' : 'static')">
            <svg viewBox="0 0 24 24"><path :d="paused ? mdiPlay : mdiPause"/></svg>
          </button>
        </div>
      </div>
      <section class="signin-form" aria-labelledby="signin-title">
        <div class="caption"><PanelBrand/> <bdi>1S-UI</bdi><small dir="ltr">v{{ version }}</small></div>
        <h1 id="signin-title">{{ copy.heading }}</h1>
        <form @submit.prevent="login" :aria-busy="busy">
          <label for="user">{{ copy.username }}</label>
          <div class="entry">
            <svg viewBox="0 0 24 24"><path :d="mdiAccountOutline"/></svg>
            <input id="user" v-model="username" required name="user" autocomplete="username" autocapitalize="none" spellcheck="false"/>
          </div>
          <label for="pass">{{ copy.password }}</label>
          <div class="entry">
            <svg viewBox="0 0 24 24"><path :d="mdiLockOutline"/></svg>
            <input id="pass" v-model="password" required name="pass" autocomplete="current-password" :type="show ? 'text' : 'password'"/>
            <button type="button" :aria-label="copy.show" :aria-pressed="show" @click="show=!show">
              <svg viewBox="0 0 24 24"><path :d="show ? mdiEyeOffOutline : mdiEyeOutline"/></svg>
            </button>
          </div>
          <p v-if="error" role="alert">{{ error }}</p>
          <button class="submit" type="submit" :disabled="busy">
            {{ copy.submit }}<span v-if="busy" role="status">…</span>
            <svg v-else viewBox="0 0 24 24"><path :d="mdiArrowRight"/></svg>
          </button>
        </form>
        <details>
          <summary><svg viewBox="0 0 24 24"><path :d="mdiKeyOutline"/></svg>{{ copy.ssh }}<svg viewBox="0 0 24 24"><path :d="mdiChevronDown"/></svg></summary>
          <SSHLoginHelp :help="copy.help" :tunnel-label="copy.tunnel"/>
        </details>
      </section>
    </div>
  </main>
</template>
<script lang="ts" setup>
import { computed, onBeforeUnmount, onMounted, ref, watchEffect } from 'vue'
import {
  mdiTranslate, mdiWhiteBalanceSunny, mdiWeatherNight, mdiChevronDown, mdiEyeOutline, mdiEyeOffOutline,
  mdiAccountOutline, mdiKeyOutline, mdiLockOutline, mdiPlay, mdiPause, mdiArrowRight, mdiSwapHorizontal,
} from '@mdi/js'
import { languages, normalizeLocale } from '@/locales/languages'
import { appearance, setAppearance, resolveTheme, themeChoices } from '@/plugins/themes'
import { palettes } from '@/plugins/palettes'
import { fetchBackendObject, resolveFrontendUrl } from '@/utils/backend'
import PanelBrand from '@/components/PanelBrand.vue'
import SpectrumWave from '@/components/SpectrumWave.vue'
import SSHLoginHelp from '@/components/SSHLoginHelp.vue'

const version = __APP_VERSION__
const locale = ref(normalizeLocale(localStorage.getItem('locale')))
const messages = __SIGN_IN_TEXT__
const copy = computed(() => messages[locale.value] ?? messages.zhHans)
const themeNames = computed<Record<string,string>>(() => copy.value.theme)
const username = ref(''), password = ref(''), error = ref('')
const show = ref(false), busy = ref(false)
const paused = computed(() => appearance.motion === 'static')
const system = window.matchMedia('(prefers-color-scheme: dark)')
const selected = ref(resolveTheme())
const sync = () => selected.value = resolveTheme()
system.addEventListener('change', sync)
onBeforeUnmount(() => system.removeEventListener('change', sync))
watchEffect(sync)
const night = computed(() => themeChoices.some(t => t.value === selected.value && t.dark))
const palette = computed(() => {
  const c:Record<string,string> = palettes[selected.value as keyof typeof palettes].colors
  const accent = appearance.accent || c.primary || (night.value ? '#71e3ff' : '#195ceb')
  const [r,g,b] = accent.slice(1).match(/../g)!.map(n => parseInt(n,16))
  return {
    '--bg': c.background, '--surface': c.surface, '--ink': c['on-surface'], '--accent':accent,
    '--contrast': r*.299 + g*.587 + b*.114 > 150 ? '#08162a' : '#fff',
    colorScheme: night.value ? 'dark' : 'light',
  }
})
watchEffect(() => {
  localStorage.setItem('locale', locale.value)
  const root = document.documentElement
  root.lang = locale.value.replace(/^zh(Hans|Hant)$/, 'zh-$1')
  root.dir = locale.value === 'fa' ? 'rtl' : 'ltr'
  root.style.colorScheme = night.value ? 'dark' : 'light'
  document.title = copy.value.submit + ' · 1S-UI'
})
// Only the local SSH launcher uses this handoff. The control socket issues a
// single-use, one-minute grant. It never goes in a GET request or browser storage.
onMounted(() => {
  if (!location.hash.startsWith('#ssh-grant=')) return
  const token = location.hash.slice('#ssh-grant='.length)
  history.replaceState(history.state, '', location.pathname + location.search)
  if (location.hostname !== '127.0.0.1' || !/^[A-Za-z0-9_-]{43}$/.test(token)) return
  const form = document.createElement('form')
  form.method = 'POST'
  form.action = new URL('/api/managed-login', location.origin).href
  form.hidden = true
  const field = document.createElement('input')
  field.type = 'hidden'
  field.name = 'token'
  field.value = token
  form.appendChild(field)
  document.body.appendChild(form)
  form.submit()
})
async function login() {
  if (busy.value || !username.value || !password.value) return
  busy.value = true
  error.value = ''
  try {
    await fetchBackendObject('api/login', {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8' },
      body: new URLSearchParams({ user: username.value, pass: password.value }),
    })
    const id = new URL(location.href).searchParams.get('tune') ?? ''
    location.replace(resolveFrontendUrl(/^\d{1,10}$/.test(id) ? 'settings?tab=t5&target='+id : ''))
  } catch (e) {
    error.value = e instanceof Error && e.message.includes('Invalid login') ? copy.value.invalid
      : (e instanceof Error ? e.message.replace(/^:\s*/, '') : copy.value.failed)
    busy.value = false
  }
}
</script>
<style scoped>
.signin {
  --bg:#f5f8fd; --ink:#12213a; --surface:white;
  --line:color-mix(in srgb,var(--ink) 13%,transparent);
  --muted:color-mix(in srgb,var(--ink) 70%,transparent);
  position:relative; isolation:isolate; min-height:100vh; min-height:100dvh; padding:0 clamp(18px,5vw,92px);
  display:grid; grid-template-rows:auto 1fr; background:var(--bg); color:var(--ink);
  font: 400 15px/1.45 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft Yahei",sans-serif;
}
.signin.night { --bg:#090e1a; --ink:#e7f1ff; --surface:#111b2c; }
.signin::before {
  content:""; position:absolute; inset:0; z-index:-1;
  background:radial-gradient(ellipse at 20% 53%,#31d8fb1c,transparent 48%),radial-gradient(ellipse at 80% 70%,#917bff20,transparent 53%);
}
.signin, .signin * { box-sizing:border-box; }
.signin :is(button,input,select) { color:inherit; background:none; font:inherit; border:0; padding:0; }
.signin :is(button,select,summary) { cursor:pointer; }
.signin :is(button,select,summary):focus-visible, .choices label:focus-within { outline:2px solid var(--accent); outline-offset:3px; }
.signin button { display:grid; place-items:center; width:44px; height:44px; border-radius:50%; }
.signin svg { width:20px; height:20px; fill:currentColor; flex:none; }
.signin-top,.wordmark,.choices,.choices label,.caption,.signal-caption,.signal-caption div,.entry,.signin-form summary { display:flex; align-items:center; gap:10px; }
.signin-top { height:clamp(74px,10vh,108px); justify-content:space-between; }
.wordmark { font-size:1.35rem; letter-spacing:-.04em; font-weight:680; }
.choices label { color:var(--ink); position:relative; border:1px solid var(--line); border-radius:13px; height:42px; padding:0 11px; }
.choices select { appearance:none; font-size:14px; padding-inline:38px 27px; margin-inline:-39px; height:100%; }
.choices option { background:var(--surface); color:var(--ink); }
.choices svg { pointer-events:none; }
.choices .appearance select { position:absolute; inset:0; width:100%; padding:0; opacity:0; margin:0; }
.choices label:has(select:focus-visible) { outline:2px solid var(--accent); }
.signin-shell { align-self:center; width:min(1130px,100%); margin:0 auto 7vh; display:grid; grid-template-columns: minmax(0,1fr) minmax(374px,414px); }
.signal { position:relative; isolation:isolate; min-height:510px; display:flex; flex-direction:column; justify-content:end; }
.orbit { position:absolute; left:45%; top:47%; transform:translate(-50%,-50%); width:min(72%,432px); aspect-ratio:1; }
.orbit i { position:absolute; border:1px solid var(--line); inset:0; border-radius:50%; }
.orbit i:nth-child(2) { inset:12%; border-style:dashed; }
.orbit i:nth-child(3) { inset:24%; }
.orbit i::after { content:""; position:absolute; width:6px; height:6px; border-radius:50%; background:var(--accent); top:14.65%; left:14.65%; transform:translate(-50%,-50%); box-shadow:0 0 12px var(--accent); }
.orbit i:nth-child(2)::after { top:85.35%;left:85.35%;background:#bc84ff;box-shadow:0 0 14px #a988ff; }
.art { z-index:-1; position:absolute; inset:3% -6% 9% -15%; mask-image:linear-gradient(90deg,transparent,#000 14% 82%,transparent); }
.signin:not(.night) .art { filter:saturate(1.32) brightness(.78); }
.signal-caption { justify-content:space-between; margin:0 14% 4% 6%; font-size:.92rem; color:var(--muted); }
.signal-caption b { letter-spacing:.012em; font-weight:550; }
.signal-caption svg { color:var(--accent); }
.signal-caption button { border:1px solid var(--line); }
.signin-form { align-self:center; z-index:1; background:color-mix(in srgb,var(--surface) 97%,transparent); padding:clamp(25px,3.3vw,43px); border:1px solid var(--line); border-radius:26px; box-shadow:0 20px 65px #000c2712; }
.caption { font-size:15px; font-weight:650; --brand-size:27px; }
.caption small { font:11px ui-monospace,monospace; color:var(--muted); }
.signin-form h1 { font-size:clamp(1.44rem,2.3vw,1.78rem); font-weight:640; line-height:1.3; letter-spacing:-.025em; margin:22px 0 28px; }
.signin-form label { display:block; font-size:14px; font-weight:550; margin-block:18px 7px; }
.entry { border-radius:12px; padding-inline-start:14px; border:1px solid var(--line); background:color-mix(in srgb,var(--ink) 3%,transparent); color:var(--muted); }
.entry:focus-within { border-color:var(--accent); box-shadow:0 0 0 3px color-mix(in srgb,var(--accent) 15%,transparent); }
.entry input { flex:1; width:0; min-width:0; height:48px; color:var(--ink); outline:none; font-size:16px; }
.signin-form .submit { display:flex; width:100%; justify-content:center; align-items:center; gap:12px; height:48px; border-radius:12px; font-weight:620; margin-block:25px 21px; background:var(--accent); color:var(--contrast); transition:transform .15s ease; }
.submit:active { transform:scale(.98); }
.submit:disabled { opacity:.72; cursor:progress; }
[dir=rtl] .submit svg { transform:scaleX(-1); }
[role=alert] { color: #ba2942; font-size:14px; margin:12px 0 0; overflow-wrap:anywhere; }
.night [role=alert] { color:#ffa1b3; }
.signin-form details { border-top:1px solid var(--line); padding-top:20px; color:var(--muted); font-size:13px; }
.signin-form summary { list-style:none; }
.signin-form summary::-webkit-details-marker { display:none; }
.signin-form summary svg:last-child { margin-inline-start:auto; }
.signin-form details[open] summary svg:last-child { transform:rotate(180deg); }
@media(max-width:800px) {
 .signin-shell { grid-template-columns:minmax(0,1fr); max-width:450px; align-self:start; margin-bottom:28px; }
 .signal { min-height:clamp(108px,20vh,158px); }
 .signal .orbit { width:122px; }
 .signal .art { inset:-14% -4% -8%; }
 .signal-caption { margin:0 0 8px; justify-content:end; }
 .signal-caption button { width:38px; height:38px; background:var(--surface); }
 .signal-caption div,.caption { display:none; }
 .signin-form { border-radius:20px; padding:25px clamp(20px,5vw,36px); }
 .signin-form h1 { margin:0 0 21px; }
 .wordmark { --brand-size:30px; gap:6px; font-size:1.08rem; }
 .choices { gap:6px; }
 .choices label { height:40px; padding:0 8px; gap:7px; }
 .choices select { padding-inline:30px 20px; margin-inline:-30px; }
}
@media(prefers-reduced-motion: reduce) { .submit:active { transform:none; } }
</style>
