<template>
  <div class="theme-picker" :class="{ 'theme-picker--compact':compact, 'mode-switch':inline }">
    <div class="appearance-quick" role="group" :aria-label="$t('ops.appearance')">
      <button v-for="choice in quickModes" :key="choice.name" :data-theme="choice.name" type="button" :title="$t(choice.label)" :aria-label="$t(choice.label)" :aria-pressed="active === choice.name" @click="choose(choice.name)">
        <span v-if="!inline" class="mode-preview" aria-hidden="true">
          <i/><svg viewBox="0 0 100 38" preserveAspectRatio="none">
            <path d="M0 32C14 28 20 17 27 20S40 28 50 13S61 1 71 15S84 26 100 5V38H0" fill="currentColor" opacity=".12"/>
            <path d="M0 32C14 28 20 17 27 20S40 28 50 13S61 1 71 15S84 26 100 5" fill="none" stroke="currentColor" stroke-width="2.6"/>
          </svg>
        </span>
        <span class="mode-label"><v-icon :icon="choice.icon" :size="inline ? 17 : 15"/><template v-if="!inline">{{ $t(choice.label) }}</template></span>
      </button>
    </div>
    <v-btn v-if="allowPresets" variant="text" block class="mt-2 theme-more" :append-icon="expanded ? 'mdi-chevron-up' : 'mdi-chevron-down'" :aria-expanded="expanded" @click="expanded=!expanded">{{ $t('setting.themeMore') }}</v-btn>
    <template v-for="group in (allowPresets && expanded ? groups : [])" :key="group.key">
      <div class="theme-picker__label">{{ $t(group.label) }}</div>
      <div class="theme-picker__grid">
        <button
          v-for="th in group.items"
          :key="th.value"
          :data-theme="th.value"
          type="button"
          class="theme-tile"
          :class="{ 'theme-tile--active': active === th.value }"
          :aria-pressed="active === th.value" :title="$t('theme.' + th.value)"
          @click="choose(th.value)"
        >
          <span class="theme-tile__preview" :style="previewStyle(th.value)">
            <span class="theme-tile__bar"></span>
            <span class="theme-tile__card">
              <span class="theme-tile__dot"></span>
              <span class="theme-tile__line"></span>
            </span>
          </span>
          <span class="theme-tile__name">
            <v-icon :icon="th.icon" size="14" />
            <span>{{ $t('theme.' + th.value) }}</span>
          </span>
          <v-icon v-if="active === th.value" class="theme-tile__check" icon="mdi-check-circle" size="16" />
        </button>
      </div>
    </template>
  </div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue'
import { useTheme } from 'vuetify'
import { appearance, setAppearance, systemTheme, themeChoices, themeSwatch } from '@/plugins/themes'

defineProps<{ compact?: boolean; allowPresets?:boolean; inline?:boolean }>()

const theme = useTheme()
const active = computed(() => appearance.theme)

const quickModes = [
  {name:systemTheme, label:'theme.system', icon:'mdi-laptop'},
  {name:'ops', label:'theme.ops', icon:'mdi-white-balance-sunny'},
  {name:'opsDark', label:'theme.dark', icon:'mdi-moon-waning-crescent'},
]
const extraThemes = themeChoices.filter(t => !quickModes.some(q => q.name === t.value))
const expanded = ref(extraThemes.some(t => t.value === active.value))
const groups = [
  { key: 'light', label: 'setting.themeLightGroup', items: extraThemes.filter(t => !t.dark) },
  { key: 'dark', label: 'setting.themeDarkGroup', items: extraThemes.filter(t => t.dark) },
]

const previewStyle = (name: string) => {
  const c = themeSwatch(theme, name)
  return {
    '--tile-bg': c.background,
    '--tile-surface': c.surface,
    '--tile-primary': c.primary,
    '--tile-secondary': c.secondary,
    '--tile-ink': c.ink,
  }
}

const choose = (name: string) => setAppearance('theme', name)
</script>

