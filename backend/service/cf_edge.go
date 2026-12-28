package service

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/agent"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

type EdgeResult struct {
	Target     string      `json:"target"`
	IP         string      `json:"ip"`
	Millis     int64       `json:"ms"`
	At         int64       `json:"at"`
	Candidates int         `json:"candidates"`
	Reason     string      `json:"reason,omitempty"`
	Probes     []EdgeProbe `json:"probes,omitempty"`
}

func edgeKey(domain string, port int) string {
	host, err := normalizeCDNDomain(domain)
	if err != nil || !slices.Contains(cloudflareHTTPSPorts, port) {
		return ""
	}
	return net.JoinHostPort(host, strconv.Itoa(port))
}

// Reuse the same link parser for enumeration and presentation. Neither operation
// changes a stored credential, a listener, DNS or an external subscription.
func edgeLink(raw string, pick func(string) string) string {
	if body, ok := strings.CutPrefix(raw, "vmess://"); ok {
		data, err := base64.StdEncoding.DecodeString(body)
		var v map[string]any
		if err != nil || json.Unmarshal(data, &v) != nil || v["tls"] != "tls" || (v["net"] != "ws" && v["net"] != "grpc") {
			return raw
		}
		host, _ := v["add"].(string)
		if sni, _ := v["sni"].(string); sni != "" && !strings.EqualFold(sni, host) {
			return raw
		}
		port, _ := strconv.Atoi(fmt.Sprint(v["port"]))
		if v["net"] == "grpc" && port != 443 {
			return raw
		}
		if ip := pick(edgeKey(host, port)); ip != "" {
			v["add"], v["sni"] = ip, host
			if v["host"] == nil || v["host"] == "" {
				v["host"] = host
			}
			data, err = json.Marshal(v)
			if err == nil {
				return "vmess://" + base64.StdEncoding.EncodeToString(data)
			}
		}
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "vless" && u.Scheme != "trojan") {
		return raw
	}
	q := u.Query()
	if q.Get("type") == "xhttp" && q.Get("extra") != "" {
		var extra map[string]any
		if json.Unmarshal([]byte(q.Get("extra")), &extra) != nil {
			return raw
		}
		download, _ := extra["downloadSettings"].(map[string]any)
		host, _ := download["address"].(string)
		port, _ := download["port"].(float64)
		tlsOpt, _ := download["tlsSettings"].(map[string]any)
		httpOpt, _ := download["xhttpSettings"].(map[string]any)
		if host == "" || download["security"] != "tls" || tlsOpt["serverName"] != host || httpOpt["host"] != host {
			return raw
		}
		ip := pick(edgeKey(host, int(port)))
		if ip == "" {
			return raw
		}
		download["address"] = ip
		encoded, err := json.Marshal(extra)
		if err != nil {
			return raw
		}
		q.Set("extra", string(encoded))
	} else {
		if q.Get("security") != "tls" || !slices.Contains([]string{"ws", "xhttp", "grpc"}, q.Get("type")) {
			return raw
		}
		host := u.Hostname()
		if sni := q.Get("sni"); sni != "" && !strings.EqualFold(host, sni) {
			return raw
		}
		port, _ := strconv.Atoi(u.Port())
		if q.Get("type") == "grpc" && port != 443 {
			return raw
		}
		ip := pick(edgeKey(host, port))
		if ip == "" {
			return raw
		}
		u.Host = net.JoinHostPort(ip, u.Port())
		if q.Get("sni") == "" {
			q.Set("sni", host)
		}
		field := "host"
		if q.Get("type") == "grpc" {
			field = "authority"
		}
		if q.Get(field) == "" {
			q.Set(field, host)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// Only local records contribute candidate names. No free-form IP ranges.
func CDNTargets() ([]string, error) {
	db := database.GetDB()
	found := map[string]bool{}
	var inbounds []model.Inbound
	if err := db.Select("options").Where("type IN ?", []string{"vless", "trojan"}).Find(&inbounds).Error; err != nil {
		return nil, err
	}
	for _, in := range inbounds {
		var options struct {
			CDN struct {
				Domain string
				Port   int
			}
		}
		if json.Unmarshal(in.Options, &options) == nil && options.CDN.Domain != "" {
			found[edgeKey(options.CDN.Domain, options.CDN.Port)] = true
		}
	}
	rows, err := db.Model(&model.Client{}).Select("links").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var links []struct{ Type, URI string }
		if json.Unmarshal(raw, &links) != nil {
			continue
		}
		for _, link := range links {
			if link.Type == "local" {
				edgeLink(link.URI, func(target string) string { found[target] = true; return "" })
			}
		}
	}
	delete(found, "")
	return slices.Sorted(maps.Keys(found)), rows.Err()
}

func runCF(ctx context.Context, options EdgeOptions) {
	ticker := time.NewTicker(4 * time.Minute)
	defer ticker.Stop()
	testCF(ctx, options)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			edgeMu.Lock()
			start := ctx.Err() == nil && !edgeState.Testing
			if start {
				edgeState.Testing = true
			}
			edgeMu.Unlock()
			if start {
				testCF(ctx, options)
			}
		}
	}
}

