<template>
  <main class="setup-page" :class="themeClasses">
    <section class="setup-card">
      <header class="setup-header">
        <SpectrumWave class="setup-art" />
        <div class="brand"><PanelBrand />1S-UI</div>
        <ol class="setup-steps">
          <li v-for="(title,i) in ['workspace.choose','workspace.admin']" :key="title"
            :aria-current="step===i+1 ? 'step' : undefined" :class="{complete:step>i+1}">
            <span><v-icon v-if="step>i+1" icon="mdi-check" size="16"/><template v-else>{{ i+1 }}</template></span>
            {{ $t(title) }}
          </li>
        </ol>
        <div class="setup-preferences">
          <ThemePicker inline/>
          <v-select :model-value="$i18n.locale" :items="languages" :aria-label="$t('ops.language')" class="language" density="compact" hide-details @update:model-value="changeLocale" />
        </div>
      </header>
      <v-progress-linear class="setup-progress" :aria-label="$t(step===1?'workspace.choose':'workspace.admin')" :model-value="step === 1 ? 50 : 100" height="3" color="primary" />
      <div class="setup-body" :key="step">
        <template v-if="step === 1">
          <h1>{{ $t('workspace.choose') }}</h1>
          <fieldset class="mode-list" :aria-label="$t('workspace.choose')" :disabled="checking">
            <label v-for="option in modes" :key="option.value" class="mode-option">
              <span class="mode-icon"><v-icon :icon="option.icon" /></span>
              <span><strong>{{ $t('workspace.' + option.value) }}</strong><small>{{ $t('workspace.' + option.value + 'Hint') }}</small></span>
              <input v-model="mode" type="radio" name="workspace" :value="option.value" :disabled="!canEnable && option.value !== 'standard'">
            </label>
          </fieldset>
          <p v-if="!checking && !canEnable" class="hint">{{ $t('setting.roleResourceBlocked') }}</p>
          <details v-if="mode === 'standard'" class="role-detail">
            <summary>{{ $t('setup.currentRole') }} · {{ $t(normalRole === 'full' ? 'setting.roleFull' : 'setting.roleClient') }}</summary>
            <v-radio-group v-model="normalRole" inline hide-details>
              <v-radio value="full" :disabled="!canEnable" :label="$t('setting.roleFull')" />
              <v-radio value="client" :label="$t('setting.roleClient')" />
            </v-radio-group>
          </details>
          <v-alert v-if="error" type="error" variant="tonal">{{ error }}</v-alert>
          <div class="actions"><v-spacer/><v-btn color="primary" append-icon="mdi-arrow-right" :disabled="checking || !ready" @click="step = 2">{{ $t('setup.next') }}</v-btn></div>
        </template>
        <v-form v-else ref="form" @submit.prevent="submit">
          <h1>{{ $t('workspace.admin') }}</h1>
          <p class="hint">{{ $t('workspace.' + mode) }}</p>
          <v-text-field v-model="username" :label="$t('setup.username')" :rules="usernameRules" autocomplete="username" :disabled="adminCreated" />
          <v-radio-group v-model="authMode" :label="$t('workspace.signIn')" inline :disabled="adminCreated" hide-details>
            <v-radio value="password" :label="$t('setup.password')" />
            <v-radio value="ssh" :label="$t('workspace.noPassword')" />
          </v-radio-group>
          <div v-if="authMode === 'password' && !adminCreated" class="passwords">
            <v-text-field v-model="password" :label="$t('setup.password')" :rules="passwordRules" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" :append-inner-icon="showPassword ? 'mdi-eye-off-outline' : 'mdi-eye-outline'" :disabled="adminCreated" @click:append-inner="showPassword = !showPassword" />
            <v-text-field v-model="confirmPassword" :label="$t('setup.confirmPassword')" :rules="confirmRules" :type="showPassword ? 'text' : 'password'" autocomplete="new-password" :disabled="adminCreated" />
          </div>
          <div v-else-if="authMode === 'ssh'" class="ssh-help"><SSHLoginHelp /></div>
          <template v-if="profile === 'client'">
            <v-text-field v-model="controllerURL" :label="$t('setup.controllerAddress')" :hint="$t('setup.controllerHint')" :rules="controllerRules" persistent-hint dir="ltr" />
            <v-text-field v-if="controllerURL.trim()" v-model="advertisedURL" :label="$t('topo.panelAddress')" :rules="[(v:string)=>!v?.trim() || !!publicPanelUrl(v) || $t('topo.panelError')]" dir="ltr"/>
            <v-checkbox v-if="controllerURL.trim()" v-model="insecure" :label="$t('agent.allowInsecure')" :hint="$t('agent.allowInsecureHint')" persistent-hint />
          </template>
          <v-alert v-if="error" type="warning" variant="tonal">{{ error }}</v-alert>
          <div class="actions">
            <v-btn v-if="!adminCreated" variant="text" :disabled="loading" prepend-icon="mdi-arrow-left" @click="step = 1">{{ $t('setup.back') }}</v-btn>
            <v-btn v-else variant="text" @click="router.replace('/')">{{ $t('setup.enterPanel') }}</v-btn>
            <v-spacer/>
            <v-btn type="submit" color="primary" :loading="loading">{{ $t(adminCreated ? 'setup.retrySetup' : 'setup.completeSetup') }}</v-btn>
          </div>
        </v-form>
      </div>
    </section>
  </main>
