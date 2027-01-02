<template>
  <div class="theme-settings">
    <div class="text-subtitle-2 font-weight-bold mb-3" style="letter-spacing: 0.02em;">{{ $t('setting.themeSection') }}</div>
    <div class="theme-settings__hint">{{ $t('setting.themeHint') }}</div>
    <theme-picker allow-presets />

    <v-row class="mt-3">
      <template v-if="appearance.theme === systemTheme">
        <v-col cols="12" sm="6" md="4">
          <v-select
            :model-value="appearance.themeLight"
            :items="lightItems"
            :label="$t('setting.themeSystemLight')"
            hide-details
            @update:model-value="(v: string) => setAppearance('themeLight', v)"
          ></v-select>
        </v-col>
        <v-col cols="12" sm="6" md="4">
          <v-select
            :model-value="appearance.themeDark"
            :items="darkItems"
            :label="$t('setting.themeSystemDark')"
            hide-details
            @update:model-value="(v: string) => setAppearance('themeDark', v)"
          ></v-select>
        </v-col>
      </template>

      <v-col cols="12" md="8">
        <div class="ui-choice-field">
          <div class="ui-choice-label">{{ $t('setting.themeAccent') }}</div>
          <div class="accent-row">
            <button
              v-for="color in accentChoices"
              :key="color || 'theme'" :aria-pressed="appearance.accent === color" :aria-label="color || $t('setting.themeAccentAuto')"
              type="button"
              class="accent-swatch"
              :class="{ 'accent-swatch--active': appearance.accent === color, 'accent-swatch--auto': !color }"
              :style="color ? { background: color } : undefined"
              :title="color || $t('setting.themeAccentAuto')"
              @click="setAppearance('accent', color)"
            >
              <v-icon v-if="!color" icon="mdi-palette-swatch-outline" size="16" />
              <v-icon v-else-if="appearance.accent === color" icon="mdi-check" size="16" :color="onAccent(color)" />
            </button>
            <label
              class="accent-swatch accent-swatch--custom"
              :class="{ 'accent-swatch--active': customAccent }"
              :style="customAccent ? { background: appearance.accent } : undefined"
              :title="$t('setting.themeAccentCustom')"
            >
              <v-icon :icon="customAccent ? 'mdi-check' : 'mdi-eyedropper-variant'" size="16" :color="customAccent ? onAccent(appearance.accent) : undefined" />
              <input
                type="color"
                :value="appearance.accent || '#2563eb'"
                @input="(e) => setAppearance('accent', (e.target as HTMLInputElement).value.toUpperCase())"
              />
            </label>
          </div>
        </div>
      </v-col>

      <v-col cols="12" sm="6" md="4">
        <ChoiceField :model-value="appearance.radius" :label="$t('setting.uiRadius')" :options="radiusOptions"
          @update:model-value="setAppearance('radius', $event)" />
      </v-col>
      <v-col cols="12" sm="6" md="4">
        <ChoiceField :model-value="appearance.motion" :label="t('fleet.motion.title')" :options="motionOptions"
          @update:model-value="setAppearance('motion', $event)" />
      </v-col>
      <v-col cols="12" sm="6" md="4" class="d-flex align-end">
        <v-select class="start-page" :model-value="nav.home" :items="startPages" :label="t('fleet.homePage')"
          prepend-inner-icon="mdi-home-outline" hide-details @update:model-value="nav.setHome"/>
      </v-col>
    </v-row>
    <details class="mobile-shortcuts">
      <summary><v-icon icon="mdi-monitor-cellphone" size="20" />{{ t('fleet.mobileDock') }}<v-icon icon="mdi-chevron-down" size="18"/></summary>
      <p>{{ t('fleet.dockHint') }}</p>
      <div class="shortcut-fields">
        <v-select v-for="(slot,i) in nav.dock" :key="i" :label="t('fleet.slot',{n:i+1})" :model-value="slot.path"
          :prepend-inner-icon="slot.icon" :items="dockOptions" hide-details @update:model-value="nav.setDock(i,$event)"/>
      </div>
      <v-btn v-if="nav.dockChanged" class="mt-2" variant="text" color="primary" size="small" prepend-icon="mdi-refresh" @click="nav.resetDock">{{ t('fleet.resetDock') }}</v-btn>
    </details>
  </div>
</template>

<script lang="ts" setup>
import { useNavigation } from '@/layouts/default/menu'
import ChoiceField from '@/components/ChoiceField.vue'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ThemePicker from '@/components/ThemePicker.vue'
import { onAccent, accentChoices, appearance, setAppearance, systemTheme, themeChoices } from '@/plugins/themes'

const { t } = useI18n()

const nav = useNavigation()
const startPages = computed(() => [
  { value:'', title:t('fleet.homeDefault') },
  ...nav.value.groups.flatMap(g => g.items.map(i => ({value:i.path, title:t(i.title)}))),
])

const dockOptions = computed(() => startPages.value.filter(item => item.value && item.value !== '/settings'))
const lightItems = computed(() => themeChoices.filter(th => !th.dark).map(th => ({ value: th.value, title: t('theme.' + th.value) })))
const darkItems = computed(() => themeChoices.filter(th => th.dark).map(th => ({ value: th.value, title: t('theme.' + th.value) })))
const customAccent = computed(() => appearance.accent !== '' && !accentChoices.includes(appearance.accent))

const motionOptions = computed(() => ['auto','vivid','static'].map(value => ({value, title:t('fleet.motion.' + value)})))
const radiusOptions = computed(() => [
  { value: 'auto', title: t('setting.uiRadiusAuto') },
  { value: 'sharp', title: t('setting.uiRadiusSharp') },
  { value: 'round', title: t('setting.uiRadiusRound') },
])
</script>

<style scoped>
.mobile-shortcuts { margin-top:20px; border-top:1px solid var(--ui-separator); padding-top:10px; }
.mobile-shortcuts summary { display:flex;align-items:center;gap:9px;cursor:pointer;min-height:42px;font-weight:550;font-size:.9rem; }
.mobile-shortcuts summary::-webkit-details-marker{display:none}
.mobile-shortcuts summary .v-icon:last-child {margin-inline-start:auto}
.mobile-shortcuts[open] summary .v-icon:last-child {transform:rotate(180deg)}
.mobile-shortcuts p {color:var(--ui-secondary);font-size:.83rem;margin:2px 0 14px}
.shortcut-fields {display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,195px),1fr));gap:12px}
.theme-settings {
  margin-bottom: 20px;
  padding-bottom: 16px;
  border-bottom: 1px solid rgba(var(--v-theme-on-surface), 0.08);
}

.theme-settings__hint {
  margin: -8px 0 10px;
  font-size: 12px;
  color: rgba(var(--v-theme-on-surface), 0.55);
}

.accent-row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.accent-swatch {
  position: relative;
  display: inline-grid;
  place-items: center;
  width: 30px;
  height: 30px;
  border: 2px solid rgb(var(--v-theme-surface));
  border-radius: 50%;
  box-shadow: 0 0 0 1px rgba(var(--v-theme-on-surface), 0.16);
  cursor: pointer;
  transition: transform 0.12s ease, box-shadow 0.12s ease;
}

.accent-swatch:hover {
  transform: scale(1.08);
}

.accent-swatch--active {
  box-shadow: 0 0 0 2px rgb(var(--v-theme-on-surface));
}

.accent-swatch--auto,
.accent-swatch--custom {
  background: rgba(var(--v-theme-on-surface), 0.06);
  color: rgba(var(--v-theme-on-surface), 0.72);
}

.accent-swatch--custom input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
</style>
