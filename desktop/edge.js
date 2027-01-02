// Loaded before Vue only in the separate Edge app window. The one-use
// handshake is in the fragment, never in an HTTP request or browser history.
(() => {
  const ticket = location.hash.slice(1)
  history.replaceState(null, '', '/')
  if (!/^onesui\.[a-zA-Z0-9_-]{26,}$/.test(ticket)) {
    document.addEventListener('DOMContentLoaded', () => {
      document.body.textContent = '这个窗口已过期。请重新打开 1S-UI.exe。'
    })
    return
  }
  const socket = new WebSocket('ws://' + location.host + '/window', ticket)
  const pending = new Map()
  let seq = 0
  const ready = new Promise((resolve, reject) => {
    socket.onopen = resolve
    socket.onerror = () => reject(new Error('无法连接 1S-UI 桌面进程'))
  })
  socket.onmessage = ({data}) => {
    const {id, result, error} = JSON.parse(data)
    const call = pending.get(id)
    if (!call) return
    pending.delete(id)
    if (error) call.reject(new Error(error))
    else call.resolve(result)
  }
  socket.onclose = () => {
    for (const call of pending.values()) call.reject(new Error('窗口已断开'))
    pending.clear()
    window.close()
    document.body.textContent = '1S-UI 已退出，可以关闭此窗口。'
  }
  const call = async (name, ...args) => {
    await ready
    if (socket.readyState !== WebSocket.OPEN) throw new Error('窗口已断开')
    const id = ++seq
    return new Promise((resolve, reject) => {
      pending.set(id, {resolve, reject})
      socket.send(JSON.stringify({id, name, args}))
    })
  }
  const Desk = {
    Confirm: async text => window.confirm(text),
    OpenWebsite: async link => {
      const url = new URL(link)
      if (!['https:', 'http:'].includes(url.protocol) || url.username || url.password || url.href.length > 2048) throw new Error('网页地址无效')
      window.open(url.href, '_blank', 'noopener,noreferrer')
    },
    OpenV2rayN: async () => {
      if (window.confirm('打开已安装的 v2rayN？它会使用自己的节点、端口和系统代理偏好。')) return call('OpenV2rayN')
    },
    Quit: async () => {socket.close(); window.close()}
  }
  for (const name of ['Info','Fleet','FleetMetrics','PanelServer','PanelMetrics','PanelPorts','SSHFingerprint','OpenSSHPanel','ConnectSSH','SSHControl','LocalServers','ChangeLocalServer','Panels','Connect','Forget','Overview','Timeline','Checks','CheckDetail','Recheck','Tune','TestLine','Branches','CheckUpdate','Client','SystemProxy','Hide']) {
    Desk[name] = (...args) => call(name, ...args)
  }
  window.go = {main: {Desk}}
  window.runtime = {EventsOn: () => () => {}}
  document.addEventListener('keydown', event => {
    if (event.key === 'F5' || (event.ctrlKey && event.key.toLowerCase() === 'r')) {
      event.preventDefault()
      window.dispatchEvent(new Event('panel-connected'))
    }
  })
})()
