<template>
  <div class="ui-choice-field" role="radiogroup" :aria-label="label">
    <div class="ui-choice-label">{{ label }}</div>
    <div class="choices">
      <label v-for="option in options" :key="option.value">
        <input v-model="selected" :name="name" type="radio" :value="option.value" />
        {{ option.title }}
      </label>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'

defineProps<{ label: string, options: { title: string, value: string }[] }>()
const selected = defineModel<string>({ required: true })
const name = useId()
</script>

<style scoped>
.choices { display:flex; flex-wrap:wrap; gap:3px; padding:3px; border-radius:var(--ui-radius-control); background:rgba(var(--v-theme-on-surface),.06); }
label {
  position:relative; display:grid; place-items:center; flex:1 1 52px; min-height:34px;
  padding:5px; cursor:pointer; color:var(--ops-muted); text-align:center;
  font-size:.83rem; line-height:1.35; overflow-wrap:anywhere; border-radius:calc(var(--ui-radius-control) * .75);
}
input { position:absolute; inset:0; margin:0; width:100%; height:100%; opacity:0; cursor:inherit; }
label:has(:checked) { background:var(--ui-segment-fill); box-shadow:var(--ui-segment-shadow); color:var(--ui-link); font-weight:550; }
label:has(:focus-visible) { outline:2px solid var(--ui-link); }
@media(pointer:coarse) { label { min-height:44px; } }
@media(forced-colors:active) { label:has(:checked) { border:2px solid Highlight; } }
</style>
