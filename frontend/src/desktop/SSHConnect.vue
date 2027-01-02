<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Terminal, ShieldCheck } from '@lucide/vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { maskedAddress } from '@/utils/monitor'
import { desk, message, type LocalServer, type SSHStatus } from './native'

const version = __APP_VERSION__
const props=defineProps<{servers:LocalServer[],target?:LocalServer,mac:boolean,paired?:boolean}>()
const emit=defineEmits<{close:[],connected:[id:number,install:boolean]}>()
const id=ref(props.target?.id||0)
const hints=ref<Record<number,SSHStatus>>({})
const address=ref(''),user=ref(''),port=ref(22),name=ref('')
const fingerprint=ref(''),confirmed=ref(false),remember=ref(false),install=ref(true)
const tune=ref('bbr'),publicSub=ref(false)
const auth=ref('password'),password=ref(''),key=ref<File>()
const error=ref(''),busy=ref(false)
const existing=computed(()=>props.servers.find(s=>id.value?s.id===id.value:s.ip===address.value.trim()))
const targetIP=computed(()=>existing.value?.ip||address.value.trim())
const linked=computed(()=>!!hints.value[existing.value?.id||0]?.fingerprint)
function select(){
  const hint=hints.value[id.value]
  address.value=''
  user.value=hint?.user||''
  port.value=hint?.port||22
  name.value=''
  error.value=''
}
onMounted(async()=>{
  try{
    const state=await desk().Fleet('status','')
    hints.value=state.ssh||{}
    if(!user.value&&!address.value&&port.value===22&&id.value)select()
    if(state.ssh_error)error.value=state.ssh_error
  }catch(e){error.value=message(e)}
})
function parseAddress(){
  // Only extract fields. Never pass pasted text to a shell.
  const raw=address.value.trim().replace(/^ssh\s+(\S+)\s+-p\s*(\d+)$/,'ssh -p $2 $1')
  const parsed=/^(?:ssh\s+)?(?:-p\s*(\d+)\s+)?(?:([A-Za-z_][\w.-]*\$?)@)?(\[[\da-fA-F:.]+\]|[\d.]+)(?::(\d+))?$/.exec(raw)
  if(!parsed)return
  address.value=parsed[3].replace(/^\[|\]$/g,'')
  if(parsed[2])user.value=parsed[2]
  if(parsed[1]||parsed[4])port.value=Number(parsed[1]||parsed[4])
  if(existing.value&&!id.value){
    const hint=hints.value[existing.value.id]
    if(hint&&!parsed[2]&&!user.value)user.value=hint.user
    if(hint&&!parsed[1]&&!parsed[4]&&port.value===22)port.value=hint.port
  }
}
function clearLogin(resetTrust=true){
  password.value=''
  key.value=undefined
  remember.value=false
  if(resetTrust)confirmed.value=false
  error.value=''
}
function fileChanged(event:Event){
  key.value=(event.target as HTMLInputElement).files?.[0]
}
async function next(){
  if(busy.value)return
  busy.value=true
  error.value=''
  try{
    if(!fingerprint.value){
      parseAddress()
      if(!existing.value&&props.servers.some(s=>s.extra_ips?.includes(targetIP.value.toLowerCase())))throw Error('这是已登记的附加 IP，请从对应服务器的主 IP 接入。')
      if(linked.value)throw Error('这台服务器已经通过 SSH 接入，请在监控详情里管理连接。')
      if(!user.value.trim())throw Error('请填写登录用户名')
      if(!Number.isInteger(Number(port.value))||Number(port.value)<1||Number(port.value)>65535)throw Error('请填写 1 到 65535 之间的端口')
      fingerprint.value=await desk().SSHFingerprint(targetIP.value,Number(port.value))
      return
    }
    if(!confirmed.value)throw Error('请先核对服务器的主机指纹')
    let private_key=''
    if(auth.value==='key'){
      if(!key.value||!key.value.size||key.value.size>65536)throw Error('请选择不超过 64 KiB 的 SSH 私钥文件')
      private_key=await key.value.text()
    }
    const connected=await desk().ConnectSSH({id:existing.value?.id||0,name:name.value.trim(),ip:targetIP.value,
      port:Number(port.value),user:user.value.trim(),fingerprint:fingerprint.value,password:password.value,private_key,remember:remember.value,install:install.value,
      tune:install.value?tune.value:'off',public_sub:install.value&&publicSub.value})
    clearLogin()
    emit('connected',connected,install.value)
  }catch(e){error.value=message(e)}
  finally{busy.value=false}
}
</script>

