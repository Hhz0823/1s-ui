<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Bot, Check, Copy, Eye, EyeOff, KeyRound, Plug, RefreshCw, Shield, Sparkles, Terminal, Trash2, Wrench } from '@lucide/vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { copyText } from '@/utils/clipboard'
import { desk, message, type MCPAgentStatus, type MCPStatusView, type MCPTestResult } from './native'

const emit = defineEmits<{ status: [running: boolean] }>()

const state = ref<MCPStatusView>()
const portInput = ref(18765)
const showToken = ref(false)
const busy = ref(false)
const agentBusy = ref('')
const testing = ref(false)
const testResult = ref<MCPTestResult>()
const error = ref('')
const notice = ref('')
const snippetTab = ref<'http' | 'stdio' | 'codex'>('http')

const prompts = [
  '查看我所有服务器的延迟、丢包和资源告警，列出最需要处理的几台',
  '检查我的服务器列表，对已连 SSH 但未安装面板的节点一键部署 1S-UI 并开启 BBR',
  '为 1 号服务器创建临时 SSH 面板隧道链接，方便我直接打开配置代理节点',
]

const detectedCount = computed(() => state.value?.agents?.filter(a => a.detected).length ?? 0)
const configuredCount = computed(() => state.value?.agents?.filter(a => a.configured && a.up_to_date).length ?? 0)
const needsSyncCount = computed(() => state.value?.agents?.filter(a => a.needs_sync).length ?? 0)
const maskedToken = computed(() => {
  const t = state.value?.token || ''
  if (!t) return '—'
  return showToken.value ? t : `${t.slice(0, 12)}••••••••••••${t.slice(-4)}`
})

const genericSnippet = computed(() => {
  const s = state.value
  if (!s) return ''
  if (snippetTab.value === 'codex') {
    return `[mcp_servers.1s-ui]\ncommand = ${JSON.stringify(s.executable)}\nargs = ["--mcp-stdio"]`
  }
  if (snippetTab.value === 'stdio') {
    return JSON.stringify({
      mcpServers: {
        '1s-ui': {
          command: s.executable,
          args: ['--mcp-stdio'],
        },
      },
    }, null, 2)
  }
  return JSON.stringify({
    mcpServers: {
      '1s-ui': {
        type: 'http',
        url: s.endpoint,
        headers: {
          Authorization: `Bearer ${s.token}`,
        },
      },
    },
  }, null, 2)
})

function applyState(next: MCPStatusView) {
  state.value = next
  portInput.value = next.port || 18765
  emit('status', !!next.running)
}

async function load() {
  if (!desk().MCPStatus) return
  error.value = ''
  try {
    applyState(await desk().MCPStatus!())
  } catch (e) {
    error.value = message(e)
  }
}

async function updateConfig(patch: { enabled?: boolean, port?: number, allow_write?: boolean, rotate_token?: boolean }, toastText?: string) {
  if (!desk().ConfigureMCP || busy.value) return
  busy.value = true
  error.value = ''
  testResult.value = undefined
  try {
    const next = await desk().ConfigureMCP!(patch)
    applyState(next)
    if (toastText) notice.value = toastText
  } catch (e) {
    error.value = message(e)
    await load()
  } finally {
    busy.value = false
  }
}

async function savePort() {
  const port = Number(portInput.value)
  if (!Number.isInteger(port) || port < 1024 || port > 65535) {
    error.value = '端口须为 1024 到 65535 之间的整数'
    return
  }
  await updateConfig({ port }, `监听端口已更新为 ${port}`)
}

async function rotateToken() {
  if (!await desk().Confirm('轮换 AI MCP 密钥后，使用 HTTP 方式连接的 AI Agent 需要重新同步配置。继续？')) return
  await updateConfig({ rotate_token: true }, '已生成新的 MCP 访问密钥')
}

async function runTest() {
  if (!desk().TestMCP || testing.value) return
  testing.value = true
  error.value = ''
  try {
    testResult.value = await desk().TestMCP!()
  } catch (e) {
    testResult.value = { ok: false, protocol_version: '', server_name: '', tool_count: 0, latency_ms: 0, message: message(e) }
  } finally {
    testing.value = false
  }
}

