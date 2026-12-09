<template>
  <div class="login-page" :class="themeClasses">
    <div class="login-bg-pattern"></div>
    <main class="login-shell">
      <v-card class="login-card" elevation="0">
        <div class="login-header">
          <span class="ops-brand-mark login-logo"><v-icon icon="mdi-lan-connect" size="29" /></span>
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
              variant="outlined"
              prepend-inner-icon="mdi-account-outline"
              class="login-input"
            />
            <v-text-field
              v-model="password"
              :label="$t('login.password')"
              :rules="passwordRules"
              type="password"
              required
              autocomplete="current-password"
              density="comfortable"
              variant="outlined"
              prepend-inner-icon="mdi-lock-outline"
              class="login-input"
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
            <p>{{ $t('installFlow.sshHint') }}</p><code dir="ltr">{{ sshCommand }}</code>
          </details>

          <div class="login-settings">
            <v-select
              density="comfortable"
              hide-details
              variant="outlined"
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
import { resolveFrontendUrl } from '@/utils/backend'
const sshCommand="/usr/local/s-ui/sui login-link '"+resolveFrontendUrl().replaceAll("'","'\\''")+"'"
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
.ssh-help{padding:10px 0;color:rgb(var(--v-theme-on-surface));font-size:.83rem}.ssh-help summary{cursor:pointer;color:rgb(var(--v-theme-primary))}.ssh-help code{display:block;overflow-wrap:anywhere;margin-top:.5rem}.ssh-help p{margin:.5rem 0}

.login-brand small{font-size:.48em;letter-spacing:.04em;vertical-align:middle;color:rgb(var(--v-theme-primary))}
.login-page {
  min-height: 100vh;
  min-height: 100dvh;
  display: grid;
  place-items: center;
  background: rgb(var(--v-theme-background));
  position: relative;
  overflow: auto;
  padding: 24px;
}

.login-bg-pattern {
  position: fixed;
  inset: 0;
  background:
    linear-gradient(180deg, rgba(var(--v-theme-primary), 0.05), transparent 38%),
    linear-gradient(90deg, rgba(var(--v-theme-on-surface), 0.035) 1px, transparent 1px),
    linear-gradient(180deg, rgba(var(--v-theme-on-surface), 0.035) 1px, transparent 1px);
  background-size: auto, 44px 44px, 44px 44px;
  pointer-events: none;
}

.login-shell {
  position: relative;
  z-index: 1;
  width: min(100%, 420px);
}

.login-card {
  border-radius: 14px !important;
  padding: 32px 34px 28px;
  background: rgba(var(--v-theme-surface), 0.96) !important;
  border: 1px solid rgba(var(--v-theme-on-surface), 0.08) !important;
  box-shadow:
    0 18px 50px rgba(0, 0, 0, 0.08),
    0 2px 8px rgba(0, 0, 0, 0.04) !important;
  overflow: hidden;
}

.login-header {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 0 0 24px;
  gap: 10px;
}

.login-logo {
  --ops-mark-size: 52px;
  border-radius: 13px;
}

.login-brand {
  font-size: 28px;
  line-height: 1;
  font-weight: 700;
  letter-spacing: 0;
  margin: 0;
  color: rgb(var(--v-theme-on-surface));
}

.login-subtitle {
  font-size: 14px;
  opacity: 0.62;
  margin: 0;
}

.login-form {
  padding: 0 !important;
}

.login-input {
  margin-bottom: 14px;
}

.login-btn {
  width: 100%;
  margin-top: 4px;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: 0;
  height: 48px !important;
  border-radius: 8px !important;
}

.login-settings {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-top: 18px;
}

.lang-select {
  flex: 1;
  min-width: 0;
}

.theme-trigger {
  flex: 0 0 48px;
  width: 48px !important;
  height: 48px !important;
  border-radius: 8px !important;
}

.theme-card {
  width: min(420px, calc(100vw - 24px));
  max-height: min(560px, calc(100vh - 80px));
  overflow-y: auto !important;
  padding: 10px;
  border-radius: 8px !important;
}

.login-card :deep(.v-text-field),
.login-card :deep(.v-select) {
  background: transparent !important;
  border: 0 !important;
  box-shadow: none !important;
}

.login-card :deep(.v-field) {
  min-height: 52px;
  border-radius: 8px !important;
  background: rgba(var(--v-theme-surface), 0.92) !important;
  box-shadow: none !important;
}

.login-card :deep(.v-field__outline) {
  --v-field-border-opacity: 0.16;
}

.login-card :deep(.v-field--focused .v-field__outline) {
  --v-field-border-opacity: 0.42;
}

.login-card :deep(.v-input__details) {
  padding-inline: 2px;
}

.login-page:is(.v-theme--ops, .v-theme--opsDark) {
  --app-new-control-bg: rgb(var(--v-theme-surface));
  --app-new-control-border: rgb(var(--v-theme-outline));
  --app-new-control-border-hover: rgb(var(--v-theme-primary));
}

.login-page:is(.v-theme--ops, .v-theme--opsDark) .login-bg-pattern {
  display: none;
}

.login-page:is(.v-theme--ops, .v-theme--opsDark) .login-card {
  border-radius: var(--app-dialog-radius, 24px) !important;
  border-color: var(--app-new-control-border) !important;
  background: rgb(var(--v-theme-surface)) !important;
  box-shadow: var(--ui-shadow) !important;
}

.login-page:is(.v-theme--ops, .v-theme--opsDark) .login-subtitle {
  color: rgb(var(--v-theme-secondary));
  opacity: 1;
}

.login-page:is(.v-theme--ops, .v-theme--opsDark) :deep(.v-field-label) {
  opacity: 1;
  color: rgb(var(--v-theme-secondary)) !important;
}

.login-page:is(.v-theme--ops, .v-theme--opsDark) :deep(.v-field--error .v-field-label) {
  color: rgb(var(--v-theme-error)) !important;
}

.login-page:is(.v-theme--ops, .v-theme--opsDark) .login-btn,
.login-page:is(.v-theme--ops, .v-theme--opsDark) .theme-trigger,
.login-page:is(.v-theme--ops, .v-theme--opsDark) :deep(.v-field) {
  border-radius: var(--app-control-radius, 11px) !important;
}

@media (pointer: coarse) {
  .login-page :deep(.v-field__input) { font-size: 1rem; }
}

@media (max-width: 600px) {
  .login-page {
    padding: 16px;
  }

  .login-shell {
    width: 100%;
  }

  .login-card {
    padding: 28px 22px 22px;
  }
}
</style>