<template>
  <v-dialog :model-value="true" @update:model-value="!$event&&!busy&&emit('close')" :persistent="busy" scrollable max-width="510" aria-labelledby="ssh-title">
    <v-card tag="form" class="ssh-connect" @submit.prevent="next">
      <v-card-title id="ssh-title"><Terminal :size="19"/>通过 SSH 添加</v-card-title>
      <v-card-text class="ssh-fields">
        <fieldset :disabled="busy">
          <template v-if="!fingerprint">
            <p>主控每 30 秒读取 Linux 资源指标和网卡公网 IP。下一步可选择自动安装 1S-UI 或仅监控。</p>
            <label v-if="servers.length">选择服务器
              <select v-model.number="id" @change="select">
                <option :value="0">添加新服务器</option>
                <option v-for="s in servers" :key="s.id" :value="s.id">{{s.name}} · {{s.provider}}{{hints[s.id]?.fingerprint?'（已接入）':''}}</option>
              </select>
            </label>
            <template v-if="!id">
              <label>IP 地址或 SSH 命令
                <Input v-model="address" required placeholder="ssh -p 22 user@192.0.2.1" autocomplete="off" spellcheck="false" maxlength="180" @change="parseAddress"/>
              </label>
              <p v-if="existing">将关联「{{existing.name}}」，保留原有账期和套餐。</p>
              <label v-else>显示名称（可选）<Input v-model="name" placeholder="例如 香港中转" maxlength="100" autocomplete="off"/></label>
            </template>
            <p v-else-if="existing">{{maskedAddress(existing.ip)}} · {{existing.plan||existing.provider}}</p>
            <div class="pair">
              <label>用户名<Input v-model="user" autocomplete="off" placeholder="Linux 登录用户" maxlength="64" spellcheck="false"/></label>
              <label>端口<Input type="number" min="1" max="65535" step="1" required v-model.number="port"/></label>
            </div>
            <p v-if="linked">已通过 SSH 接入。可从监控详情暂停或解除连接。</p>
          </template>
          <template v-else>
            <p>{{existing?.name||name||'新服务器'}} · {{user}}@{{maskedAddress(targetIP)}} · {{port}}</p>
            <div class="ssh-fingerprint">
              <span><ShieldCheck :size="16"/>主机指纹</span><code>{{fingerprint}}</code>
              <label class="inline"><input type="checkbox" v-model="confirmed"/>已与服务器控制台或可信记录核对</label>
            </div>
            <Tabs v-model="auth" @update:model-value="clearLogin(false)"><TabsList aria-label="SSH 认证方式">
              <TabsTrigger value="password">密码</TabsTrigger><TabsTrigger value="key">私钥文件</TabsTrigger>
            </TabsList></Tabs>
            <label v-if="auth==='key'">SSH 私钥文件<input type="file" required @change="fileChanged"/></label>
            <label>{{auth==='key'?'私钥口令（未加密可留空）':'SSH 密码'}}
              <Input v-model="password" type="password" autocomplete="new-password" :required="auth==='password'" maxlength="4096"/>
            </label>
            <div class="install-choice">
              <label class="inline"><input type="checkbox" v-model="install"/>一键部署 1S-UI {{version}} 服务器套件（面板 + 双内核 + Agent）</label>
              <p v-if="install">已安装则跳过。<template v-if="paired">Linux x86_64 和 ARM64 使用内置配套包，</template>自动补齐低内存 Swap、启动双内核并设置开机自启，后台仅监听本机回环并经 SSH 通道访问。</p>
              <p v-else>仅通过 SSH 读取资源，不安装软件或更改服务。</p>
            </div>
            <div v-if="install" class="deploy-opts">
              <label>网络加速调优
                <select v-model="tune" aria-label="网络加速调优">
                  <option value="bbr">BBR 加速（推荐）</option>
                  <option value="adaptive">自适应调优</option>
                  <option value="tcp">TCP 优化</option>
                  <option value="quic">QUIC / UDP 优化</option>
                  <option value="balanced">均衡方案</option>
                  <option value="off">暂不调整</option>
                </select>
              </label>
              <label class="inline"><input type="checkbox" v-model="publicSub"/>开放 2096 订阅端口（便于直接拉取节点订阅，不勾选则仅本机）</label>
            </div>
            <label class="inline"><input type="checkbox" v-model="remember"/>记住凭据，重启后继续采集</label>
            <p>{{remember?(mac?'凭据将保存在这台 Mac 的钥匙串中。':'凭据由当前 Windows 用户的 DPAPI 保护。'):'凭据仅本次有效，退出应用后需重新授权。'}}</p>
          </template>
        </fieldset>
        <v-alert v-if="error" type="warning" density="compact" variant="tonal">{{error}}</v-alert>
      </v-card-text>
      <v-card-actions>
        <Button v-if="fingerprint" :disabled="busy" type="button" variant="ghost" @click="clearLogin();fingerprint=''">上一步</Button>
        <v-spacer/><Button type="button" variant="outline" :disabled="busy" @click="emit('close')">取消</Button>
        <Button type="submit" :disabled="busy||linked||!!fingerprint&&(!confirmed||!(auth==='key'?key?.size:password))">{{busy?(fingerprint?'验证并读取中…':'读取中…'):fingerprint?(install?'连接并安装':'连接并监控'):'读取主机指纹'}}</Button>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<style scoped>
