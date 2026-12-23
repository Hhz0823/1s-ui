<template>
  <span class="panel-logo" aria-hidden="true">
    <svg viewBox="0 0 36 36" fill="none">
      <path d="m9 23 9-14 9 14H9Z" stroke="currentColor" stroke-width="2.2" stroke-linejoin="round"/>
      <g stroke="var(--ui-accent)" stroke-width="1.5" fill="currentColor">
        <circle cx="18" cy="9.5" r="4.1"/><circle cx="9" cy="23.5" r="4.1"/><circle cx="27" cy="23.5" r="4.1"/>
      </g>
    </svg>
  </span>
</template>

<style scoped>
.panel-logo { display:inline-flex; width:var(--brand-size,34px); aspect-ratio:1; flex-shrink:0; border-radius:30%; color:var(--ui-on-action); background:linear-gradient(140deg,color-mix(in srgb,var(--ui-accent) 72%,#50cbef),var(--ui-accent) 58%,color-mix(in srgb,var(--ui-accent) 80%,#564ee7)); }
.panel-logo svg { width:100%; }
</style>
