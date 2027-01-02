// Offline: run the packaged view against a small LuCI DOM, never a real router.
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { setImmediate } from 'node:timers/promises'

const root = process.argv[2] || 'packaging/openwrt-lite/files/luci'
const read = path => readFileSync(root + path, 'utf8')
const menu = JSON.parse(read('/usr/share/luci/menu.d/luci-app-onesui.json'))['admin/onesui']
assert.equal(menu.order, 5)
assert.equal(menu.title, '1S-UI')
assert.deepEqual(menu.action, { type: 'view', path: 'onesui' })
assert.deepEqual(menu.depends.fs, {
  '/var/run/s-ui/api-port': 'file',
  '/usr/share/s-ui/web/index.html': 'file',
  '/www/luci-static/resources/onesui-port.json': 'file',
})
const source = read('/www/luci-static/resources/view/onesui.js')
const make = new Function('view', 'E', '_', 'L', 'location', 'fetch', source)
const E = (tag, attrs, children) => ({
  tag, ...attrs, children, style: {},
  addEventListener(event, fn) { this[event] = fn },
  removeAttribute(key) { delete this[key] },
  appendChild(node) { this.child = node },
  set textContent(text) { this.text = text; delete this.child },
})
const location = new URL('http://[fd00::1]:8080/cgi-bin/luci/admin/onesui?ignored=1')
let port = '2095\n', online = true, checks = 0
const view = make({ extend: x => x }, E, x => x, { resource: x => '/static/' + x }, location,
  async (url, opts) => {
    assert.equal(opts.credentials, 'omit')
    if (url === '/static/onesui-port.json') return { ok: true, text: () => port }
    checks++
    assert.equal(opts.mode, 'no-cors')
    assert.equal(opts.redirect ?? 'follow', 'follow')
    assert.equal(url, 'http://[fd00::1]:' + port.trim() + '/.well-known/1s-ui/config.js')
    if (!online) throw Error('offline')
    return { type: 'opaque' }
  })
const [bar, status, panel] = view.render().children
const [, refresh, open] = bar.children
await setImmediate()
assert.equal(panel.child.src, 'http://[fd00::1]:2095/')
assert.equal(open.href, panel.child.src)
assert.equal(open.rel, 'noopener noreferrer')
port = '32195'
await refresh.click()
assert.equal(panel.child.src, 'http://[fd00::1]:32195/')
assert.equal(panel.child.referrerpolicy, 'no-referrer')
online = false
await refresh.click()
assert.ok(!panel.child && !open.href && status.text)
assert.equal(checks, 3)
for (port of ['', '0', '02095', '8080', '65536', '2095@evil.test', '2095/path', '80\n90']) {
  await refresh.click()
  assert.ok(!panel.child && !open.href && status.text)
}
location.href = 'https://router.test/cgi-bin/luci/admin/onesui'
port = '2095'
await refresh.click()
assert.equal(checks, 3)
assert.ok(!panel.child && status.text.includes('HTTPS'))
assert.equal(open.href, 'http://router.test:2095/')
console.log('PASS LuCI menu, HTTP + IPv6, port changes, offline, invalid ports, HTTPS without mixed content')

// Inspect procd arguments using only temporary files. Never invoke rc.common.
const tmp = mkdtempSync(tmpdir() + '/onesui-')
try {
  const start = () => execFileSync('sh', ['-ec', `
    . ./packaging/openwrt-lite/files/s-ui-lite.init
    DATA_DIR=$1 BIN_DIR=$1/bin WEB_DIR=$1/web RUN_DIR=$1/run
    memory_limit() { echo 48; }
    luci_port() { :; }
    clear_luci_cache() { :; }
    procd_open_instance() { :; }
    procd_set_param() { if [ "$1" = env ]; then printf '%s\\n' "$@"; fi; }
    procd_close_instance() { :; }
    start_service
  `, 'fixture', tmp], { encoding: 'utf8' }).split('\n')
  writeFileSync(tmp + '/env', 'SUI_API_LISTEN=192.0.2.1')
  const first = start()
  assert.ok(first.includes('SUI_API_LISTEN=192.0.2.1') && first.includes('SUI_SUB_LISTEN=127.0.0.1'))
  writeFileSync(tmp + '/db/s-ui.db', '')
  assert.ok(start().includes('SUI_SUB_LISTEN=127.0.0.1'))
  rmSync(tmp + '/env')
  assert.ok(!start().some(v => v.startsWith('SUI_SUB_LISTEN=')))
  writeFileSync(tmp + '/env', 'SUI_SUB_LISTEN=192.0.2.2\n')
  assert.ok(start().includes('SUI_SUB_LISTEN=192.0.2.2'))
  console.log('PASS first LAN bind, persistent subscription default, old DB and explicit override')
} finally {
  rmSync(tmp, { recursive: true, force: true })
}
