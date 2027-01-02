package util

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const MaxSubscriptionSize = 16 << 20

var subscriptionClient = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: SubscriptionRedirect,
}

func SubscriptionRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return http.ErrUseLastResponse
	}
	return nil
}

// Never include a subscription URL or its access token in errors or logs.
func GetExternalLink(link string) (string, error) {
	response, err := subscriptionClient.Get(link)
	if err != nil {
		return "", errors.New("subscription download failed; check the address and TLS certificate")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("subscription returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, MaxSubscriptionSize+1))
	if err != nil {
		return "", errors.New("subscription read failed")
	}
	if len(body) > MaxSubscriptionSize {
		return "", errors.New("subscription exceeds 16 MiB")
	}
	return SubscriptionText(string(body)), nil
}

func SubscriptionText(body string) string {
	trim := func(s string) string { return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "\ufeff")) }
	return trim(StrOrBase64Encoded(trim(body)))
}

func GetExternalSub(link string) ([]map[string]any, error) {
	data, err := GetExternalLink(link)
	if err != nil {
		return nil, err
	}
	var result []map[string]any
	if strings.HasPrefix(data, "{") {
		var config struct {
			Outbounds []map[string]any `json:"outbounds"`
		}
		if json.Unmarshal([]byte(data), &config) != nil {
			return nil, errors.New("invalid sing-box subscription")
		}
		for _, out := range config.Outbounds {
			if !PortableProxy(out) || NormalizeServer(out) != nil {
				continue
			}
			NormalizeSingBoxOutbound(out)
			if tag, _ := out["tag"].(string); strings.TrimSpace(tag) == "" {
				out["tag"] = linkTag("", nil, anyToString(out["type"]), anyToString(out["server"]), anyToInt(out["server_port"]), 0)
			}
			result = append(result, out)
		}
	} else {
		for _, line := range PreferNativeLinks(strings.Lines(data)) {
			if out, _, err := GetOutbound(line, 0); err == nil {
				result = append(result, *out)
			}
		}
	}
	if len(result) == 0 {
		return nil, errors.New("no compatible proxy nodes in subscription")
	}
	return result, nil
}
