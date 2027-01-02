<template>
  <main class="signin" :class="{ night }" :style="palette">
    <SciFiField class="signin-particles" />
    <header class="signin-top">
      <div class="wordmark"><PanelBrand/>1S-UI<small dir="ltr">v{{ version }}</small></div>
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
        <div class="art"><SpectrumWave ring/></div>
        <div class="signal-caption">
          <div dir="ltr"><b>sing-box</b><svg viewBox="0 0 24 24"><path :d="mdiSwapHorizontal"/></svg><b>Xray-core</b></div>
          <button type="button" :aria-label="paused ? copy.motion.play : copy.motion.pause"
            @click="setAppearance('motion', paused ? 'auto' : 'static')">
            <svg viewBox="0 0 24 24"><path :d="paused ? mdiPlay : mdiPause"/></svg>
          </button>
        </div>
      </div>
      <section class="signin-form" aria-labelledby="signin-title">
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
import { appearance, isNight, onAccent, setAppearance, resolveTheme, themeChoices } from '@/plugins/themes'
import { palettes } from '@/plugins/palettes'
import { fetchBackendObject, resolveFrontendUrl } from '@/utils/backend'
import PanelBrand from '@/components/PanelBrand.vue'
import SciFiField from '@/components/SciFiField.vue'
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
const night = computed(() => isNight(selected.value))
const palette = computed(() => {
  const c:Record<string,string> = palettes[selected.value as keyof typeof palettes].colors
  const accent = appearance.accent || c.primary || (night.value ? '#71e3ff' : '#195ceb')
  return {
    '--bg': c.background, '--surface': c.surface, '--ink': c['on-surface'], '--accent':accent,
    '--contrast': onAccent(accent),
    colorScheme: night.value ? 'dark' : 'light',
  }
})
watchEffect(() => {
  localStorage.setItem('locale', locale.value)
  const root = document.documentElement
  root.lang = locale.value.replace(/^zh(Hans|Hant)$/, 'zh-$1')
  root.dir = locale.value === 'fa' ? 'rtl' : 'ltr'
  root.style.colorScheme = night.value ? 'dark' : 'light'
  root.style.backgroundColor = palette.value['--bg']
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', palette.value['--bg'])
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
.signin::after {
  content:""; position:absolute; inset:0; pointer-events:none; z-index:-1;
  background:radial-gradient(var(--line) .75px,transparent 1px) center / 21px 21px;
  mask-image:radial-gradient(ellipse 53% 54% at 35% 48%,#000,transparent);
}
.signin::before {
  content:""; position:absolute; inset:0; z-index:-1;
  background:radial-gradient(ellipse 34% 48% at 28% 46%,#29d7f31c,transparent),
    radial-gradient(ellipse 35% 47% at 41% 52%,#8972fd1e,transparent),
    linear-gradient(165deg,transparent 48%,color-mix(in srgb,var(--accent) 4%,transparent));
}
.signin, .signin * { box-sizing:border-box; }
.signin :is(button,input,select) { color:inherit; background:none; font:inherit; border:0; padding:0; }
.signin :is(button,select,summary) { cursor:pointer; }
.signin :is(button,select,summary):focus-visible, .choices label:focus-within { outline:2px solid var(--accent); outline-offset:3px; }
.signin button { display:grid; place-items:center; width:44px; height:44px; border-radius:50%; }
.signin svg { width:20px; height:20px; fill:currentColor; flex:none; }
.signin-top,.signin-shell { position:relative; z-index:1; }
.signin-particles { position:fixed; inset:0; z-index:0; opacity:.86; }
.signin-top,.wordmark,.choices,.choices label,.signal-caption,.signal-caption div,.entry,.signin-form summary { display:flex; align-items:center; gap:10px; }
.signin-top { height:clamp(74px,10vh,108px); justify-content:space-between; }
.wordmark small { font:560 .74rem ui-monospace,monospace; letter-spacing:0; padding:4px 8px; border:1px solid color-mix(in srgb,var(--accent) 34%,var(--line)); background:color-mix(in srgb,var(--accent) 10%,transparent); color:var(--accent); border-radius:999px; }
.wordmark { font-size:1.35rem; letter-spacing:-.04em; font-weight:680; }
.choices label { color:var(--ink); position:relative; border:1px solid var(--line); border-radius:13px; height:42px; padding:0 11px; background:color-mix(in srgb,var(--surface) 74%,transparent); backdrop-filter:blur(12px); -webkit-backdrop-filter:blur(12px); }
.choices select { appearance:none; font-size:14px; padding-inline:38px 27px; margin-inline:-39px; height:100%; }
.choices option { background:var(--surface); color:var(--ink); }
.choices svg { pointer-events:none; }
.choices .appearance select { position:absolute; inset:0; width:100%; padding:0; opacity:0; margin:0; }
.choices label:has(select:focus-visible) { outline:2px solid var(--accent); }
.signin-shell { align-self:center; width:min(1150px,100%); margin:0 auto 8vh; display:grid; grid-template-columns: minmax(0,1fr) minmax(374px,414px); }
.signal { position:relative; isolation:isolate; min-height:clamp(478px,63vh,656px); display:grid; align-items:end; }
.orbit,.art { position:absolute; top:46%; left:45%; transform:translate(-50%,-50%); pointer-events:none; }
.orbit { width:min(86%,58vh,552px); aspect-ratio:1; }
.orbit::before,.orbit::after { content:""; position:absolute; inset:-2%; border-radius:50%; }
.orbit::before { background:repeating-conic-gradient(var(--muted) 0 .22deg,transparent .25deg 3deg); mask:radial-gradient(closest-side,transparent 98%,#000 98.25%); opacity:.5; }
.orbit::after { inset:34%; border:1px dashed var(--line); }
.orbit i { position:absolute; border:1px solid var(--line); inset:0; border-radius:50%; }
.orbit i:nth-child(2) { inset:21% -7%; transform:rotate(-30deg); }
.orbit i:nth-child(3) { inset:7% 15%; transform:rotate(50deg); }
.orbit i::after { content:""; position:absolute; width:7px; height:7px; transform:translate(-50%,-50%); background:var(--accent); top:14.65%; left:14.65%; border-radius:50%; box-shadow:0 0 0 5px color-mix(in srgb,var(--accent) 11%,transparent); }
.orbit i:nth-child(2)::after { top:85.35%;left:85.35%;background:#9c80ec; }
.art { width:110%; height:96%; }
.signal-caption { justify-content:space-between; width:min(78%,500px); margin:0 auto 0 7%; color:var(--muted); font-size:.85rem; }
.signal-caption b { letter-spacing:.012em; font-weight:550; }
.signal-caption svg { color:var(--accent); }
.signal-caption button { border:1px solid var(--line); }
.signin-form {
  position:relative; overflow:hidden; align-self:center; z-index:1;
  background:color-mix(in srgb,var(--surface) 80%,transparent);
  backdrop-filter:blur(22px) saturate(145%); -webkit-backdrop-filter:blur(22px) saturate(145%);
  padding:clamp(25px,3.3vw,43px);
  border:1px solid color-mix(in srgb,var(--accent) 22%,var(--line));
  border-radius:26px;
  box-shadow:inset 0 1px 0 color-mix(in srgb,#fff 18%,transparent), 0 24px 68px #000c2720;
}
.signin-form::before {
  content:""; position:absolute; inset:0 0 auto; height:2px; pointer-events:none;
  background:linear-gradient(90deg,transparent,color-mix(in srgb,var(--accent) 82%,transparent) 32%,#8b5cf6 68%,transparent);
}
.signin.night .signin-form {
  background:color-mix(in srgb,var(--surface) 74%,transparent);
  box-shadow:inset 0 1px 0 rgba(148,215,255,.14), 0 28px 72px rgba(2,6,23,.56);
}
.signin-form h1 { font-size:clamp(1.44rem,2.3vw,1.78rem); font-weight:640; line-height:1.3; letter-spacing:-.025em; margin:0 0 28px; }
.signin-form label { display:block; font-size:14px; font-weight:550; margin-block:18px 7px; }
.entry { border-radius:12px; padding-inline-start:14px; border:1px solid var(--line); background:color-mix(in srgb,var(--ink) 4%,transparent); color:var(--muted); transition:border-color .16s ease, box-shadow .16s ease; }
.entry:focus-within { border-color:var(--accent); box-shadow:0 0 0 3px color-mix(in srgb,var(--accent) 18%,transparent); }
.entry input { flex:1; width:0; min-width:0; height:48px; color:var(--ink); outline:none; font-size:16px; }
.signin-form .submit { display:flex; width:100%; justify-content:center; align-items:center; gap:12px; height:48px; border-radius:12px; font-weight:620; margin-block:25px 21px; background:linear-gradient(120deg,var(--accent),color-mix(in srgb,var(--accent) 78%,#6366f1)); color:var(--contrast); box-shadow:0 10px 26px color-mix(in srgb,var(--accent) 30%,transparent); transition:transform .15s ease, box-shadow .15s ease; }
.signin-form .submit:hover:not(:disabled) { box-shadow:0 14px 32px color-mix(in srgb,var(--accent) 42%,transparent); }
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
 .signal .art { width:100%; height:120%; left:50%; }
 .signal .orbit { left:50%; }
 .signal-caption { margin:0 0 8px; justify-content:end; }
 .signal-caption button { width:38px; height:38px; background:var(--surface); }
 .signal-caption div { display:none; }
 .signal-caption { width:auto; }
 .signin-form { border-radius:20px; padding:25px clamp(20px,5vw,36px); }
 .signin-form h1 { margin:0 0 21px; }
 .wordmark { --brand-size:30px; gap:6px; font-size:1.08rem; }
 .choices { gap:6px; }
 .choices label { height:40px; padding:0 8px; gap:7px; }
 .choices select { padding-inline:30px 20px; margin-inline:-30px; }
}
@media(max-width:430px) { .wordmark small{display:none} }
@media(prefers-reduced-motion: reduce) { .submit:active { transform:none; } }
</style>
