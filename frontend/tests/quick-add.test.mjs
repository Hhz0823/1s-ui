import assert from 'node:assert/strict'
import test from 'node:test'
import { effectScope, nextTick, reactive } from 'vue'
import { createVlessQuickAddOptions } from '../src/types/vless.ts'
import { createNaiveQuickAddOptions } from '../src/types/naive.ts'
import { quickInputError, quickNaiveOptions, quickVlessOptions, quickProtocols, manualProtocols, switchInboundCore, protocolCores, hyDraft, hyPayload, compatibleCores, configurableProtocols, preferredCore, quickAddPartialInfo, useQuickAddDraft } from '../src/utils/quickAddDraft.ts'

test('the editor and quick form cover the full catalog without overlap', () => {
  const names = [...quickProtocols,...manualProtocols].map(p=>p.value)
  assert.equal(names.length,20)
  assert.equal(new Set(names).size,names.length)
  assert.deepEqual(manualProtocols.filter(p=>p.core==='xray').map(p=>p.value),['wireguard'])
})

test('HY2 presets keep server and client options together', () => {
  const data = hyDraft('test-password')
  assert.equal(hyPayload(data).obfs.type,'salamander')
  data.obfs = {...data.obfs,type:'gecko',min_packet_size:512,max_packet_size:1200}
  Object.assign(data,{hop_ports:20, hop_interval_seconds:15})
  assert.deepEqual(hyPayload(data),data)
  delete data.obfs
  assert.equal(hyPayload(data).obfs.type,'none')
  assert.equal(preferredCore('masque', {}),'xray')
  assert.equal(preferredCore('masque', {},['sing-box']),undefined)
})

test('protocol preferences respect the target server and single-core protocols', () => {
  assert.equal(configurableProtocols.length, 8)
  assert.deepEqual(compatibleCores('hysteria2').map(c => c.value), ['hysteria2', 'sing-box', 'xray'])
  assert.equal(preferredCore('hysteria2', {}), 'hysteria2')
  assert.equal(preferredCore('hysteria2', { hysteria2: 'xray' }), 'xray')
  assert.equal(preferredCore('hysteria2', {}, ['sing-box', 'xray']), 'sing-box')
  assert.equal(preferredCore('vless', { vless: 'xray' }, ['sing-box']), 'sing-box')
  assert.equal(preferredCore('tuic', { tuic: 'xray' }), 'sing-box')
  assert.equal(preferredCore('dokodemo-door', {}), 'xray')
  assert.equal(preferredCore('dokodemo-door', {}, ['sing-box']), undefined)
})

test('drafts are isolated per core, protocol and VLESS variant within one dialog', async () => {
  const form = reactive({ core_type: 'sing-box', protocol: 'mixed', vless: { variant: 'tls' }, advanced: {} })
  const scope = effectScope()
  const clear = scope.run(() => useQuickAddDraft(() => form))
  try {
    form.advanced = { listen: '127.0.0.1' }
    form.core_type = 'xray'
    form.protocol = 'vless'
    await nextTick()
    assert.deepEqual(form.advanced, {})
    form.advanced = { sniffing: { enabled: true } }
    form.vless.variant = 'reality-vision'
    await nextTick()
    assert.deepEqual(form.advanced, {})
    form.vless.variant = 'tls'
    await nextTick()
    assert.equal(form.advanced.sniffing.enabled, true)
    form.core_type = 'sing-box'
    form.protocol = 'mixed'
    await nextTick()
    assert.equal(form.advanced.listen, '127.0.0.1')
    clear()
    form.core_type = 'xray'
    form.protocol = 'vless'
    await nextTick()
    assert.deepEqual(form.advanced, {})
  } finally { scope.stop() }
})

test('a partial batch keeps completed links and retries only the remainder', () => {
  const created = [{ id: 1, tag: 'first', port: 30001, link: 'test://local' }]
  const result = quickAddPartialInfo({ created, remaining: 1, failed_port: 30004, partial_error: 'busy' }, 2, 30000)
  assert.deepEqual(result, { isPartial: true, created, remaining: 1, retryPort: 30004, partialError: 'busy' })
  assert.equal(quickAddPartialInfo({ created }, 1, 30001).isPartial, false)
  assert.equal(quickAddPartialInfo({ created, partial_error: 'saved but not applied' }, 1, 30001).isPartial, false)
})