func testCF(ctx context.Context, options EdgeOptions) {
	targets := options.Targets
	configured, err := CDNTargets()
	results := make([]EdgeResult, 0, len(targets))
	for _, target := range targets {
		if ctx.Err() != nil {
			return
		}
		result := EdgeResult{Target: target, At: time.Now().Unix()}
		if err == nil && slices.Contains(configured, target) {
			result = measureEdge(ctx, target, options)
		} else {
			result.Reason = "removed"
		}
		results = append(results, result)
	}
	edgeMu.Lock()
	defer edgeMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	edgeState.Results = results
	edgeState.Testing = false
}

func eligibleAddresses(ips []net.IP) []string {
	var addresses []string
	for _, ip := range ips {
		if !cfNetwork(ip) {
			return nil
		}
		// Avoid publishing IPv6-only node links to IPv4-only clients.
		if ip.To4() != nil && !slices.Contains(addresses, ip.String()) && len(addresses) < 4 {
			addresses = append(addresses, ip.String())
		}
	}
	return addresses
}

type EdgeProbeRequest struct {
	Target string `json:"target"`
}
type EdgeSample struct {
	IP     string `json:"ip"`
	Millis int64  `json:"ms"`
	Hits   int    `json:"hits"`
	Colo   string `json:"colo,omitempty"`
}
type EdgeProbe struct {
	ID      uint         `json:"id"`
	State   string       `json:"state"`
	Samples []EdgeSample `json:"samples,omitempty"`
}

func readyEdgeProbe(id uint) bool {
	if (&SettingService{}).RequireControllerControl() != nil {
		return false
	}
	n, err := (&AgentService{}).Get(id)
	if err != nil || n == nil || !n.Online || !n.Managed || !slices.Contains(n.Report.Panel.Capabilities, agent.CapabilityEdgeProbe) {
		return false
	}
	return n.WSSecure
}

func resolveEdge(ctx context.Context, target string) []string {
	host, p, err := net.SplitHostPort(target)
	port, _ := strconv.Atoi(p)
	if err != nil || edgeKey(host, port) != target || host == "" {
		return nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil
	}
	return eligibleAddresses(ips)
}

// Only the hostname and port are sent over WSS. The probe resolves its own
// DNS, pins the eligible CF socket, and never follows redirects.
func ProbeCloudflare(ctx context.Context, req EdgeProbeRequest) (EdgeProbe, error) {
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	candidates := resolveEdge(ctx, req.Target)
	if len(candidates) == 0 {
		return EdgeProbe{State: "dns"}, nil
	}
	return sampleEdge(ctx, req.Target, candidates, true), nil
}

var edgeColo = regexp.MustCompile(`^[A-Z]{3}$`)

func edgeLocation(body []byte) (bool, string) {
	cn, colo := false, ""
	for line := range strings.SplitSeq(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "loc=CN" {
			cn = true
		}
		if value, ok := strings.CutPrefix(line, "colo="); ok && edgeColo.MatchString(value) {
			colo = value
		}
	}
	return cn, colo
}