async function toggleWritePermission(allowWrite: boolean) {
  if (!state.value || state.value.allow_write === allowWrite) return
  if (allowWrite) {
    const ok = await desk().Confirm('开启写权限后，已授权的 AI Agent 将可以登记服务器、通过 SSH 一键部署 1S-UI、创建临时面板隧道及暂停/恢复采集。确认开启？')
    if (!ok) return
  }
  await updateConfig(
    { allow_write: allowWrite },
    allowWrite ? '已开启控制与 SSH 部署权限' : '已切换为只读监控模式',
  )
}

function onPermKeydown(e: KeyboardEvent, currentAllowWrite: boolean) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowRight' || e.key === 'ArrowUp' || e.key === 'ArrowLeft') {
    e.preventDefault()
    void toggleWritePermission(!currentAllowWrite)
  }
}

async function configureAgent(id: string, action: 'install' | 'remove', label?: string) {
  if (!desk().ConfigureMCPAgent || agentBusy.value) return
  if (action === 'remove' && !await desk().Confirm(`从 ${label || id} 的配置文件中移除 1S-UI MCP？其他 MCP 配置会原样保留。`)) return
  const wasRunning = !!state.value?.running
  agentBusy.value = id
  error.value = ''
  try {
    const next = await desk().ConfigureMCPAgent!(id, action)
    applyState(next)
    const startedNote = action === 'install' && !wasRunning && next.running ? '，并已自动启动本地回环 MCP 服务' : ''
    if (id === 'all_detected') notice.value = `已为所有检测到的 AI Agent 写入 1S-UI MCP 配置${startedNote}，重启或刷新 Agent 即可生效`
    else if (id === 'sync_configured') notice.value = `已同步所有已配置 AI Agent 的连接参数${startedNote}`
    else notice.value = action === 'install' ? `已为 ${label || id} 配置 1S-UI MCP${startedNote}（如已打开请刷新或重启该客户端）` : `已从 ${label || id} 移除 1S-UI MCP`
  } catch (e) {
    error.value = message(e)
  } finally {
    agentBusy.value = ''
  }
}

async function copy(text: string, label: string) {
  try {
    await copyText(text)
    notice.value = `${label}已复制`
  } catch {
    error.value = '复制失败，请检查剪贴板权限'
  }
}

function agentStateLabel(a: MCPAgentStatus) {
  if (a.configured && a.up_to_date) return '已就绪'
  if (a.needs_sync) return '需同步'
  if (a.detected) return '已检测到'
  return '未检测到目录'
}

function formatTime(unix: number) {
  return new Date(unix * 1000).toLocaleTimeString([], { hourCycle: 'h23' })
}

onMounted(load)
</script>

