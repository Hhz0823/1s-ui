import assert from 'node:assert/strict'
import {qrLevel, linkProtocol, subscriptionURL} from '../src/utils/shareLinks.ts'
import {readFileSync} from 'node:fs'
import test from 'node:test'
import { manualProtocols, quickProtocols, switchInboundCore } from '../src/utils/quickAddDraft.ts'
import {listenNetwork, nativeForm, nativeProtocols, newNativeExit, nativeProblem, basicField, basicProblem, applicable, badOverride, hyTransportProblem, inboundProblem, optionDefault, protocolFields, readOption, writeOption} from '../src/utils/protocolFields.ts'

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8')
test('every editor type and one-click protocol has dedicated fields', () => {
  for (const [scope, file, key] of [['inbound','inbounds','InTypes'],['outbound','outbounds','OutTypes'],['endpoint','endpoints','EpTypes']]) {
    const types = read('../src/types/'+file+'.ts').split('export const '+key+' = {')[1].split('}')[0]
    for (const [,type] of types.matchAll(/:\s*'([^']+)'/g)) {
      assert.ok(protocolFields(scope,type).length || (scope==='inbound' && protocolFields(scope,type,true).length), scope+'/'+type)
    }
  }
  const matrix = [
    ...manualProtocols.map(({core,value})=>[core,value]),
    ...quickProtocols.flatMap(({cores,value})=>cores.map(({value:core})=>[core,value,'quick']))
  ]
  assert.equal(matrix.length,29)
  for(const [core,type,quick] of matrix){
    for(const scope of quick?['quick','inbound']:['inbound']){
      const fields=protocolFields(scope,type,core==='xray',core==='hysteria2')
      const paths=fields.map(f=>f.path)
      assert.equal(new Set(paths).size,paths.length,core+'/'+type)
      assert.ok(fields.filter(f=>applicable(f,{})).length>=2,core+'/'+type)
      for(const f of fields){
        const input={integer:f.min??1,choice:f.choices?.[0],multi:['http'],duration:'45s',switch:false,list:'127.0.0.1',text:'foo',password:'test'}[f.kind]
        const changed=writeOption({},f,input)
        assert.deepEqual(readOption(changed,f.path),f.kind==='list'?[input]:input)
        assert.deepEqual(writeOption(changed,f,''),{})
      }
    }
  }
})
test('node form keeps the source immutable, validates values and clears only the edited field', () => {
  const mux=protocolFields('client','trojan').find(f=>f.path==='multiplex.enabled')
  const source={multiplex:{enabled:true,padding:true}}
  const edited=writeOption(source,mux,false)
  assert.equal(readOption(edited,mux.path),false)
  assert.deepEqual(source,{multiplex:{enabled:true,padding:true}})
  assert.deepEqual(writeOption(edited,mux,null),{multiplex:{padding:true}})
  assert.throws(()=>writeOption({multiplex:'invalid'},mux,true),/shape/)
  const hy=protocolFields('inbound','hysteria2').find(f=>f.path==='up_mbps')
  assert.throws(()=>writeOption({},hy,'-1'),/range/)
  const duration=protocolFields('client','socks').find(f=>f.path==='connect_timeout')
  assert.throws(()=>writeOption({},duration,'3'),/duration/)
  assert.equal(writeOption({},duration,'1m2s').connect_timeout,'1m2s')
})
test('inbound options follow the running engine and transport', () => {
  const fields=(protocol,xray=false,official=false,variant='')=>protocolFields('quick',protocol,xray,official,variant).map(f=>f.path)
  assert.deepEqual(fields('hysteria2',false,true),['up_mbps','down_mbps','bbr_profile','ignore_client_bandwidth'])
  assert.ok(fields('hysteria2').includes('max_concurrent_streams'))
  assert.ok(fields('hysteria2',true).includes('streamSettings.finalmask.quicParams.maxIncomingStreams'))
  assert.ok(!fields('hysteria2',true).includes('up_mbps'))
  assert.ok(!fields('naive',false,false,'quic').includes('tcp_fast_open'))
  assert.ok(!fields('vless',true,false,'reality-vision').includes('transport.path'))
  assert.ok(fields('vless',true,false,'tls-xhttp-h3').includes('transport.path'))
  assert.ok(!fields('vless',true,false,'tls-xhttp-h3').includes('streamSettings.sockopt.tcpFastOpen'))
  const udp=protocolFields('inbound','hysteria2',true).find(v=>v.path==='udp_idle_timeout')
  for(const bad of [1,601,3.5,'1e2',' 5 ',true])assert.throws(()=>writeOption({},udp,bad))
  assert.equal(inboundProblem('masque',{masque_address:'::1/129'}),'invalidPrefix')
  assert.equal(inboundProblem('masque',{masque_address:'::1/64',masque_path:'/lab'}),'')
  assert.equal(inboundProblem('trojan',{fallback:{server:'example.org'}}),'fallbackPair')
  assert.equal(inboundProblem('vless',{fallbacks:[{dest:8080}],decryption:'configured'}),'fallbackConflict')
  assert.equal(inboundProblem('tun',{address:['10.0.0.1/24','::1/64']}),'')
  assert.equal(inboundProblem('tun',{address:['10.0.0.1/64']}),'invalidPrefix')
  const source={type:'mixed',udp_timeout:'45s',tcp_keep_alive:'2m'}
  assert.deepEqual(switchInboundCore(source,'xray').blocked.sort(),['udp_timeout'])
  assert.equal(source.udp_timeout,'45s')
})
test('editing legacy inbound fields leaves the rest of the node unchanged',()=>{
  const edit=(node,path,input)=>writeOption(node,protocolFields('inbound',node.type,node.core_type==='xray').find(f=>f.path===path),input)
  const h={type:'hysteria',recv_window_conn:262144,max_conn_client:35}
  assert.equal(readOption(h,'connection_receive_window'),262144)
  assert.deepEqual(edit(h,'max_concurrent_streams',40),{type:'hysteria',recv_window_conn:262144,max_concurrent_streams:40})
  const x={type:'hysteria2',core_type:'xray',transport:{type:'hysteria',udp_idle_timeout:51}}
  assert.equal(readOption(x,'udp_idle_timeout'),51)
  assert.deepEqual(edit(x,'udp_idle_timeout',60),{...x,transport:{type:'hysteria',udp_idle_timeout:60}})
  assert.deepEqual(edit({...x,udp_idle_timeout:42},'udp_idle_timeout',63),{...x,udp_idle_timeout:63})
  assert.deepEqual(edit({...x,udp_idle_timeout:42},'udp_idle_timeout','').transport,{type:'hysteria'})
  assert.equal(x.transport.udp_idle_timeout,51)
  const udp={type:'naive',network:['udp']}
  const naive=protocolFields('inbound','naive')
  assert.equal(readOption(udp,'network'),'udp')
  assert.equal(applicable(naive.find(f=>f.path==='tcp_fast_open'),udp),false)
  assert.equal(applicable(naive.find(f=>f.path==='quic_congestion_control'),{network:['tcp']}),false)
  assert.equal(badOverride(naive,{network:['tcp','invalid']},{}).path,'network')
  assert.deepEqual(udp.network,['udp'])
  const m={type:'mixed',core_type:'xray',sniffing:{enabled:true,route_only:true}}
  assert.deepEqual(edit(m,'sniffing.routeOnly',false).sniffing,{enabled:true,routeOnly:false})
  assert.deepEqual(edit({type:'naive',network:'udp',quic_congestion_control:'cubic'},'network','tcp'),{type:'naive',network:'tcp'})
})
test('transport limits, displayed defaults and native edits match the target core',()=>{
  const hy={obfs:{type:'gecko',password:'test',min_packet_size:512,max_packet_size:1280},hop_ports:20,hop_interval_seconds:5}
  assert.equal(hyTransportProblem(hy,65516,1),'')
  assert.equal(hyTransportProblem(hy,65516,2),'hyRange')
  assert.equal(hyTransportProblem(hy,65516,1,'127.0.0.1'),'hyAddress')
  assert.equal(hyTransportProblem({...hy,obfs:{...hy.obfs,password:'密'}},5000),'hyPassword')
  assert.equal(hyTransportProblem({...hy,obfs:{...hy.obfs,min_packet_size:1300}},5000),'hyPackets')
  const fields=protocolFields('quick','tuic')
  assert.equal(optionDefault(fields.find(f=>f.path==='auth_timeout'),'quick','tuic'),'3s')
  assert.equal(badOverride(fields,{initial_packet_size:1180},{}).path,'initial_packet_size')
  assert.equal(badOverride(fields,{heartbeat:'1x'},{}).path,'heartbeat')
  assert.equal(badOverride(fields,{auth_timeout:'3s',heartbeat:'10s',zero_rtt_handshake:false},{}),undefined)
  assert.equal(inboundProblem('vmess',{transport:{type:'kcp',mtu:1400,max_sending_window:1280}}),'kcpWindow')
  assert.equal(inboundProblem('vless',{transport:{type:'xhttp',http_version:'h3'}}),'h3Tls')
  const ws=protocolFields('inbound','vmess',true).find(f=>f.path==='transport.heartbeat_period')
  assert.equal(applicable(ws,{type:'vmess',transport:{type:'grpc'}}),false)
  assert.equal(applicable(ws,{type:'vmess',transport:{type:'ws'}}),true)
})
test('legacy WireGuard peers and Hysteria 2 responses follow the running core',()=>{
  const secretKey='a'.repeat(64),peer={publicKey:'b'.repeat(43)+'=',allowedIPs:['10.1.0.2/32'],keepAlive:20}
  const wg=(value)=>inboundProblem('wireguard',{secretKey,peers:[value]})
  assert.equal(wg(peer),'')
  assert.equal(wg({...peer,preSharedKey:'incomplete'}),'wgBadPsk')
  assert.equal(wg({...peer,keepAlive:-1}),'wgBadInterval')
  assert.equal(wg({...peer,allowedIPs:['10.1.0.2/33']}),'wgBadPeer')
  assert.equal(wg(null),'wireguardPeer')
  const hy=(core_type,masquerade)=>inboundProblem('hysteria2',{core_type,masquerade})
  assert.equal(hy('hysteria2',{type:'proxy',url:'https://example.org/'}),'')
  assert.equal(hy('hysteria2',{type:'proxy',url:'file:///tmp'}),'hyBadResponse')
  assert.equal(hy('hysteria2',{type:'string',status_code:200}),'hyBadResponse')
  assert.equal(hy('xray',{type:'string',status_code:204}),'')
  assert.equal(hy('xray',{type:'string',status_code:603}),'hyBadResponse')
  assert.equal(hy('sing-box',{type:'file',directory:'/srv/www'}),'')
})
test('core changes translate portable TCP options and reject lossy conversions',()=>{
  const node={type:'http',core_type:'sing-box',tcp_keep_alive:'2m',tcp_keep_alive_interval:'45s',tcp_fast_open:true,tcp_multi_path:false}
  const x=switchInboundCore(node,'xray')
  assert.deepEqual(x.blocked,[])
  assert.deepEqual(x.result.streamSettings.sockopt,{tcpKeepAliveIdle:120,tcpKeepAliveInterval:45,tcpFastOpen:true,tcpMptcp:false})
  assert.deepEqual(switchInboundCore(x.result,'sing-box').result,{...node,tcp_keep_alive:'120s'})
  const mixed=switchInboundCore({...node,tcp_keep_alive:'1m15s'},'xray')
  assert.equal(mixed.result.streamSettings.sockopt.tcpKeepAliveIdle,75)
  const grpc=switchInboundCore({type:'vmess',core_type:'sing-box',transport:{type:'grpc',idle_timeout:'1h5m9s'}},'xray')
  assert.equal(grpc.result.transport.idle_timeout,3909)
  assert.deepEqual(switchInboundCore({...node,tcp_keep_alive:'1500ms'},'xray').blocked,['tcp_keep_alive'])
  assert.deepEqual(switchInboundCore({type:'mixed',core_type:'xray',streamSettings:{sockopt:{tcpFastOpen:256}}},'sing-box').blocked,['streamSettings'])
})