func sampleEdge(ctx context.Context, target string, addresses []string, mainland bool) EdgeProbe {
	host, port, _ := net.SplitHostPort(target)
	report := EdgeProbe{State: "failed", Samples: make([]EdgeSample, len(addresses))}
	notCN := make([]bool, len(addresses))
	var wg sync.WaitGroup
	for i, ip := range addresses {
		wg.Go(func() {
			var samples []time.Duration
			sample := EdgeSample{IP: ip}
			d := net.Dialer{Timeout: 2 * time.Second}
			tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
				DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return d.DialContext(ctx, "tcp4", net.JoinHostPort(ip, port))
				}}
			defer tr.CloseIdleConnections()
			for range 3 {
				if ctx.Err() != nil {
					break
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+target+"/cdn-cgi/trace", nil)
				if err != nil {
					break
				}
				start := time.Now()
				res, err := tr.RoundTrip(req)
				if err != nil {
					continue
				}
				elapsed := time.Since(start)
				body, readErr := io.ReadAll(io.LimitReader(res.Body, 4096))
				res.Body.Close()
				if readErr != nil || res.StatusCode != http.StatusOK || res.Header.Get("CF-Ray") == "" {
					continue
				}
				cn, colo := edgeLocation(body)
				if mainland && !cn {
					notCN[i] = true
					continue
				}
				sample.Colo = colo
				samples = append(samples, elapsed)
			}
			sample.Hits = len(samples)
			_, sample.Millis = bestEdge([]string{ip}, [][]time.Duration{samples})
			report.Samples[i] = sample
		})
	}
	wg.Wait()
	if slices.Contains(notCN, true) {
		report.State = "not_cn"
	}
	for _, sample := range report.Samples {
		if sample.Millis > 0 {
			report.State = "ok"
			break
		}
	}
	return report
}

func measureEdge(ctx context.Context, target string, opts EdgeOptions) EdgeResult {
	result := EdgeResult{Target: target, At: time.Now().Unix()}
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	addresses := resolveEdge(ctx, target)
	result.Candidates = len(addresses)
	if len(addresses) == 0 {
		result.Reason = "dns"
		return result
	}
	ids := opts.Probes
	if !opts.Mainland {
		ids = []uint{0}
	}
	if len(ids) == 0 || len(ids) > 3 {
		result.Reason = "offline"
		return result
	}
	result.Probes = make([]EdgeProbe, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			if id == 0 {
				local, stop := context.WithTimeout(ctx, 9*time.Second)
				defer stop()
				result.Probes[i] = sampleEdge(local, target, addresses, opts.Mainland)
				return
			}
			result.Probes[i] = EdgeProbe{ID: id, State: "offline"}
			if !readyEdgeProbe(id) {
				return
			}
			reply, err := (&AgentService{}).dispatchRPCContext(ctx, id, agent.RPCMethodEdgeProbe, EdgeProbeRequest{Target: target}, "network-center", false)
			var p EdgeProbe
			if err == nil && reply != nil && len(reply.Payload) <= 2048 && json.Unmarshal(reply.Payload, &p) == nil {
				result.Probes[i] = validatedProbe(id, p)
			}
		})
	}
	wg.Wait()
	result.IP, result.Millis = rankEdges(addresses, result.Probes)
	if result.IP == "" {
		result.Reason = "quorum"
		if len(result.Probes) == 1 && result.Probes[0].State != "ok" {
			result.Reason = result.Probes[0].State
		}
	}
	return result
}

func validatedProbe(id uint, p EdgeProbe) EdgeProbe {
	bad := EdgeProbe{ID: id, State: "failed"}
	if len(p.Samples) > 4 || !slices.Contains([]string{"ok", "dns", "failed", "not_cn"}, p.State) {
		return bad
	}
	seen := map[string]bool{}
	for _, s := range p.Samples {
		ip := net.ParseIP(s.IP)
		if ip.To4() == nil || !cfNetwork(ip) || ip.String() != s.IP || seen[s.IP] || s.Hits < 0 || s.Hits > 3 || s.Millis < 0 || s.Millis > 9000 || (s.Colo != "" && !edgeColo.MatchString(s.Colo)) {
			return bad
		}
		seen[s.IP] = true
	}
	p.ID = id
	return p
}