<template>
  <section class="mcp-page">
    <header class="topline">
      <div>
        <h1>AI MCP 控制台</h1>
        <p>本地回环 MCP 服务（Streamable HTTP + 内置 Stdio 桥接），让 AI Agent 直接巡检服务器、排查告警或一键部署。</p>
      </div>
      <div class="top-tools">
        <Button variant="outline" :disabled="busy||testing||!state?.running" @click="runTest">
          <Sparkles :size="15"/>{{ testing ? '自检中…' : '自检测试' }}
        </Button>
        <Button variant="outline" size="icon" aria-label="刷新状态" title="刷新状态" :disabled="busy" @click="load">
          <RefreshCw :size="15"/>
        </Button>
        <Button :variant="state?.running?'outline':'default'" :disabled="busy||!state" @click="updateConfig({ enabled: !state?.running }, state?.running ? 'AI MCP 服务已停止' : 'AI MCP 服务已启动')">
          <Plug :size="15"/>{{ state?.running ? '停止服务' : '启用 MCP 服务' }}
        </Button>
      </div>
    </header>

    <v-alert v-if="error" type="warning" density="compact" variant="tonal" closable @click:close="error=''">{{ error }}</v-alert>
    <v-alert v-if="state?.error" type="warning" density="compact" variant="tonal">{{ state.error }}</v-alert>
    <v-alert v-if="testResult" :type="testResult.ok?'success':'warning'" density="compact" variant="tonal" closable @click:close="testResult=undefined">
      {{ testResult.message }}
      <template v-if="testResult.ok"> · 协议 {{ testResult.protocol_version }} · {{ testResult.latency_ms }} ms</template>
    </v-alert>

    <div class="mcp-overview" v-if="state">
      <Card as="article" class="mcp-card">
        <div class="card-head">
          <h2><Plug :size="17"/>本地接入点</h2>
          <Badge variant="secondary" class="status-pill" :class="{ live: state.running }">
            <i class="signal" :class="{ on: state.running }" aria-hidden="true"/>
            {{ state.running ? '运行中' : '未启动' }}
          </Badge>
        </div>
        <div class="endpoint-row">
          <code dir="ltr">{{ state.endpoint }}</code>
          <Button variant="ghost" size="sm" @click="copy(state.endpoint, 'MCP 地址')"><Copy :size="14"/>复制</Button>
        </div>
        <div class="port-edit">
          <label>回环端口 (127.0.0.1)
            <Input v-model.number="portInput" type="number" min="1024" max="65535" :disabled="busy" @keydown.enter="savePort"/>
          </label>
          <Button variant="outline" size="sm" :disabled="busy||portInput===state.port" @click="savePort">应用端口</Button>
        </div>
        <div class="token-row">
          <div>
            <small>Bearer 访问密钥（仅监听本机回环并校验 Origin）</small>
            <code dir="ltr">{{ maskedToken }}</code>
          </div>
          <div class="token-actions">
            <Button variant="ghost" size="icon-sm" :aria-label="showToken?'隐藏密钥':'显示密钥'" @click="showToken=!showToken">
              <EyeOff v-if="showToken" :size="15"/><Eye v-else :size="15"/>
            </Button>
            <Button variant="ghost" size="icon-sm" aria-label="复制密钥" @click="copy(state.token, 'MCP 密钥')">
              <Copy :size="15"/>
            </Button>
            <Button variant="outline" size="sm" :disabled="busy" @click="rotateToken">
              <KeyRound :size="14"/>轮换
            </Button>
          </div>
        </div>
      </Card>

      <Card as="article" class="mcp-card">
        <div class="card-head">
          <h2><Shield :size="17"/>权限边界</h2>
          <Badge variant="secondary">{{ state.allow_write ? '监控 + 控制部署' : '仅只读监控' }}</Badge>
        </div>
        <div class="perm-modes" role="radiogroup" aria-label="MCP 权限模式">
          <button type="button" class="perm-option" :aria-checked="!state.allow_write" :tabindex="!state.allow_write ? 0 : -1" role="radio" :disabled="busy"
            @keydown="onPermKeydown($event, false)"
            @click="toggleWritePermission(false)">
            <strong>仅只读监控（推荐）</strong>
            <small>允许 AI 查询服务器列表、延迟/资源、告警、历史曲线、已绑定主控和本机代理状态，拦截所有修改与部署操作。</small>
          </button>
          <button type="button" class="perm-option" :aria-checked="state.allow_write" :tabindex="state.allow_write ? 0 : -1" role="radio" :disabled="busy"
            @keydown="onPermKeydown($event, true)"
            @click="toggleWritePermission(true)">
            <strong>允许控制与 SSH 一键部署</strong>
            <small>额外允许 AI 登记本地服务器、对已连 SSH 的机器一键部署 1S-UI + BBR、创建临时面板隧道、复测代理和暂停/恢复采集。</small>
          </button>
        </div>
      </Card>
    </div>

    <Card as="article" class="mcp-card agents-card" v-if="state">
      <div class="card-head wrap">
        <div>
          <h2><Bot :size="18"/>AI Agent 一键配置</h2>
          <p class="sub">检测到 {{ detectedCount }} 个本地 AI 客户端 · 已就绪 {{ configuredCount }} 个。写入时保留现有配置，不覆盖其他 MCP 服务。<template v-if="!state.running">一键配置同时会自动启用并持久化本地回环 MCP 服务（127.0.0.1:{{ state.port }}）。</template></p>
        </div>
        <div class="agent-bulk">
          <Button v-if="needsSyncCount" variant="outline" size="sm" :disabled="!!agentBusy" @click="configureAgent('sync_configured', 'install')">
            <RefreshCw :size="14"/>一键同步 ({{ needsSyncCount }})
          </Button>
          <Button size="sm" :disabled="!!agentBusy||!detectedCount" @click="configureAgent('all_detected', 'install')">
            <Sparkles :size="14"/>{{ agentBusy==='all_detected' ? '配置中…' : '一键配置全部已检测 Agent' }}
          </Button>
        </div>
      </div>

      <div class="agent-grid">
        <div v-for="agent in state.agents" :key="agent.id" class="agent-tile" :class="{ ready: agent.configured && agent.up_to_date, outdated: agent.needs_sync }">
          <header>
            <div>
              <strong>{{ agent.name }}</strong>
              <Badge variant="outline" class="transport-tag">{{ agent.transport === 'stdio' ? 'Stdio 桥接' : 'Streamable HTTP' }}</Badge>
            </div>
            <Badge :variant="agent.configured && agent.up_to_date ? 'default' : 'secondary'" class="state-tag"
              :class="{ ok: agent.configured && agent.up_to_date, warn: agent.needs_sync, found: !agent.configured && agent.detected }">
              <Check v-if="agent.configured && agent.up_to_date" :size="12"/>
              {{ agentStateLabel(agent) }}
            </Badge>
          </header>
          <p>{{ agent.description }}</p>
          <code class="cfg-path" :title="agent.config_path" dir="ltr">{{ agent.config_path }}</code>
          <footer>
            <Button size="sm" :variant="agent.configured && agent.up_to_date ? 'outline' : 'default'"
              :disabled="!!agentBusy" @click="configureAgent(agent.id, 'install', agent.name)">
              {{ agentBusy === agent.id ? '写入中…' : agent.needs_sync ? '同步配置' : agent.configured ? '重新写入' : '一键配置' }}
            </Button>
            <Button size="sm" variant="ghost" @click="copy(agent.snippet, agent.name + ' 配置')">
              <Copy :size="13"/>复制
            </Button>
            <Button v-if="agent.configured" size="sm" variant="ghost" class="cn:text-destructive cn:ms-auto"
              :disabled="!!agentBusy" @click="configureAgent(agent.id, 'remove', agent.name)">
              <Trash2 :size="13"/>移除
            </Button>
          </footer>
        </div>
      </div>
    </Card>

    <div class="mcp-bottom" v-if="state">
      <Card as="article" class="mcp-card">
        <div class="card-head wrap">
          <h2><Terminal :size="17"/>通用客户端配置与示例指令</h2>
          <Tabs v-model="snippetTab">
            <TabsList aria-label="配置格式">
              <TabsTrigger value="http">HTTP JSON</TabsTrigger>
              <TabsTrigger value="stdio">Stdio JSON</TabsTrigger>
              <TabsTrigger value="codex">Codex TOML</TabsTrigger>
            </TabsList>
          </Tabs>
        </div>
        <div class="code-box">
          <pre dir="ltr"><code>{{ genericSnippet }}</code></pre>
          <Button variant="outline" size="sm" class="copy-code" @click="copy(genericSnippet, '配置片段')">
            <Copy :size="13"/>复制片段
          </Button>
        </div>
        <div class="prompt-examples">
          <small>点击复制示例提问发给 AI Agent：</small>
          <button v-for="text in prompts" :key="text" type="button" class="prompt-chip" @click="copy(text, '示例指令')">
            <span>“{{ text }}”</span><Copy :size="13"/>
          </button>
        </div>
      </Card>

      <Card as="article" class="mcp-card">
        <div class="card-head">
          <h2><Wrench :size="17"/>已暴露 MCP 工具 · {{ state.tools.length }}</h2>
          <Badge variant="secondary">{{ state.logs.length }} 条调用记录</Badge>
        </div>
        <div class="tool-list">
          <div v-for="tool in state.tools" :key="tool.name" class="tool-row" :class="{ locked: !tool.read_only && !state.allow_write }">
            <div>
              <code dir="ltr">{{ tool.name }}</code>
              <span>{{ tool.title }}</span>
            </div>
            <Badge variant="secondary">{{ tool.read_only ? '只读' : state.allow_write ? '可写' : '需写权限' }}</Badge>
            <small>{{ tool.description }}</small>
          </div>
        </div>
        <div v-if="state.logs.length" class="mcp-logs">
          <h3>最近调用记录</h3>
          <div v-for="(entry, i) in state.logs.slice(0, 10)" :key="entry.time + '-' + i" class="log-row">
            <span>{{ formatTime(entry.time) }}</span>
            <code dir="ltr">{{ entry.tool }}</code>
            <span :class="entry.ok ? 'ok' : 'fail'">{{ entry.ok ? '成功' : entry.summary }}</span>
            <small>{{ entry.duration_ms }} ms</small>
          </div>
        </div>
      </Card>
    </div>

    <v-snackbar v-if="notice" :model-value="true" :timeout="3000" @update:model-value="!$event&&(notice='')">{{ notice }}</v-snackbar>
  </section>