#ssh-title,.ssh-fingerprint span,.ssh-fields .inline{display:flex;gap:8px;align-items:center}
.ssh-fields{font-size:.86rem;line-height:1.55}
.ssh-fields fieldset,.ssh-fields label,.ssh-fingerprint{display:grid;gap:7px;min-width:0;border:0}
.ssh-fields fieldset{gap:11px;padding:0}
.install-choice{display:grid;gap:6px;border-top:1px solid var(--ui-separator);padding-top:12px}
.install-choice>label{font-weight:560}
.install-choice p{margin-inline-start:23px}
.deploy-opts{display:grid;gap:8px;margin-inline-start:23px;padding:10px 12px;border-radius:10px;border:1px solid var(--ui-separator);background:color-mix(in srgb,var(--ui-control) 50%,transparent)}
.deploy-opts label{font-size:.82rem;font-weight:500}
.deploy-opts select{padding:6px 10px;font-size:.82rem}
.ssh-fields p{color:var(--ui-secondary);font-size:.83rem}
.ssh-fields select,.ssh-fields input[type=file]{width:100%;max-width:100%;border:1px solid var(--ui-separator);padding:8px 10px;border-radius:8px;background:var(--ui-control);color:inherit;appearance:auto}
.ssh-fields input[type=checkbox]{appearance:auto;accent-color:var(--ui-link);width:15px;height:15px}
.ssh-fields .pair{display:grid;grid-template-columns:minmax(0,1fr) 116px;gap:12px}
.ssh-fingerprint{background:var(--ui-control);padding:13px;border-radius:10px;border:1px solid var(--ui-separator)}
.ssh-fingerprint span{font-weight:560}
.ssh-fingerprint code{font-size:.78rem;word-break:break-all;user-select:text}
.ssh-fields .v-alert{margin-top:12px}
@media(max-height:720px){
 .ssh-connect .ssh-fields{padding-block:12px}
 .ssh-fields fieldset,.ssh-fields label{gap:6px}
 .ssh-fields .ssh-fingerprint{padding:8px 10px;gap:5px}
 .ssh-fields .install-choice{padding-top:6px;gap:2px}
 .ssh-fields .install-choice p{font-size:.76rem;line-height:1.4}
}
</style>