test('live core changes retain the published address, certificate and WS/gRPC options', () => {
  const node={type:'vless',core_type:'sing-box',listen_port:18443,tls_id:4,
    addrs:[{server:'example.org',server_port:443}],out_json:{server:'example.org'},
    transport:{type:'ws',path:'/live',headers:{Host:'example.org'},early_data_header_name:'Sec-WebSocket-Protocol'}}
  const x=switchInboundCore(node,'xray')
  assert.deepEqual(x.blocked,[])
  assert.deepEqual(x.result.transport,{type:'ws',host:'example.org',path:'/live'})
  assert.equal(node.transport.headers.Host,'example.org')
  const restored=switchInboundCore(x.result,'sing-box')
  assert.deepEqual(restored.blocked,[])
  assert.deepEqual(restored.result.addrs,node.addrs)
  assert.equal(restored.result.tls_id,4)
  assert.equal(restored.result.listen_port,18443)
  assert.deepEqual(restored.result.transport.headers,node.transport.headers)
  const grpc={type:'grpc',service_name:'Service',idle_timeout:'35s'}
  const y=switchInboundCore({...node,transport:grpc},'xray')
  assert.equal(y.result.transport.idle_timeout,35)
  assert.deepEqual(switchInboundCore(y.result,'sing-box').result.transport,grpc)
  const ss={type:'shadowsocks',method:'2022-blake3-aes-128-gcm',password:'example'}
  assert.equal(switchInboundCore(ss,'xray').result.password,ss.password)
  const hy=switchInboundCore({type:'hysteria2',tls_id:9,hop_ports:10,obfs:{type:'salamander',password:'example'}},'xray')
  assert.equal(hy.result.transport.type,'hysteria')
  assert.equal(hy.result.hop_ports,10)
  assert.deepEqual(switchInboundCore(hy.result,'sing-box').result.obfs,hy.result.obfs)
})

test('core switches refuse to discard unsupported settings or limits', () => {
  const blocked=switchInboundCore({type:'vless',transport:{type:'xhttp'},cdn:{port:443},decryption:'configured'},'sing-box')
  assert.deepEqual(blocked.blocked,['cdn','decryption','xhttp'])
  assert.deepEqual(switchInboundCore({type:'tuic'},'xray').blocked,['tuic'])
  assert.deepEqual(switchInboundCore({type:'http',ip_limit:1},'xray').blocked,['ip_limit'])
  assert.deepEqual(switchInboundCore({type:'vmess',transport:{type:'ws',max_early_data:2048}},'xray').blocked,['headers'])
  const available=['sing-box','xray']
  assert.deepEqual(protocolCores(available,['hysteria2'],'hysteria2'),['sing-box'])
  assert.deepEqual(protocolCores(available,['hysteria2'],'vmess'),available)
})

test('basic creation checks whole ports and counts without rounding or truncating', () => {
  assert.equal(quickInputError(65535,100,'星'.repeat(100)),'')
  assert.equal(quickInputError(1,1,''),'')
  for(const n of [0,1.1,65536,NaN,'']) assert.equal(quickInputError(n,1,''),'networkCenter.checkPort')
  for(const n of [0,2.5,101,NaN,'']) assert.equal(quickInputError(2222,n,''),'networkCenter.checkCount')
  for(const name of ['bad\nname','星'.repeat(101)]) assert.equal(quickInputError(22,1,name),'networkCenter.checkName')
})

test('hidden VLESS options never leak into other variants or unsupported panels', () => {
  const v={...createVlessQuickAddOptions(),variant:'tls',reality_server:'bad!',cdn_enabled:true,cdn_domain:'bad!'}
  const resolve=(supported=true,n=1)=>quickVlessOptions(v,supported,443,n)
  assert.deepEqual(resolve().options,{vless_variant:'tls'})
  v.variant='reality-xhttp'
  assert.equal(resolve().error,'quickAdd.invalidRealityServer')
  v.reality_server='Target.Example'
  assert.equal(resolve().error,'quickAdd.invalidCdnDomain')
  assert.deepEqual(resolve(false).options,{vless_variant:v.variant,reality_server:'target.example'})
  v.cdn_domain='edge.example'
  v.cdn_port=443
  assert.equal(resolve().error,'networkCenter.cdnPortConflict')
  v.cdn_port=8443
  assert.equal(resolve().options.cdn_port,8443)
  assert.equal(resolve(true,2).error,'networkCenter.cdnPortConflict')
  v.cdn_port=0
  assert.equal(resolve(true,7).error,'networkCenter.cdnBatchLimit')
})

test('Naive mode and credentials are checked before saving even after collapsing options', () => {
  const data={...createNaiveQuickAddOptions(),username:'lab',password:'sample',insecure_concurrency:1.2}
  const resolve=()=>quickNaiveOptions(data,'example.org')
  assert.equal(resolve().error,'networkCenter.naiveConcurrencyRange')
  data.mode='quic'
  assert.equal(resolve().options.naive_insecure_concurrency,0)
  data.username=' '
  assert.equal(resolve().error,'types.naive.identityRequired')
  data.username='x'.repeat(101)
  assert.equal(resolve().error,'networkCenter.checkName')
  data.server='https://bad.example/'
  assert.equal(resolve().basic,true)
})