test('the first screen keeps required inputs and excludes transport settings', () => {
  const basic=(type,xray=false)=>protocolFields('inbound',type,xray).filter(f=>basicField(type,f.path)).map(f=>f.path).sort()
  assert.deepEqual(basic('tun'),['address'])
  assert.deepEqual(basic('wireguard',true),['settings.address'])
  assert.deepEqual(basic('hysteria'),['down_mbps','up_mbps'])
  assert.deepEqual(basic('direct'),['override_address','override_port'])
  assert.deepEqual(basic('dokodemo-door',true),['address','follow_redirect','port'])
  for(const type of ['vless','vmess','trojan','tuic','hysteria2','naive','socks','mixed']){
    for(const xray of [false,true])assert.deepEqual(basic(type,xray),[])
  }
  assert.ok(basicProblem('tun','invalidPrefix'))
  assert.ok(!basicProblem('vless','invalidPath'))
})

test('Xray forms patch one field, preserve stream options, and leave legacy layouts intact',()=>{
  assert.equal(Object.keys(nativeProtocols).length,9)
  for(const protocol of Object.keys(nativeProtocols)){
    const config=newNativeExit(protocol)
    assert.equal(nativeForm(config),protocol)
    const fields=protocolFields('native',protocol,false,false,config.streamSettings?.security)
    assert.ok(fields.length && !fields.some(f=>f.path.includes('Settings.path')))
    if(protocol==='wireguard')continue
    assert.equal(nativeProblem(config),'needHost')
    const updated=writeOption(config,fields[0],'127.0.0.1')
    assert.equal(updated.settings.address,'127.0.0.1')
    assert.equal(config.settings.address,undefined)
    assert.deepEqual(updated.streamSettings,config.streamSettings)
    assert.throws(()=>writeOption(updated,fields[1],65536))
    if(['http','socks'].includes(protocol)){
      assert.equal(nativeProblem(updated),'')
      assert.equal(nativeProblem(writeOption(updated,fields[2],'user')),'authPair')
    }
  }
  assert.equal(nativeForm({protocol:'socks',settings:{servers:[{}]}}),'')
  assert.equal(nativeForm({protocol:'vmess',settings:{vnext:[{}]}}),'')
  assert.equal(nativeForm({protocol:'masque',settings:{},streamSettings:{masqueSettings:{warp:{}}}}),'')
  assert.throws(()=>newNativeExit('invalid'))
})

