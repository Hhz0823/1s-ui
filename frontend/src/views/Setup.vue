<template>
  <main class="setup-page" :class="themeClasses">
    <SciFiField class="setup-particles" />
    <section class="setup-card">
      <header class="setup-header">
        <SpectrumWave class="setup-art" />
        <div class="brand-block">
          <div class="brand"><PanelBrand />1S-UI</div>
          <p class="brand-sub">{{ $t('desk.unifiedPanel') }}</p>
        </div>
        <div class="setup-preferences">
          <ThemePicker inline/>
          <v-select :model-value="$i18n.locale" :items="languages" :aria-label="$t('ops.language')" class="language" density="compact" hide-details @update:model-value="changeLocale" />
        </div>
      </header>
      <div class="setup-body">
        <v-form ref="form" @submit.prevent="submit">
          <h1>{{ $t('workspace.admin') }}</h1>
          <p class="hint">{{ $t('desk.unifiedPanel') }}</p>
          <v-text-field v-model="username" :label="$t('setup.username')" :rules="usernameRules" autocomplete="username" :disabled="adminCreated || checking" />
          <v-radio-group v-model="authMode" :label="$t('workspace.signIn')" inline :disabled="adminCreated || checking" hide-details>
            <v-radio value="password" :label="$t('setup.password')" />
            <v-radio value="ssh" :label="$t('workspace.noPassword')" />
          </v-radio-group>
          <div v-if="authMode === 'password' && !adminCreated" class="passwords">
            <v-text-field v-model="password" :label="$t('setup.password')" :rules="passwordRules" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" :append-inner-icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'" :disabled="adminCreated || checking" @click:append-inner="showPassword = !showPassword" />
            <v-text-field v-model="confirmPassword" :label="$t('setup.confirmPassword')" :rules="confirmRules" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" :disabled="adminCreated || checking" />
          </div>
          <div v-else-if="authMode === 'ssh'" class="ssh-help"><SSHLoginHelp /></div>
          <details class="role-detail">
            <summary>{{ $t('agent.connectController') }}</summary>
            <v-text-field v-model="controllerURL" :label="$t('setup.controllerAddress')" :hint="$t('setup.controllerHint')" :rules="controllerRules" persistent-hint dir="ltr" class="mt-2" />
            <v-text-field v-if="controllerURL.trim()" v-model="advertisedURL" :label="$t('topo.panelAddress')" :rules="[(v:string)=>!v?.trim() || !!publicPanelUrl(v) || $t('topo.panelError')]" dir="ltr" class="mt-2" />
            <v-checkbox v-if="controllerURL.trim()" v-model="insecure" :label="$t('agent.allowInsecure')" :hint="$t('agent.allowInsecureHint')" persistent-hint />
          </details>
          <v-alert v-if="error" type="warning" variant="tonal" class="mt-3">{{ error }}</v-alert>
          <div class="actions">
            <v-btn v-if="adminCreated" variant="text" @click="router.replace('/')">{{ $t('setup.enterPanel') }}</v-btn>
            <v-spacer/>
            <v-btn type="submit" color="primary" :loading="loading" :disabled="checking || !ready">{{ $t(adminCreated ? 'setup.retrySetup' : 'setup.completeSetup') }}</v-btn>
          </div>
        </v-form>
      </div>
    </section>
  </main>
</template>

<script lang="ts" setup>
import SpectrumWave from '@/components/SpectrumWave.vue'
import SciFiField from '@/components/SciFiField.vue'
import ThemePicker from '@/components/ThemePicker.vue'
import PanelBrand from '@/components/PanelBrand.vue'
import { onMounted, ref } from 'vue'
import SSHLoginHelp from '@/components/SSHLoginHelp.vue'
import { useTheme } from 'vuetify'
import { useRouter } from 'vue-router'
import { i18n, languages, changeLocale } from '@/locales'
import HttpUtil from '@/plugins/httputil'
import { fetchBackendObject, publicPanelUrl } from '@/utils/backend'

const router = useRouter()
const { themeClasses } = useTheme()
const form = ref<{validate: () => Promise<{valid:boolean}>}>()
const ready = ref(false)
const checking = ref(true)
const authMode = ref<'password' | 'ssh'>('password')
const username = ref('')
const password = ref('')
const confirmPassword = ref('')
const controllerURL = ref('')
const advertisedURL = ref(publicPanelUrl())
const insecure = ref(false)
const showPassword = ref(false)
const loading = ref(false)
const adminCreated = ref(false)
const error = ref('')
const { t } = i18n.global
const usernameRules = [(v: string) => { const n = Array.from(v.trim()).length; return (n >= 3 && n <= 64) || t('setup.usernameRule') }]
const passwordRules = [(v: string) => Array.from(v).length >= 8 || t('installFlow.password')]
const confirmRules = [(v: string) => v === password.value || t('setup.confirmRule')]
const controllerRules = [(v: string) => !v.trim() || /^https?:\/\/[^\s]+$/i.test(v.trim()) || t('setup.controllerRule')]

