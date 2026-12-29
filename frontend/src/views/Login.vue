<template>
  <div class="login-page" :class="themeClasses">
    <main class="login-shell">
      <v-card class="login-card" elevation="0">
        <header class="login-header">
          <div class="wordmark"><PanelBrand />1S-UI</div>
          <small dir="ltr">v{{ version }}</small>
          <div class="login-art"><SpectrumWave/></div>
          <div class="login-footer">
            <span dir="ltr">sing-box <i/> Xray-core</span>
            <button type="button" :aria-label="$t(appearance.motion==='static'?'fleet.motion.play':'fleet.motion.pause')"
              @click="setAppearance('motion', appearance.motion==='static'?'auto':'static')">
              <v-icon :icon="appearance.motion==='static'?'mdi-play':'mdi-pause'" size="16"/>
            </button>
          </div>
        </header>
        <v-card-text class="login-form">
          <h1>{{ $t('fleet.pulse.auth') }}</h1>
          <v-form @submit.prevent="login">
            <v-text-field
              v-model="username"
              :label="$t('login.username')"
              :rules="usernameRules"
              required
              autocomplete="username"
              density="comfortable"
              prepend-inner-icon="mdi-account-outline"
            />
            <v-text-field
              v-model="password"
              :label="$t('login.password')"
              :rules="passwordRules"
              :type="showPassword ? 'text':'password'"
              required
              autocomplete="current-password"
              density="comfortable"
              prepend-inner-icon="mdi-lock-outline"
            >
              <template #append-inner>
                <v-btn type="button" :icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'" variant="text" size="small"
                  :aria-pressed="showPassword" :aria-label="$t('atlas.password')" @click.stop="showPassword=!showPassword" />
              </template>
            </v-text-field>
            <v-btn
              :loading="loading"
              type="submit"
              color="primary"
              block
              size="large"
              class="login-btn"
            >
              {{ $t('pages.login') }}
            </v-btn>
          </v-form>
          <details class="ssh-help">
            <summary><v-icon icon="mdi-key-outline" size="16"/> {{ $t('installFlow.sshOnly') }}</summary>
            <SSHLoginHelp />
          </details>

          <div class="login-settings">
            <v-select
              density="comfortable"
              hide-details
              :items="languages"
              :model-value="$i18n.locale"
              @update:modelValue="changeLocale"
              class="lang-select"
              :aria-label="$t('ops.language')"
            />
            <v-menu location="bottom end" :close-on-content-click="false">
              <template v-slot:activator="{ props }">
                <v-btn
                  icon="mdi-palette-outline"
                  variant="outlined"
                  color="primary"
                  class="theme-trigger"
                  v-bind="props"
                  :aria-label="$t('ops.appearance')"
                />
              </template>
              <v-card class="theme-card" elevation="8">
                <theme-picker compact allow-presets />
              </v-card>
            </v-menu>
          </div>
        </v-card-text>
      </v-card>
    </main>
  </div>
</template>

<script lang="ts" setup>
import PanelBrand from '@/components/PanelBrand.vue'
import SpectrumWave from '@/components/SpectrumWave.vue'
import { appearance, setAppearance } from '@/plugins/themes'
import SSHLoginHelp from '@/components/SSHLoginHelp.vue'
import { onMounted, ref } from "vue"
import { useTheme } from 'vuetify'
import { i18n, languages, changeLocale } from '@/locales'
import { useRouter } from 'vue-router'
import HttpUtil from '@/plugins/httputil'
import ThemePicker from '@/components/ThemePicker.vue'

const { themeClasses } = useTheme()
const version = __APP_VERSION__
const showPassword = ref(false)

const username = ref('')
const usernameRules = [
  (value: string) => {
    if (value?.length > 0) return true
    return i18n.global.t('login.unRules')
  },
]

const password = ref('')
const passwordRules = [
  (value: string) => {
    if (value?.length > 0) return true
    return i18n.global.t('login.pwRules')
  },
]

const loading = ref(false)
const router = useRouter()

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

const login = async () => {
  if (loading.value || username.value == '' || password.value == '') return
  loading.value = true
  try {
    const response = await HttpUtil.post('api/login', { user: username.value, pass: password.value })
    if (response.success) await router.push('/')
  } finally { loading.value = false }
}
</script>