// Count one vote per location. Only the controller's own eligible DNS records
// may be published. Prefer broader coverage, then the lower median TTFB.
func rankEdges(addresses []string, probes []EdgeProbe) (string, int64) {
	chosen, best, coverage := "", int64(0), 0
	for _, addr := range addresses {
		var times []int64
		for _, p := range probes {
			if p.State != "ok" {
				continue
			}
			for _, s := range p.Samples {
				if s.IP == addr && s.Hits >= 2 && s.Millis > 0 {
					times = append(times, s.Millis)
					break
				}
			}
		}
		if len(times) <= len(probes)/2 {
			continue
		}
		slices.Sort(times)
		ms := times[len(times)/2]
		if len(times) > coverage || len(times) == coverage && (best == 0 || ms < best || ms == best && addr < chosen) {
			chosen, best, coverage = addr, ms, len(times)
		}
	}
	return chosen, best
}

func bestEdge(addresses []string, samples [][]time.Duration) (string, int64) {
	var best time.Duration
	var chosen string
	for i, group := range samples {
		if len(group) < 2 {
			continue
		}
		slices.Sort(group)
		elapsed := group[len(group)/2]
		if elapsed > 0 && (best == 0 || elapsed < best) {
			best, chosen = elapsed, addresses[i]
		}
	}
	if chosen == "" {
		return "", 0
	}
	return chosen, max(1, best.Milliseconds())
}

func preferredEdge(target string) string {
	if target == "" {
		return ""
	}
	edgeMu.RLock()
	defer edgeMu.RUnlock()
	for _, r := range edgeState.Results {
		if age := time.Now().Unix() - r.At; r.Target == target && age >= 0 && age < 300 {
			return r.IP
		}
	}
	return ""
}
func cfReady() bool {
	edgeMu.RLock()
	defer edgeMu.RUnlock()
	return len(edgeState.Results) > 0
}

func CFShareLink(raw string) string {
	if !cfReady() {
		return raw
	}
	return edgeLink(raw, preferredEdge)
}

func presentClientLinks(clients []model.Client) {
	if !cfReady() {
		return
	}
	for i, c := range clients {
		var links []map[string]string
		if json.Unmarshal(c.Links, &links) != nil {
			continue
		}
		changed := false
		for _, link := range links {
			if link["type"] == "local" {
				uri := CFShareLink(link["uri"])
				if uri != link["uri"] {
					link["uri"] = uri
					changed = true
				}
			}
		}
		if changed {
			clients[i].Links, _ = json.Marshal(links)
		}
	}
}

// Apply the same choice to local sing-box and Clash subscriptions.
func CFOutbound(out map[string]any) {
	if !cfReady() {
		return
	}
	host, _ := out["server"].(string)
	port, _ := strconv.Atoi(fmt.Sprint(out["server_port"]))
	transport, _ := out["transport"].(map[string]any)
	tlsOpt, _ := out["tls"].(map[string]any)
	if (out["type"] != "vless" && out["type"] != "trojan" && out["type"] != "vmess") || tlsOpt["enabled"] != true || tlsOpt["reality"] != nil ||
		(transport["type"] != "ws" && transport["type"] != "grpc") {
		return
	}
	if sni, _ := tlsOpt["server_name"].(string); sni != "" && !strings.EqualFold(host, sni) {
		return
	}
	if transport["type"] == "grpc" && port != 443 {
		return
	}
	ip := preferredEdge(edgeKey(host, port))
	if ip == "" {
		return
	}
	tlsOpt = maps.Clone(tlsOpt)
	tlsOpt["server_name"] = host
	out["tls"] = tlsOpt
	out["server"] = ip
	if transport["type"] == "ws" {
		transport = maps.Clone(transport)
		headers, _ := transport["headers"].(map[string]any)
		headers = maps.Clone(headers)
		if headers == nil {
			headers = map[string]any{}
		}
		if headers["Host"] == nil && headers["host"] == nil {
			headers["Host"] = host
		}
		transport["headers"] = headers
		out["transport"] = transport
	}
}