</template>

<script lang="ts" setup>
import SpectrumWave from '@/components/SpectrumWave.vue'
import ThemePicker from '@/components/ThemePicker.vue'
import PanelBrand from '@/components/PanelBrand.vue'
import { computed, onMounted, ref } from 'vue'
import SSHLoginHelp from '@/components/SSHLoginHelp.vue'
import { useTheme } from 'vuetify'
import { useRouter } from 'vue-router'
import { i18n, languages, changeLocale } from '@/locales'
import HttpUtil from '@/plugins/httputil'
import { fetchBackendObject, publicPanelUrl } from '@/utils/backend'

const modes = [
  {value:'commerce', icon:'mdi-swap-vertical'},
  {value:'monitor', icon:'mdi-monitor-eye'},
  {value:'standard', icon:'mdi-view-dashboard-outline'},
] as const
const router = useRouter()
const { themeClasses } = useTheme()
const form = ref<{validate: () => Promise<{valid:boolean}>}>()
const step = ref(1)
const mode = ref<typeof modes[number]['value']>('standard')
const normalRole = ref<'client' | 'full'>('client')
const profile = computed(() => mode.value === 'standard' ? normalRole.value : mode.value)
const canEnable = ref(false)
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
        username:username.value.trim(), authMode:authMode.value, profile:profile.value,
        password:authMode.value === 'ssh' ? '' : password.value,
        confirmPassword:authMode.value === 'ssh' ? '' : confirmPassword.value,
      })
      if (!result.success) { error.value = result.msg || t('setup.configureFailed'); return }
      adminCreated.value = true
      password.value = confirmPassword.value = ''
    }
    if (profile.value === 'client' && controllerURL.value.trim()) {
      await fetchBackendObject('api/agents/connect-local', {method:'POST', body:JSON.stringify({
        connect_url:controllerURL.value.trim(), public_url:publicPanelUrl(advertisedURL.value), insecure:insecure.value,
      })})
    }
    await router.replace('/')
  } catch (cause) { error.value = cause instanceof Error ? cause.message : t('setup.configureFailed') }
  finally { loading.value = false }
}

onMounted(async () => {
  try {
    const status = await fetchBackendObject('api/setup-status')
    if (!status.required) { await router.replace(status.authenticated ? '/' : '/login'); return }
    canEnable.value = status.can_enable === true
    normalRole.value = status.profile === 'full' && canEnable.value ? 'full' : 'client'
    if (status.profile === 'monitor' && canEnable.value) mode.value = 'monitor'
    ready.value = true
  } catch (cause) { error.value = cause instanceof Error ? cause.message : t('setup.configureFailed') }
  finally { checking.value = false }
})
</script>