async function submit() {
  if (loading.value || !(await form.value?.validate())?.valid) return
  loading.value = true
  error.value = ''
  try {
    if (!adminCreated.value) {
      const result = await HttpUtil.post('api/setup', {
        username: username.value.trim(),
        authMode: authMode.value,
        password: authMode.value === 'ssh' ? '' : password.value,
        confirmPassword: authMode.value === 'ssh' ? '' : confirmPassword.value,
      })
      if (!result.success) { error.value = result.msg || t('setup.configureFailed'); return }
      adminCreated.value = true
      password.value = confirmPassword.value = ''
    }
    if (controllerURL.value.trim()) {
      await fetchBackendObject('api/agents/connect-local', {
        method: 'POST',
        body: JSON.stringify({
          connect_url: controllerURL.value.trim(),
          public_url: publicPanelUrl(advertisedURL.value),
          insecure: insecure.value,
        }),
      })
    }
    await router.replace('/')
  } catch (cause) { error.value = cause instanceof Error ? cause.message : t('setup.configureFailed') }
  finally { loading.value = false }
}

onMounted(async () => {
  try {
    const status = await fetchBackendObject('api/setup-status')
    if (!status.required) { await router.replace(status.authenticated ? '/' : '/login'); return }
    ready.value = true
  } catch (cause) { error.value = cause instanceof Error ? cause.message : t('setup.configureFailed') }
  finally { checking.value = false }
})
</script>

<style scoped>
.setup-page { position:relative; isolation:isolate; }
.setup-particles { position:fixed; inset:0; z-index:0; opacity:.82; }
.setup-card { position:relative; z-index:1; width:min(100%,660px); overflow:hidden; }
.setup-header,.brand,.actions,.setup-preferences { display:flex; align-items:center; gap:12px; }
.brand-block { display:grid; gap:4px; }
.brand-sub { margin:0; font-size:.82rem; opacity:.78; }
.setup-art { position:absolute; inset:0; z-index:-1; opacity:.85; mask-image:linear-gradient(90deg,transparent 12%,black 40%,black 65%,transparent 86%); }
.setup-header { position:relative; isolation:isolate; background:linear-gradient(120deg,#102339,#11162d); color:white; justify-content:space-between; padding:19px var(--ui-inset); border-bottom:1px solid var(--ui-separator); }
.brand { font-size:1.1rem; font-weight:600; }
.language { width:144px; max-width:152px; background:var(--ui-surface); border-radius:var(--ui-radius-control); color:var(--ui-label); }
@media(max-width:560px) {
  .setup-header {flex-wrap:wrap}
  .setup-art{display:none}
  .setup-preferences {flex:1 0 100%;justify-content:space-between}
  .language {max-width:52%}
  .brand {white-space:nowrap;gap:8px;--brand-size:28px}
}
.setup-body { padding:clamp(18px,4vw,36px); }
h1 { margin:0 0 10px; font-size:clamp(1.45rem,4vw,1.9rem); line-height:1.4; font-weight:600; }
.actions .v-btn { min-height:43px; }
.hint,.role-detail,.ssh-help { color:rgba(var(--v-theme-on-surface),.72); line-height:1.5; }
.role-detail,.passwords,.actions,.ssh-help { margin-top:16px; }
.role-detail{padding:11px 14px;border:1px solid var(--ui-separator);border-radius:var(--ui-radius-control);background:color-mix(in srgb,var(--ui-control) 50%,transparent)}
.role-detail summary { cursor:pointer; font-size:.86rem; font-weight:520; }
.role-detail[open] summary { margin-bottom:8px; }
.hint { margin:0 0 16px; }
.ssh-help { padding:14px; margin-bottom:16px; border-radius:12px; background:rgba(var(--v-theme-on-surface),.045); }
.ssh-help code { display:block; margin-top:6px; overflow-wrap:anywhere; }
@media(min-width:930px) {
  .setup-card { width:min(100%,920px); display:grid; grid-template-columns:minmax(250px,33%) minmax(0,1fr); }
  .setup-card .setup-header { padding:34px; display:flex; flex-direction:column; justify-content:flex-start; align-items:flex-start;
    gap:36px; background:radial-gradient(ellipse at 90% 84%,#182e56,transparent 60%),linear-gradient(150deg,#11243e,#0c1628); }
  .setup-preferences {margin-top:auto; display:grid; gap:10px; width:152px}
  .setup-preferences :deep(.mode-switch .appearance-quick) { width:100%; }
  .setup-preferences :deep(.mode-switch button) { flex:1; width:auto; }
  .setup-header .language {width:152px; flex:0;}
  .setup-header .setup-art { inset:auto 0 14%; height:34%; width:100%; opacity:.92; mask-image:linear-gradient(transparent,#000 37%,#000 76%,transparent); }
  .setup-body { align-self:center; min-height:480px; padding:38px 42px; }
  .brand { font-size:1.42rem; letter-spacing:-.036em; }
}
:root[data-surface=light] .setup-header { background:var(--instrument); color:var(--ui-label) }
@media(prefers-reduced-motion:no-preference) {
  :root:not([data-motion=static]) .setup-body { animation:panel-arrive .2s var(--ui-ease) backwards; }
}
</style>
