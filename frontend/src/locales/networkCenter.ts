export const networkCenterZh = {
 title:'网络中心', overview:'本机状态', discovery:'内网发现', edge:'CF 优选', protection:'统一防护', inventory:'代理清单',
 local:'本机', targets:'受管服务器', all:'全部可用', online:'可用', unsupported:'需在线、已绑定且支持新版管理接口', secure:'远程管理需要完整主控和 WSS 连接。离线服务器不会收到变更。',
 on:'已启用', off:'已关闭', enable:'启用', save:'保存', refresh:'刷新', apply:'应用到所选服务器', preview:'预览策略', applied:'已应用', current:'当前', proposed:'拟应用', wait:'读取中', noData:'暂无数据',
 lanHint:'同一局域网的机器都开启发现后，会每 10 秒公布自己的面板端口。35 秒没有更新的记录会自动移除。',
 lanToggle:'在私有 IPv4 网络中公布并发现 1S-UI', interfaces:'参与发现的网卡', lanEmpty:'尚未收到其他面板的广播', pair:'发起配对', seen:'最后收到', lanTrust:'请先核对地址。首次配对使用一次性凭据，绑定后由 Agent 主动连接并在断线后重连。', servers:'台',
 cfHint:'从已有 TLS 节点选择域名。每 4 分钟从本机测试该域名解析出的 Cloudflare IPv4 地址，优先使用响应更快的地址。分享与订阅保留原域名的 Host 和 SNI。',
 cfEmpty:'暂无可优选的节点。请先配置带域名的 TLS WebSocket、gRPC 或 XHTTP 节点。', cfFallback:'未通过验证，使用原域名', cfWaiting:'尚未检测', cfTest:'立即优选', cfBusy:'正在测量', cfMax:'最多选择 8 个域名和端口组合', cfTarget:'域名与端口', cfIP:'优选地址', cfTime:'响应时间', cfLast:'测量时间', cfCount:'候选', cfExpired:'节点已移除，请取消勾选',
 ccTitle:'CC 防护', ccHint:'按来源 IP 限制面板与订阅请求，超过限额返回 HTTP 429。非 Cloudflare 反代会按反代地址合并计数。', ccRate:'每个 IP 的请求数 / 秒', blocked:'本机已限流请求',
 udpTitle:'UDP Flood 防护', udpHint:'仅保护指定 UDP 服务端口。需要 Linux、nftables 和网络管理权限。请按实际业务峰值设定，主机限流无法避免上游带宽耗尽。', ports:'保护端口，逗号分隔', perIP:'每个 IP 包数 / 秒', total:'全部端口总包数 / 秒', missing:'本机未发现 nftables',
 guardHint:'预览会检查规则，应用会替换所选机器的两项防护策略。关闭开关再预览并应用即可撤销。', invalid:'检查端口和限额。端口范围 1–65535，最多 64 个，总包数须不低于单 IP 限额。', before:'现有策略', verified:'预览通过', rules:'查看 nftables 规则', read:'读取当前策略', system:'服务器', incompatible:'无法读取或执行策略',
 scan:'检查监听端口', scanHint:'只读取所选服务器的本地 TCP 监听、进程名和面板入站配置。SOCKS 和 mixed 端口按配置标注，进程推断需要人工确认。', empty:'未发现匹配的监听或代理配置', evidence:'判断依据', protocol:'协议', listener:'监听地址', process:'进程 / 标签', listening:'配置与监听匹配', configured:'仅有配置', possible:'疑似代理进程', proxy:'代理', stale:'数据已过期，使用原域名',
}

export const networkCenterEn: typeof networkCenterZh = {
 title:'Network center',overview:'Local status',discovery:'LAN discovery',edge:'CF selection',protection:'Protection',inventory:'Proxy inventory',
 local:'This server',targets:'Managed servers',all:'All available',online:'Available',unsupported:'Requires a connected, up-to-date managed panel',secure:'Remote management requires a full controller and WSS. Offline servers receive no changes.',
 on:'Enabled',off:'Disabled',enable:'Enable',save:'Save',refresh:'Refresh',apply:'Apply to selected servers',preview:'Preview policy',applied:'Applied',current:'Current',proposed:'Proposed',wait:'Loading',noData:'No data',
 lanHint:'Enable discovery on both panels on the same LAN. Each announces its port every 10 seconds. Entries expire after 35 seconds.',
 lanToggle:'Announce and discover 1S-UI on private IPv4 networks',interfaces:'Participating interfaces',lanEmpty:'Waiting for other panels',pair:'Pair',seen:'Last seen',lanTrust:'Verify the address first. Pair with a one-time credential. The agent connects outbound and reconnects automatically.',servers:'servers',
 cfHint:'Select a TLS node domain. Every four minutes this server compares the Cloudflare IPv4 addresses returned by DNS. Share links and subscriptions retain the original Host and SNI.',
 cfEmpty:'Configure a TLS WebSocket, gRPC or XHTTP node with a domain first.',cfFallback:'No verified address, using domain',cfWaiting:'Not measured',cfTest:'Test now',cfBusy:'Measuring',cfMax:'Select up to 8 domain and port pairs',cfTarget:'Domain and port',cfIP:'Selected address',cfTime:'Response',cfLast:'Measured',cfCount:'Candidates',cfExpired:'Node removed, deselect it',
 ccTitle:'CC protection',ccHint:'Limit panel and subscription requests per source IP. Excess requests receive HTTP 429. Other reverse proxies share one IP bucket.',ccRate:'Requests / second per IP',blocked:'Local requests limited',
 udpTitle:'UDP flood protection',udpHint:'Only selected UDP service ports. Requires Linux, nftables and network administration privileges. Allow for peak usage. Host limits cannot prevent upstream saturation.',ports:'UDP ports, comma separated',perIP:'Packets / second per IP',total:'Packets / second across all ports',missing:'nftables unavailable locally',
 guardHint:'Preview validates the rules. Apply replaces both policies on each selected server. To remove protection, turn it off, preview and apply.',invalid:'Check limits and ports. Use up to 64 ports in 1–65535 and an aggregate rate at least as high as the per-IP rate.',before:'Existing policy',verified:'Preview passed',rules:'View nftables rules',read:'Read current policy',system:'Server',incompatible:'Cannot read or apply policy',
 scan:'Check listeners',scanHint:'Uses local TCP listeners, process names and inbound configuration on selected servers. SOCKS and mixed are configuration labels. Process matches require confirmation.',empty:'No matching listeners or proxy settings',evidence:'Evidence',protocol:'Protocol',listener:'Listener',process:'Process / tag',listening:'Config and listener match',configured:'Configuration only',possible:'Possible proxy process',proxy:'Proxy',stale:'Expired, using domain',
}