</template>

<style scoped>
.mcp-page { display: grid; gap: 16px; }
.mcp-overview, .mcp-bottom { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.mcp-card {
  padding: 18px 20px; display: grid; gap: 13px; align-content: start; box-shadow: var(--ui-shadow); min-width: 0;
  border-color: var(--card-glass-border, var(--ui-separator));
  background: linear-gradient(165deg, color-mix(in srgb, var(--signal-blue) 4%, var(--card-glass, var(--ui-surface))), var(--card-glass, var(--ui-surface)) 58%);
  backdrop-filter: var(--card-blur, none); -webkit-backdrop-filter: var(--card-blur, none);
}
.card-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.card-head.wrap { flex-wrap: wrap; row-gap: 8px; }
.card-head :deep([role="tablist"]) { max-width: 100%; flex-wrap: wrap; height: auto; }
.card-head :deep([role="tab"]) { font-size: .76rem; padding-inline: 8px; }
.card-head h2 { margin: 0; font-size: .98rem; font-weight: 620; display: inline-flex; align-items: center; gap: 8px; }
.card-head h2 svg { color: var(--ui-link); }
.sub { margin: 4px 0 0; font-size: .8rem; color: var(--ui-secondary); }
.status-pill { display: inline-flex; align-items: center; gap: 6px; }
.status-pill.live {
  background: color-mix(in srgb, var(--mint) 15%, transparent);
  color: var(--mint);
  border: 1px solid color-mix(in srgb, var(--mint) 36%, transparent);
}
.endpoint-row, .token-row {
  display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-wrap: wrap;
  padding: 10px 12px; border-radius: var(--ui-radius-control); border: 1px solid var(--ui-separator);
  background: color-mix(in srgb, var(--ui-control) 65%, transparent);
}
.endpoint-row code, .token-row code { font-size: .83rem; font-family: ui-monospace, monospace; word-break: break-all; }
.token-row small { display: block; font-size: .74rem; color: var(--ui-secondary); margin-bottom: 3px; }
.token-actions, .agent-bulk { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.port-edit { display: flex; align-items: flex-end; gap: 10px; }
.port-edit label { flex: 1; display: grid; gap: 5px; font-size: .78rem; color: var(--ui-secondary); }
.perm-modes { display: grid; gap: 10px; }
.perm-option {
  text-align: start; display: grid; gap: 4px; padding: 12px 14px; border-radius: var(--ui-radius-control);
  border: 1px solid var(--ui-separator); background: var(--ui-surface); cursor: pointer;
  transition: border-color var(--ui-duration), background-color var(--ui-duration);
}
.perm-option:hover { border-color: color-mix(in srgb, var(--ui-link) 45%, var(--ui-separator)); }
.perm-option[aria-checked=true] {
  border-color: var(--ui-link); background: color-mix(in srgb, var(--ui-link) 7%, var(--ui-surface));
  box-shadow: inset 2.5px 0 0 var(--ui-link);
}
.perm-option strong { font-size: .87rem; font-weight: 600; color: var(--ui-label); }
.perm-option small { font-size: .77rem; color: var(--ui-secondary); line-height: 1.5; }
.agent-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 290px), 1fr)); gap: 12px; }
.agent-tile {
  display: grid; gap: 8px; padding: 14px 15px; border-radius: var(--ui-radius-control);
  border: 1px solid var(--ui-separator); background: color-mix(in srgb, var(--ui-control) 36%, var(--ui-surface));
  align-content: start; transition: border-color var(--ui-duration) var(--ui-ease), box-shadow var(--ui-duration) var(--ui-ease);
}
.agent-tile:hover { border-color: color-mix(in srgb, var(--ui-link) 42%, var(--ui-separator)); }
.agent-tile.ready { border-color: color-mix(in srgb, var(--mint) 44%, var(--ui-separator)); box-shadow: inset 0 1.5px 0 color-mix(in srgb, var(--mint) 55%, transparent); }
.agent-tile.outdated { border-color: color-mix(in srgb, rgb(var(--v-theme-warning)) 45%, var(--ui-separator)); }
.agent-tile header { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.agent-tile header > div { display: flex; align-items: center; gap: 7px; flex-wrap: wrap; min-width: 0; }
.agent-tile strong { font-size: .9rem; font-weight: 620; }
.agent-tile p { margin: 0; font-size: .78rem; color: var(--ui-secondary); line-height: 1.45; }
.cfg-path {
  font-size: .72rem; color: var(--ui-secondary); background: var(--ui-control); padding: 4px 8px;
  border-radius: 6px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.agent-tile footer { display: flex; align-items: center; gap: 6px; margin-top: 2px; flex-wrap: wrap; }
.transport-tag { font-size: .68rem; }
.state-tag { display: inline-flex; align-items: center; gap: 4px; font-size: .72rem; }
.state-tag.ok { background: color-mix(in srgb, var(--mint) 16%, transparent); color: var(--mint); }
.state-tag.warn { background: rgba(var(--v-theme-warning), .16); color: rgb(var(--v-theme-warning)); }
.state-tag.found { background: rgba(var(--v-theme-primary), .12); color: var(--ui-link); }
.code-box { position: relative; }
.code-box pre {
  margin: 0; padding: 44px 14px 13px; border-radius: var(--ui-radius-control); border: 1px solid var(--ui-separator);
  background: color-mix(in srgb, var(--ui-control) 75%, transparent); font-size: .77rem; line-height: 1.55;
  overflow: auto; max-height: 220px; font-family: ui-monospace, monospace;
}
.copy-code { position: absolute; top: 8px; right: 8px; }
.prompt-examples { display: grid; gap: 7px; }
.prompt-examples small { font-size: .77rem; color: var(--ui-secondary); }
.prompt-chip {
  display: flex; align-items: center; justify-content: space-between; gap: 10px; text-align: start;
  padding: 9px 12px; border-radius: 9px; border: 1px solid var(--ui-separator); background: var(--ui-surface);
  font-size: .79rem; color: var(--ui-label); cursor: pointer; transition: border-color var(--ui-duration);
}
.prompt-chip:hover { border-color: var(--ui-link); color: var(--ui-link); }
.prompt-chip svg { flex: none; color: var(--ui-secondary); }
.tool-list { display: grid; gap: 8px; max-height: 280px; overflow: auto; padding-inline-end: 4px; }
.tool-row {
  display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 3px 10px; align-items: center;
  padding: 8px 10px; border-radius: 8px; border: 1px solid var(--ui-separator); background: color-mix(in srgb, var(--ui-control) 32%, transparent);
}
.tool-row.locked { opacity: .66; }
.tool-row > div { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; min-width: 0; }
.tool-row code { font-size: .78rem; font-weight: 600; color: var(--ui-link); font-family: ui-monospace, monospace; }
.tool-row span { font-size: .79rem; font-weight: 530; }
.tool-row small { grid-column: 1 / -1; font-size: .75rem; color: var(--ui-secondary); line-height: 1.45; }
.mcp-logs { border-top: 1px solid var(--ui-separator); padding-top: 10px; display: grid; gap: 6px; }
.mcp-logs h3 { margin: 0; font-size: .82rem; font-weight: 600; color: var(--ui-secondary); }
.log-row { display: grid; grid-template-columns: auto auto minmax(0, 1fr) auto; gap: 8px; align-items: center; font-size: .76rem; }
.log-row code { font-family: ui-monospace, monospace; color: var(--ui-label); }
.log-row .ok { color: var(--mint); }
.log-row .fail { color: rgb(var(--v-theme-warning)); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.log-row small { color: var(--ui-secondary); }
@media (max-width: 1060px) {
  .mcp-overview, .mcp-bottom { grid-template-columns: minmax(0, 1fr); }
}
</style>
