package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
)

func SignedSubBase() string {
	v := strings.TrimSpace(os.Getenv("SUI_SIGNED_SUB_URL"))
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return ""
	}
	return strings.TrimRight(v, "/") + "/"
}

// Keep names out of public URLs. Names and creation dates bind links to
// their owner even if the panel later reuses the same numeric id.
func SubscriptionToken(c *model.Client) (string, error) {
	key, err := (&SettingService{}).GetSecret()
	if err != nil || len(key) == 0 {
		return "", fmt.Errorf("subscription signing key unavailable")
	}
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "1s-ui/sub/v1/%d/%d/%s", c.Id, c.CreatedAt, c.Name)
	return strconv.FormatUint(uint64(c.Id), 10) + "." + hex.EncodeToString(mac.Sum(nil)), nil
}

func SignedSubscriber(token string) (string, bool) {
	id, signature, ok := strings.Cut(token, ".")
	if !ok || len(signature) != 64 || SignedSubBase() == "" {
		return "", false
	}
	number, err := strconv.ParseUint(id, 10, 32)
	if err != nil || number == 0 {
		return "", false
	}
	var c model.Client
	if err = database.GetDB().Select("id", "name", "created_at").Where("id = ? AND enable = ?", number, true).Limit(1).Find(&c).Error; err != nil || c.Id == 0 {
		return "", false
	}
	want, err := SubscriptionToken(&c)
	if err != nil || !hmac.Equal([]byte(token), []byte(want)) {
		return "", false
	}
	return c.Name, true
}
