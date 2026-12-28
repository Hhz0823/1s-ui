import test from 'node:test'
import assert from 'node:assert/strict'
import {cfDomain,cfProblem,proxyFile} from '../src/utils/cloudflare.ts'

const e={kind:'node',domain:'Edge.Example.org.',port:443,transport:'ws',path:'/stream.v1',proxy:'nginx',listen_port:28080,loopback:true,usable:true}
const tunnel='11111111-2222-4333-8555-666666666666'
test('reverse proxy files preserve the loopback route and validate TLS',()=>{
  const nginx=proxyFile(e,'')
  for(const s of ['server_name edge.example.org;','location = /stream.v1','proxy_pass http://127.0.0.1:28080;','Upgrade $http_upgrade','return 404;']) assert.ok(nginx.includes(s),s)
  assert.match(proxyFile({...e,kind:'subscription',tls:true},''),/proxy_ssl_verify on;/)
  const grpc={...e,transport:'grpc',path:'App.Stream'}
  assert.match(proxyFile({...grpc,proxy:'caddy'},''),/reverse_proxy h2c:\/\/127\.0\.0\.1:28080/)
  assert.match(proxyFile(grpc,''),/grpc_pass grpc:\/\/127\.0\.0\.1:28080;/)
  const yaml=proxyFile({...e,proxy:'tunnel'},tunnel)
  assert.ok(yaml.includes("path: '^/stream\\.v1$'"))
  assert.ok(yaml.endsWith('  - service: http_status:404\n'))
  assert.equal(cfProblem({...grpc,proxy:'tunnel'},tunnel),'grpcPort')
  assert.equal(cfProblem({...grpc,port:8443},tunnel),'grpcPort')
})

test('invalid origin, port, template and hostname never produce downloadable settings',()=>{
  for(const domain of ['http://x.example.org','localhost','127.0.0.1','*.example.org','e.org; return 200','e.org\nroot /','-x.example.org','user:pass@e.org','a.b:123'])assert.equal(cfDomain(domain),'')
  for(const patch of [{path:'/../cfg'},{path:'/cdn-cgi/trace'},{path:'/x\nroute'},{path:'/a$host'},{proxy:'tunnel'}, {port:80},{port:8443,listen_port:8443},{listen_port:65536},{proxy:'unknown'},{usable:false}])assert.equal(proxyFile({...e,...patch},''),'')
  assert.ok(!proxyFile({...e,kind:'panel',path:'/private/panel/path'},'').includes('private'))
})