<style scoped>
.theme-picker:not(.mode-switch) { container-type:inline-size; }
.appearance-quick { display:grid; grid-template-columns:repeat(3,minmax(0,1fr)); gap:9px; max-width:570px; }
.appearance-quick button {
  display:grid; grid-template-columns:minmax(0,1fr); gap:10px; appearance:none; border:1px solid var(--ui-separator); padding:7px 7px 10px;
  border-radius:var(--ui-radius-control); background:var(--ui-surface); cursor:pointer; color:var(--ui-secondary);
  transition:border-color .15s ease,background .15s ease; align-content:start;
}
.appearance-quick button:hover { border-color:var(--ui-link); }
.appearance-quick button[aria-pressed=true] {
  border-color:var(--ui-link); color:var(--ui-link); background:rgba(var(--v-theme-primary),.055);
  box-shadow:0 0 0 1px var(--ui-link);
}
.mode-label { display:flex; align-items:center; justify-content:center; gap:6px; font:560 .84rem/1.3 var(--ui-font); text-wrap:balance; overflow-wrap:anywhere; }
.mode-preview {
  --view:#f4f8ff; --sheet:#fff; color:#265af0; position:relative; display:block;
  border:1px solid #93a6c34f; border-radius:6px; background:var(--view); height:74px; overflow:hidden;
}
.mode-preview i {
  position:absolute; inset:0 75% 0 0;
  background:linear-gradient(currentColor,currentColor) center 16%/50% 6% no-repeat,var(--sheet);
  border-inline-end:1px solid #93a6c33a;
}
.mode-preview i::after { content:""; position:absolute; inset:35% 25% 8%; opacity:.23; background:repeating-linear-gradient(180deg,currentColor 0 2px,transparent 2px 8px); }
.mode-preview svg { position:absolute; width:62%; height:63%; right:6%; bottom:12%; background:var(--sheet); border-radius:3px; }
[data-theme=opsDark] .mode-preview { --view:#060A12; --sheet:#152035; color:#68dbff; }
[data-theme=system] .mode-preview { --view:linear-gradient(90deg,#F5F8FC 50%,#060A12 50%); }
[data-theme=system] .mode-preview svg { --sheet:linear-gradient(90deg,#fff 29%,#152035 29%); color:#669fff; }
.theme-picker--compact .mode-preview { height:44px; }
.theme-picker--compact .mode-label { font-size:.78rem; gap:4px; }
.theme-picker--compact button { padding:5px; gap:6px; }
.mode-switch .appearance-quick { display:flex; width:fit-content; gap:2px; padding:3px; border:1px solid var(--ui-separator); border-radius:11px; background:var(--ui-control); }
.mode-switch button { padding:0; place-content:center; min-height:28px; width:32px; border-radius:7px; color:var(--ui-secondary); border:none; background:none; }
.mode-switch button:hover { color:var(--ui-link); background:rgba(var(--v-theme-primary),.07); }
.mode-switch button[aria-pressed=true] { background:var(--ui-surface); box-shadow:0 1px 4px #08163318; }
@media(max-width:490px) {
  .appearance-quick { gap:6px; }
  .appearance-quick button { padding:5px; }
  .mode-label { font-size:.77rem; flex-direction:column; }
  .mode-preview { height:42px; }
}
@container(max-width:15rem) {
  .appearance-quick { grid-template-columns:minmax(0,1fr); }
  .appearance-quick button { grid-template-columns:60px minmax(0,1fr); align-items:center; }
  .mode-label { flex-direction:row; justify-content:flex-start; }
}
.theme-picker__label {
  margin: 4px 2px 6px;
  font-size: 12px;
  font-weight: 600;
  color: rgba(var(--v-theme-on-surface), 0.6);
}

.theme-picker__label:not(:first-child) {
  margin-top: 12px;
}

.theme-picker__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(112px, 1fr));
  gap: 8px;
}

.theme-tile {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 6px;
  border: 1px solid rgba(var(--v-theme-on-surface), 0.1);
  border-radius: var(--app-control-radius, 10px);
  background: rgb(var(--v-theme-surface));
  color: rgb(var(--v-theme-on-surface));
  font: inherit;
  text-align: start;
  cursor: pointer;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.theme-tile:hover {
  border-color: rgba(var(--v-theme-primary), 0.45);
}

.theme-tile:focus-visible {
  outline: 2px solid rgb(var(--v-theme-primary));
  outline-offset: 1px;
}

.theme-tile--active {
  border-color: rgb(var(--v-theme-primary));
  box-shadow: 0 0 0 1px rgb(var(--v-theme-primary));
}

.theme-tile__preview {
  position: relative;
  display: block;
  height: 46px;
  overflow: hidden;
  border-radius: calc(var(--app-control-radius, 10px) - 3px);
  background: var(--tile-bg);
  border: 1px solid rgba(128, 128, 128, 0.18);
}

.theme-tile__bar {
  position: absolute;
  inset: 0 auto 0 0;
  width: 18%;
  background: var(--tile-surface);
  border-inline-end: 1px solid rgba(128, 128, 128, 0.18);
}

.theme-tile__card {
  position: absolute;
  inset: 8px 8px 8px 26%;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 6px;
  border-radius: 4px;
  background: var(--tile-surface);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.12);
}

.theme-tile__dot {
  flex: 0 0 auto;
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: var(--tile-primary);
}

.theme-tile__line {
  flex: 1 1 auto;
  height: 4px;
  border-radius: 2px;
  background: var(--tile-ink);
  opacity: 0.35;
  box-shadow: 0 -6px 0 -1px var(--tile-secondary);
}

.theme-tile__name {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  font-size: 12.5px;
  font-weight: 500;
}

.theme-tile__name span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.theme-tile--active .theme-tile__name {
  color: rgb(var(--v-theme-primary));
}

.theme-tile__check {
  position: absolute;
  top: 2px;
  right: 2px;
  color: rgb(var(--v-theme-primary));
  background: rgb(var(--v-theme-surface));
  border-radius: 50%;
}

.theme-picker--compact .theme-picker__grid {
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
}

.theme-picker--compact .theme-tile__preview {
  height: 34px;
}

.theme-picker--compact .theme-tile__card {
  inset: 6px 6px 6px 26%;
}

.theme-picker--compact .theme-tile__name {
  font-size: 12px;
}
</style>
