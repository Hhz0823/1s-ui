<template>
  <div class="login-page" :class="themeClasses">
    <main class="login-shell">
      <v-card class="login-card" elevation="0">
        <div class="login-header">
          <PanelBrand />
          <h1 class="login-brand">1S-UI <small>SD-WAN</small></h1>
          <p class="login-subtitle">{{ $t('net.workspace') }} · {{ $t('login.title') }}</p>
        </div>

        <v-card-text class="login-form">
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
              type="password"
              required
              autocomplete="current-password"
              density="comfortable"
              prepend-inner-icon="mdi-lock-outline"
            />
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
import SSHLoginHelp from '@/components/SSHLoginHelp.vue'
import { onMounted, ref } from "vue"
import { useLocale, useTheme } from 'vuetify'
import { i18n, languages } from '@/locales'
import { useRouter } from 'vue-router'
import HttpUtil from '@/plugins/httputil'
import ThemePicker from '@/components/ThemePicker.vue'

const locale = useLocale()
const { themeClasses } = useTheme()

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
  if (username.value == '' || password.value == '') return
  loading.value = true
  const response = await HttpUtil.post('api/login', { user: username.value, pass: password.value })
  if (response.success) {
    setTimeout(() => {
      loading.value = false
      router.push('/')
    }, 500)
  } else {
    loading.value = false
  }
}

const changeLocale = (l: any) => {
  locale.current.value = l ?? 'zhHans'
  localStorage.setItem('locale', locale.current.value)
}
</script>

<style scoped>
.login-shell { width: min(100%, 412px); }
.login-card { padding: clamp(20px,4vw,32px); }
.login-header { display:grid; justify-items:center; text-align:center; gap:6px; --brand-size:54px; }
.login-brand { margin:6px 0 0; font-size:1.5rem; letter-spacing:-.04em; font-weight:650; }
.login-brand small { font-size:.75rem; font-weight:550; letter-spacing:.04em; color:var(--ui-link); vertical-align:middle; }
.login-subtitle,.ssh-help { color:rgba(var(--v-theme-on-surface),.72); font-size:.88rem; }
.login-form { padding:26px 0 0; }
.login-btn { min-height:46px; }
.ssh-help { margin-block:18px; }
.ssh-help summary { color:var(--ui-link); width:fit-content; padding:5px 0; }
.login-settings { display:flex; align-items:center; justify-content:space-between; gap:12px; border-top:1px solid var(--ui-separator); padding-top:18px; }
.lang-select { max-width:162px; }
.theme-card { width:min(344px,90vw); padding:14px; }
</style>