test('the 20 protocols show the server listener, including transport overrides', () => {
  const tcp=['mixed','socks','http','vmess','vless','trojan','anytls','shadowtls','redirect']
  const udp=['hysteria','hysteria2','tuic','wireguard','masque']
  const both=['shadowsocks','naive','direct','tproxy','dokodemo-door']
  assert.deepEqual([...quickProtocols,...manualProtocols].map(p=>p.value).sort(),[...tcp,...udp,...both,'tun'].sort())
  for(const name of tcp)assert.equal(listenNetwork(name,{}),'TCP')
  for(const name of udp)assert.equal(listenNetwork(name,{}),'UDP')
  for(const name of both){
    assert.equal(listenNetwork(name,{}),'TCP + UDP')
    assert.equal(listenNetwork(name,{network:['udp']}),'UDP')
    assert.equal(listenNetwork(name,{network:'tcp'}),'TCP')
  }
  assert.equal(listenNetwork('tun',{}),'')
  assert.equal(listenNetwork('masque',{masque_alpn:'h2'}),'TCP')
  assert.equal(listenNetwork('naive',{},'quic'),'UDP')
  assert.equal(listenNetwork('naive',{},'https'),'TCP')
  assert.equal(listenNetwork('socks',{transport:{type:'kcp'}}),'UDP')
  assert.equal(listenNetwork('vless',{},'tls-xhttp-h3'),'UDP')
  assert.equal(inboundProblem('dokodemo-door',{follow_redirect:false,address:'localhost',port:70000}),'forwardPair')
  assert.equal(inboundProblem('hysteria',{up_mbps:-1,down_mbps:5}),'hyRates')
})

test('share links preserve existing query parameters and respect the QR byte limit', () => {
  assert.equal(subscriptionURL('https://a.example/sub/test?token=123&format=json#ok','v2rayn'),'https://a.example/sub/test?token=123&format=v2rayn#ok')
  assert.equal(linkProtocol('v2rayn://naive/token'),'v2rayN Naive')
  assert.equal(linkProtocol('socks4a://user@example.com:1080'),'SOCKS4a')
  assert.equal(qrLevel('a'.repeat(2331)),'M')
  assert.equal(qrLevel('中'.repeat(778)),'L')
  assert.equal(qrLevel('a'.repeat(2953)),'L')
  assert.equal(qrLevel('中'.repeat(985)),undefined)
  assert.equal(qrLevel(''),undefined)
})
