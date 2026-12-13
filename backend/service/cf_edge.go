package service

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

type EdgeResult struct {
	Target     string `json:"target"`
	IP         string `json:"ip"`
	Millis     int64  `json:"ms"`
	At         int64  `json:"at"`
	Candidates int    `json:"candidates"`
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

func runCF(ctx context.Context, targets []string) {
	testCF(ctx, targets)
	ticker := time.NewTicker(4 * time.Minute)
	defer ticker.Stop()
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
				testCF(ctx, targets)
			}
		}
	}
}

func testCF(ctx context.Context, targets []string) {
	configured, err := CDNTargets()
	results := make([]EdgeResult, 0, len(targets))
	for _, target := range targets {
		if ctx.Err() != nil {
			return
		}
		result := EdgeResult{Target: target, At: time.Now().Unix()}
		if err == nil && slices.Contains(configured, target) {
			result = measureEdge(ctx, target)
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

func measureEdge(ctx context.Context, target string) EdgeResult {
	result := EdgeResult{Target: target, At: time.Now().Unix()}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return result
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return result
	}
	addresses := eligibleAddresses(ips)
	result.Candidates = len(addresses)
	samples := make([][]time.Duration, len(addresses))
	var wg sync.WaitGroup
	for i, ip := range addresses {
		wg.Go(func() {
			d := net.Dialer{Timeout: 2 * time.Second}
			tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12},
				DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
					return d.DialContext(ctx, "tcp4", net.JoinHostPort(ip, port))
				}}
			defer tr.CloseIdleConnections()
			// RoundTrip never follows a redirect, and TLS authenticates the configured name.
			for range 3 {
				req, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+target+"/cdn-cgi/trace", nil)
				if e != nil {
					return
				}
				start := time.Now()
				res, e := tr.RoundTrip(req)
				if e != nil {
					continue
				}
				elapsed := time.Since(start)
				res.Body.Close()
				if res.StatusCode == http.StatusOK && res.Header.Get("CF-Ray") != "" {
					samples[i] = append(samples[i], elapsed)
				}
			}
		})
	}
	wg.Wait()
	result.IP, result.Millis = bestEdge(addresses, samples)
	return result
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
		if r.Target == target && time.Now().Unix()-r.At < 300 {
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