<style scoped>
.login-page {
  position:relative; isolation:isolate; background:radial-gradient(ellipse at 17% 22%,rgba(var(--v-theme-primary),.09),transparent 48%),
    radial-gradient(ellipse at 85% 85%,#905bf311, transparent 56%),var(--ui-bg);
}
.login-page::before { content:''; inset:0; z-index:-1; position:absolute;
  background-image:radial-gradient(rgba(var(--v-theme-on-background),.16) .75px,transparent .85px);
  background-size:24px 24px; mask-image:radial-gradient(ellipse,black,transparent 74%); }
.login-shell { width:min(100%,966px); box-shadow:0 28px 98px #0517311c; border-radius:var(--app-dialog-radius); }
.login-card { display:grid; grid-template-columns:1.1fr 1fr; overflow:hidden; }
.login-header { position:relative; isolation:isolate; overflow:hidden; color:white; padding:clamp(24px,3.2vw,44px);
  background:radial-gradient(ellipse at 30% 10%,#153451,transparent 66%),linear-gradient(140deg,#0e1a2e,#0c1530 72%,#191739); }
.login-header .wordmark { display:flex; align-items:center; gap:13px; font-size:1.88rem; font-weight:680; letter-spacing:-.032em; --brand-size:45px; }
.login-header small { display:block; width:fit-content; font:500 .78rem ui-monospace,monospace; letter-spacing:.035em; color:#bbcfeb; margin-top:13px; }
.login-art { position:absolute; inset:16% -19% 9%; z-index:-1; transform:rotate(-13deg); }
.login-footer { position:absolute; inset:auto 0 0; padding:0 8% 6%; display:flex; align-items:center; justify-content:space-between; }
.login-footer span { display:flex; gap:11px; align-items:center; font-weight:510; color:#d2e2fc; font-size:.83rem; letter-spacing:.028em; }
.login-footer span > i { width:24px; height:1px; background:linear-gradient(90deg,#54e2d9,#9b8dff); }
.login-footer button { border-radius:50%; display:grid; place-items:center; width:36px; height:36px; border:1px solid #b6cbef38; }
.login-form { min-width:0; padding:clamp(30px,4.4vw,56px); align-self:center; }
.login-form h1 { font-size:1.68rem; line-height:1.45; font-weight:650; letter-spacing:-.026em; margin:0 0 26px; }
.login-form :deep(.v-field) { border:1px solid var(--ui-separator); }
.login-form :deep(.v-field__append-inner) { align-items:center; padding-block:0; }
.login-btn { min-height:46px; letter-spacing:0; font-size:1rem; font-weight:620; }
.ssh-help { color:var(--ui-secondary); font-size:.86rem; margin-block:18px; }
.ssh-help summary { color:var(--ui-link); width:fit-content; padding:5px 0; }
.login-settings { display:flex; align-items:center; justify-content:space-between; gap:12px; border-top:1px solid var(--ui-separator); padding-top:18px; }
.lang-select { max-width:162px; }
.theme-card { width:min(344px,90vw); padding:14px; }
@media(prefers-reduced-motion:reduce){ .login-footer button{display:none} }
@media(max-width:780px){
  .login-shell { width:min(100%,430px); }
  .login-card { grid-template-columns:minmax(0,1fr); }
  .login-header { padding:22px 20px; min-height:122px; }
  .login-header .wordmark { font-size:1.3rem; --brand-size:32px; gap:9px; }
  .login-header small { font-size:.66rem; }
  .login-art { inset:3% -22% -23% 15%; transform:rotate(-14deg); mask-image:linear-gradient(90deg,transparent,#000 45%); }
  [dir=rtl] .login-art { inset:3% 15% -23% -22%; transform:scaleX(-1) rotate(-14deg); }
  .login-footer { padding:0 14px 10px; inset-block-start:10px; inset-block-end:auto; justify-content:end; }
  .login-footer span { display:none; }
  .login-form { padding:24px 20px; }
  .login-form h1 { font-size:1.35rem; margin-bottom:19px; }
  .login-form :deep(input) { font-size:16px; }
}
</style>
