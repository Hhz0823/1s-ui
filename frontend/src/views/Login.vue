<template>
  <div class="login-page" :class="themeClasses">
    <main class="login-shell">
      <v-card class="login-card" elevation="0">
        <header class="login-header">
          <div class="wordmark"><PanelBrand />1S-UI</div>
          <small dir="ltr">SD-WAN &nbsp; / &nbsp; v{{ version }}</small>
          <FleetGlobe decorative />
        </header>
        <v-card-text class="login-form">
          <h1>{{ $t('net.workspace') }}</h1>
          <v-form @submit.prevent="login" ref="form">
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
              v-model="$i18n.locale"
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
import FleetGlobe from '@/components/monitor/FleetGlobe.vue'
import SSHLoginHelp from '@/components/SSHLoginHelp.vue'
import { onMounted, ref } from "vue"
import { useLocale, useTheme } from 'vuetify'
import { i18n, languages } from '@/locales'
import { useRouter } from 'vue-router'
import HttpUtil from '@/plugins/httputil'
import ThemePicker from '@/components/ThemePicker.vue'

const locale = useLocale()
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
  const response = await HttpUtil.post('api/login', { user: username.value, pass: password.value })
  if (response.success) await router.push('/')
  loading.value = false
}

const changeLocale = (l: any) => {
  locale.current.value = l ?? 'zhHans'
  localStorage.setItem('locale', locale.current.value)
}
</script>

<style scoped>
.login-shell { width:min(100%,920px); box-shadow:0 25px 100px #102b5412; border-radius:var(--app-dialog-radius); }
.login-card { display:grid; grid-template-columns:1fr 1fr; overflow:hidden; }
.login-header { position:relative; overflow:hidden; color:white; padding:clamp(24px,3vw,42px); background:radial-gradient(ellipse at bottom,#1453a2,transparent 68%),linear-gradient(115deg,#101a39,#0b244d); }
.login-header .wordmark { display:flex; align-items:center; gap:12px; font-size:1.65rem; font-weight:700; letter-spacing:-.03em; --brand-size:42px; }
.login-header small { display:block; font-size:.745rem; font-weight:500; letter-spacing:.12em; color:#c2dbff; margin-top:14px; }
.login-header .earth { position:absolute; inset:22% -15% 0; mask-image:linear-gradient(transparent,#000 12%); }
.ssh-help { color:rgba(var(--v-theme-on-surface),.72); font-size:.88rem; }
.login-form { padding:clamp(30px,4vw,54px); align-self:center; }
.login-form h1 { font-size:1.66rem; line-height:1.45; font-weight:650; letter-spacing:-.03em; margin:0 0 26px; }
.login-form :deep(.v-field) { border:1px solid var(--ui-separator); }
.login-form :deep(.v-field__append-inner) { align-items:center; padding-block:0; }
.login-btn { min-height:46px; }
.ssh-help { margin-block:18px; }
.ssh-help summary { color:var(--ui-link); width:fit-content; padding:5px 0; }
.login-settings { display:flex; align-items:center; justify-content:space-between; gap:12px; border-top:1px solid var(--ui-separator); padding-top:18px; }
.lang-select { max-width:162px; }
.theme-card { width:min(344px,90vw); padding:14px; }
@media(max-width:780px){
  .login-shell { width:min(100%,430px); }
  .login-card { grid-template-columns:minmax(0,1fr); }
  .login-header { padding:22px 20px; }
  .login-header .wordmark { font-size:1.3rem; --brand-size:32px; gap:9px; }
  .login-header small { font-size:.66rem; }
  .login-header .earth { inset:0 -4% 0 45%; }
  .login-form { padding:24px 20px; }
  .login-form h1 { font-size:1.35rem; margin-bottom:19px; }
}
</style>