<style scoped>
.setup-card { width:min(100%,660px); overflow:hidden; }
.setup-steps { display:none; }
.setup-header,.brand,.actions,.setup-preferences { display:flex; align-items:center; gap:12px; }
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
h1 { margin:0 0 18px; font-size:clamp(1.45rem,4vw,1.9rem); line-height:1.4; font-weight:600; }
.mode-list { min-width:0; border:0; display:grid; gap:10px; padding:0; margin:0; }
.mode-option { display:grid; grid-template-columns:auto minmax(0,1fr) auto; align-items:center; gap:14px; padding:15px; border:1px solid var(--ui-separator); border-radius:var(--ui-radius-control); cursor:pointer; }
.mode-option:has(:checked),.mode-option:focus-within { border-color:rgb(var(--v-theme-primary)); background:rgba(var(--v-theme-primary),.055); }
.mode-option:has(:disabled) { opacity:.55; cursor:default; }
.mode-option input { width:18px; height:18px; accent-color:rgb(var(--v-theme-primary)); }
.mode-icon {
  background:rgba(var(--v-theme-primary),.1); color:rgb(var(--v-theme-primary));
  display:grid; place-items:center; width:42px; height:42px; border-radius:13px;
}
.mode-option:nth-child(2) .mode-icon { color:var(--violet); background:rgba(var(--v-theme-info),.1); }
.mode-option:nth-child(3) .mode-icon { color:var(--mint); background:rgba(var(--v-theme-success),.1); }
.mode-option:has(:checked) .mode-icon { color:rgb(var(--v-theme-on-primary)); background:var(--ui-link); }
.mode-option:focus-within { outline:2px solid var(--ui-link); outline-offset:2px; }
.actions .v-btn { min-height:43px; }
.mode-option strong,.mode-option small { display:block; }
.mode-option small,.hint,.role-detail,.ssh-help { color:rgba(var(--v-theme-on-surface),.72); line-height:1.5; }
.mode-option small { margin-top:3px; }
.role-detail,.passwords,.actions,.ssh-help { margin-top:16px; }
.role-detail summary { cursor:pointer; }
.hint { margin:0 0 16px; }
.ssh-help { padding:14px; margin-bottom:16px; border-radius:12px; background:rgba(var(--v-theme-on-surface),.045); }
.ssh-help code { display:block; margin-top:6px; overflow-wrap:anywhere; }
@media(min-width:930px) {
  .setup-card { width:min(100%,960px); display:grid; grid-template-columns:minmax(260px,33%) minmax(0,1fr); }
  .setup-card .setup-header { padding:34px; display:flex; flex-direction:column; justify-content:flex-start; align-items:flex-start;
    gap:46px; background:radial-gradient(ellipse at 90% 84%,#182e56,transparent 60%),linear-gradient(150deg,#11243e,#0c1628); }
  .setup-steps { display:grid; list-style:none; gap:24px; padding:0; margin:0; }
  .setup-steps li { display:flex; gap:12px; align-items:center; color:#a4b6ca; font-size:.94rem; }
  .setup-steps li[aria-current] { color:white; font-weight:610; }
  .setup-steps span { display:grid; place-items:center; width:32px; height:32px; flex:none; border:1px solid #9cbce243; border-radius:50%; font-size:.87rem; }
  .setup-steps li[aria-current] span { color:#0b2033; background:#65e3ff; border:0; }
  .setup-steps li.complete span { color:#66f4ce; border-color:currentColor; }
  .setup-preferences {margin-top:auto; display:grid; gap:10px}
  .setup-header .language {width:152px; flex:0;}
  .setup-header .setup-art { inset:auto 0 14%; height:34%; width:100%; opacity:.92; mask-image:linear-gradient(transparent,#000 37%,#000 76%,transparent); }
  .setup-progress { display:none; }
  .setup-body { align-self:center; min-height:524px; padding:38px 42px; }
  .brand { font-size:1.42rem; letter-spacing:-.036em; }
  .mode-option { padding:17px; }
}
:root[data-surface=light] .setup-header { background:var(--instrument); color:var(--ui-label) }
:root[data-surface=light] .setup-steps li { color:var(--ui-secondary) }
:root[data-surface=light] .setup-steps li[aria-current] { color:var(--ui-link) }
:root[data-surface=light] .setup-steps li[aria-current] span { background:var(--ui-accent); color:var(--ui-on-action) }
:root[data-surface=light] .setup-steps li.complete span { color:var(--mint) }
@media(max-width:500px) {
  .mode-option { gap:10px; padding:12px; }
  .mode-icon { width:32px; height:32px; border-radius:10px; font-size:.85rem; }
}
@media(prefers-reduced-motion:no-preference) {
  :root:not([data-motion=static]) .setup-body { animation:panel-arrive .2s var(--ui-ease) backwards; }
}
</style>
