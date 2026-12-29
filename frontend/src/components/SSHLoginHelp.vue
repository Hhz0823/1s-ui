<template>
  <div class="ssh-instructions">
    <template v-if="tunnel"><p>{{ tunnelLabel || $t('workspace.tunnel') }}</p><code dir="ltr">{{ tunnel }}</code></template>
    <p>{{ help || $t('workspace.sshHelp') }}</p>
    <code dir="ltr">{{ command }}</code>
  </div>
</template>
<script setup lang="ts">
import { resolveFrontendUrl } from '@/utils/backend'
defineProps<{help?: string, tunnelLabel?: string}>()
const url = new URL(resolveFrontendUrl())
const remoteHTTP = url.protocol === 'http:' && !['localhost', '[::1]'].includes(url.hostname) && !/^127\.\d+\.\d+\.\d+$/.test(url.hostname)
const tunnel = remoteHTTP ? `ssh -o ExitOnForwardFailure=yes -L 127.0.0.1:22095:127.0.0.1:${url.port || 80} root@${url.hostname.replace(/^\[|\]$/g, '')}` : ''
if (remoteHTTP) url.host = '127.0.0.1:22095'
const command = "/usr/local/s-ui/sui login-link '" + url.href.replaceAll("'", "'\\''") + "'"
</script>
<style scoped>
.ssh-instructions p { margin-block:8px 4px; }
.ssh-instructions code { display:block; overflow-wrap:anywhere; text-align:start; }
</style>
