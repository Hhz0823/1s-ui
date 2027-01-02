package service

import (
	"crypto/tls"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util/common"

	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

var defaultConfig = `{
  "log": {
    "level": "info"
  },
  "dns": {
    "servers": [],
    "rules": []
  },
  "route": {
    "rules": [
		  {
        "action": "sniff"
      },
      {
        "protocol": [
          "dns"
        ],
        "action": "hijack-dns"
      }
    ]
  },
  "experimental": {}
}`

var defaultValueMap = map[string]string{
	"webListen":            "",
	"webDomain":            "",
	"webPort":              "2095",
	"secret":               common.Random(32),
	"webCertFile":          "",
	"webKeyFile":           "",
	"webPath":              "/app/",
	"webURI":               "",
	"sessionMaxAge":        "0",
	"trafficAge":           "30",
	"statsBucketSeconds":   "60",
	"timeLocation":         "Asia/Shanghai",
	"subListen":            "",
	"subPort":              "2096",
	"subPath":              "/sub/",
	"subDomain":            "",
	"subCertFile":          "",
	"subKeyFile":           "",
	"subUpdates":           "12",
	"subEncode":            "true",
	"subShowInfo":          "false",
	"subURI":               "",
	"subJsonExt":           "",
	"subClashExt":          "",
	"subClashNoDefGrp":     "false",
	"subClashSprtAll":      "false",
	"globalReset":          "",
	"globalResetLast":      "0",
	"congestionAlgo":       "",
	"qdisc":                "",
	"githubMirror":         "",
	"downloadLine":         downloadLineAuto,
	updateSourceKey:        "stable",
	"config":               defaultConfig,
	"version":              config.GetVersion(),
	agentEnrollmentKey:     "",
	monitorKeyHash:         "",
	monitorAppProxiesKey:   "true",
	monitorAppSpeedtestKey: "true",
	speedtestPortKey:       "5201",
	monitorAppClientKey:    "true",
	controllerModeKey:      controllerModeAuto,
}

type SettingService struct {
}

// One setting per protocol lets the settings editor merge concurrent changes
// without overwriting unrelated choices. Only shared inbound protocols qualify.
const nodeCorePrefix = "nodeCore."

func selectableProtocol(protocol string) bool {
	return slices.Contains(remoteQuickAddProtocols[model.CoreTypeSingBox], protocol) &&
		slices.Contains(remoteQuickAddProtocols[model.CoreTypeXray], protocol)
}

func defaultNodeCore(protocol string) string {
	if protocol == "hysteria2" {
		return model.CoreTypeHysteria
	}
	return model.CoreTypeSingBox
}

// Only expose these non-secret preferences in the panel's initial snapshot.
func (s *SettingService) NodeCores() (map[string]string, error) {
	var rows []model.Setting
	if err := database.GetDB().Where("key LIKE ?", nodeCorePrefix+"%").Find(&rows).Error; err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		proto := strings.TrimPrefix(row.Key, nodeCorePrefix)
		if selectableProtocol(proto) {
			values[proto] = row.Value
		}
	}
	return values, nil
}

func (s *SettingService) ApplyNodeCore(request *RemoteQuickAddRequest) error {
	protocol := strings.ToLower(strings.TrimSpace(request.Protocol))
	if strings.TrimSpace(request.CoreType) != "" || !selectableProtocol(protocol) {
		return nil
	}
	row, err := s.getSetting(nodeCorePrefix + protocol)
	if database.IsNotFound(err) {
		request.CoreType = defaultNodeCore(protocol)
		return nil
	}
	if err != nil {
		return err
	}
	request.CoreType = row.Value
	return nil
}

const frontendApplyMarker = ".frontend_apply_required"

var frontendEntrySettingKeys = map[string]struct{}{
	"webListen": {},
	"webPort":   {},
	"webPath":   {},
	"webDomain": {},
}

func (s *SettingService) GetAllSetting() (*map[string]string, error) {
	db := database.GetDB()
	settings := make([]*model.Setting, 0)
	err := db.Model(model.Setting{}).Find(&settings).Error
	if err != nil {
		return nil, err
	}
	allSetting := map[string]string{}

	for _, setting := range settings {
		if !strings.HasPrefix(setting.Key, topologyKey) {
			allSetting[setting.Key] = setting.Value
		}
	}

	for key, defaultValue := range defaultValueMap {
		if _, exists := allSetting[key]; !exists {
			err = s.saveSetting(key, defaultValue)
			if err != nil {
				return nil, err
			}
			allSetting[key] = defaultValue
		}
	}

	for _, proto := range remoteQuickAddProtocols[model.CoreTypeSingBox] {
		key := nodeCorePrefix + proto
		if _, ok := allSetting[key]; !ok && selectableProtocol(proto) {
			allSetting[key] = defaultNodeCore(proto)
		}
	}

	if listen, err := subListenOverride(); err != nil {
		return nil, err
	} else if listen != "" {
		allSetting["subListen"] = listen
	}

	// Due to security principles
	delete(allSetting, "secret")
	if base := SignedSubBase(); base != "" {
		allSetting["subURI"] = base
		allSetting["deploymentSignedSub"] = "true"
	}
	delete(allSetting, "config")
	delete(allSetting, "version")
	delete(allSetting, "globalResetLast")
	delete(allSetting, agentEnrollmentKey)
	delete(allSetting, monitorKeyHash)
	delete(allSetting, monitorAppProxiesKey)
	delete(allSetting, monitorAppSpeedtestKey)
	delete(allSetting, speedtestPortKey)
	delete(allSetting, controllerModeKey)
	delete(allSetting, clientLinkFormatKey)
	delete(allSetting, sdwanConfigKey)
	delete(allSetting, dnsRoutesKey)
	delete(allSetting, networkGuardKey)
	delete(allSetting, networkEdgeKey)
	delete(allSetting, hostTuneKey)
	delete(allSetting, xrayRoutesKey)
	delete(allSetting, linkKey)
	delete(allSetting, tsubasaKey)
	delete(allSetting, proxyClientSettingsKey)
	delete(allSetting, monitorAppClientKey)
	for key, value := range s.GetDeploymentStatus() {
		allSetting[key] = value
	}

	return &allSetting, nil
}

// PanelListenAddress uses the panel entry settings for built-in frontend
// deployments. Explicit API overrides still work in containers and OpenWrt.
func (s *SettingService) PanelListenAddress() (string, error) {
	if config.GetFrontendDir() == "" {
		port, err := config.GetAPIPort()
		return net.JoinHostPort(config.GetAPIListen(), strconv.Itoa(port)), err
	}

	listen, err := s.GetListen()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(os.Getenv("SUI_API_LISTEN")) != "" {
		listen = config.GetAPIListen()
	}
	var port int
	if strings.TrimSpace(os.Getenv("SUI_API_PORT")) != "" {
		port, err = config.GetAPIPort()
	} else {
		port, err = s.GetPort()
	}
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(listen, strconv.Itoa(port)), nil
}

func (s *SettingService) GetDeploymentStatus() map[string]string {
	listen, err := s.PanelListenAddress()
	if err != nil {
		listen = "invalid"
	}
	pending := FrontendEntryApplyRequired()
	status := map[string]string{
		"deploymentMode":            "split",
		"apiListen":                 listen,
		"frontendEntryManagedBy":    "nginx",
		"frontendApplyRequired":     strconv.FormatBool(pending),
		"frontendApplyMessage":      "frontend entry is applied by the managed nginx gateway",
		"frontendGatewayConfigPath": "/etc/nginx/sites-available/s-ui-frontend.conf",
		"frontendRuntimeConfigPath": frontendRuntimeConfigPath,
	}
	if config.GetFrontendDir() != "" {
		status["deploymentMode"] = "native"
		status["frontendEntryManagedBy"] = "s-ui"
		status["frontendGatewayConfigPath"] = ""
		status["frontendRuntimeConfigPath"] = "/.well-known/1s-ui/config.js"
		status["frontendApplyMessage"] = "the panel serves the frontend and API"
		if pending {
			status["frontendApplyMessage"] = "restart the panel to apply the frontend entry settings"
		}
	} else if pending {
		status["frontendApplyMessage"] = "frontend entry settings changed; apply the managed nginx frontend gateway"
	}
	return status
}

func frontendApplyMarkerPath() string {
	return filepath.Join(config.GetDBFolderPath(), frontendApplyMarker)
}

func FrontendEntryApplyRequired() bool {
	_, err := os.Stat(frontendApplyMarkerPath())
	return err == nil
}

func MarkFrontendEntryApplyRequired() error {
	if err := os.MkdirAll(config.GetDBFolderPath(), 0740); err != nil {
		return err
	}
	return os.WriteFile(frontendApplyMarkerPath(), []byte("apply frontend entry settings\n"), 0600)
}

func ClearFrontendEntryApplyRequired() error {
	err := os.Remove(frontendApplyMarkerPath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func frontendEntrySettingsChanged(data json.RawMessage) (bool, error) {
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(data, &settings); err != nil {
		return false, err
	}
	for key := range settings {
		if _, ok := frontendEntrySettingKeys[key]; ok {
			return true, nil
		}
	}
	return false, nil
}

func (s *SettingService) ResetSettings() error {
	db := database.GetDB()
	return db.Where("1 = 1").Delete(model.Setting{}).Error
}

func (s *SettingService) getSetting(key string) (*model.Setting, error) {
	db := database.GetDB()
	setting := &model.Setting{}
	err := db.Model(model.Setting{}).Where("key = ?", key).First(setting).Error
	if err != nil {
		return nil, err
	}
	return setting, nil
}

func (s *SettingService) getString(key string) (string, error) {
	setting, err := s.getSetting(key)
	if database.IsNotFound(err) {
		value, ok := defaultValueMap[key]
		if !ok {
			return "", common.NewErrorf("key <%v> not in defaultValueMap", key)
		}
		return value, nil
	} else if err != nil {
		return "", err
	}
	return setting.Value, nil
}

func (s *SettingService) saveSetting(key string, value string) error {
	setting, err := s.getSetting(key)
	db := database.GetDB()
	if database.IsNotFound(err) {
		return db.Create(&model.Setting{
			Key:   key,
			Value: value,
		}).Error
	} else if err != nil {
		return err
	}
	setting.Key = key
	setting.Value = value
	return db.Save(setting).Error
}

func (s *SettingService) setString(key string, value string) error {
	return s.saveSetting(key, value)
}

func (s *SettingService) getBool(key string) (bool, error) {
	str, err := s.getString(key)
	if err != nil {
		return false, err
	}
	return strconv.ParseBool(str)
}

// func (s *SettingService) setBool(key string, value bool) error {
// 	return s.setString(key, strconv.FormatBool(value))
// }

func (s *SettingService) getInt(key string) (int, error) {
	str, err := s.getString(key)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(str)
}

func (s *SettingService) setInt(key string, value int) error {
	return s.setString(key, strconv.Itoa(value))
}
func (s *SettingService) GetListen() (string, error) {
	return s.getString("webListen")
}

func (s *SettingService) GetWebDomain() (string, error) {
	return s.getString("webDomain")
}

func (s *SettingService) GetPort() (int, error) {
	return s.getInt("webPort")
}

func (s *SettingService) SetPort(port int) error {
	if port < 1 || port > 65535 {
		return common.NewError("panel port must be between 1 and 65535")
	}
	return s.setInt("webPort", port)
}

func (s *SettingService) SetWebListen(listen string) error {
	return s.setString("webListen", strings.TrimSpace(listen))
}

func (s *SettingService) SetWebDomain(domain string) error {
	return s.setString("webDomain", strings.TrimSpace(domain))
}

func (s *SettingService) SetWebURI(uri string) error {
	return s.setString("webURI", strings.TrimSpace(uri))
}

func (s *SettingService) GetCertFile() (string, error) {
	return s.getString("webCertFile")
}

func (s *SettingService) GetKeyFile() (string, error) {
	return s.getString("webKeyFile")
}

func (s *SettingService) GetWebPath() (string, error) {
	webPath, err := s.getString("webPath")
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(webPath, "/") {
		webPath = "/" + webPath
	}
	if !strings.HasSuffix(webPath, "/") {
		webPath += "/"
	}
	return webPath, nil
}

func (s *SettingService) SetWebPath(webPath string) error {
	webPath, err := validateFrontendPanelPath(webPath)
	if err != nil {
		return err
	}
	return s.setString("webPath", webPath)
}

func (s *SettingService) GetSecret() ([]byte, error) {
	secret, err := s.getString("secret")
	if secret == defaultValueMap["secret"] {
		err := s.saveSetting("secret", secret)
		if err != nil {
			logger.Warning("save secret failed:", err)
		}
	}
	return []byte(secret), err
}

func (s *SettingService) GetSessionMaxAge() (int, error) {
	return s.getInt("sessionMaxAge")
}

func (s *SettingService) GetTrafficAge() (int, error) {
	return s.getInt("trafficAge")
}

func (s *SettingService) GetStatsBucketSeconds() (int64, error) {
	v, err := s.getInt("statsBucketSeconds")
	if err != nil {
		return 0, err
	}
	if v < 1 {
		def, _ := strconv.Atoi(defaultValueMap["statsBucketSeconds"])
		return int64(def), nil
	}
	return int64(v), nil
}

func (s *SettingService) GetTimeLocation() (*time.Location, error) {
	l, err := s.getString("timeLocation")
	if err != nil {
		return nil, err
	}
	if runtime.GOOS == "windows" {
		l = "Local"
	}
	location, err := time.LoadLocation(l)
	if err != nil {
		defaultLocation := defaultValueMap["timeLocation"]
		logger.Errorf("location <%v> not exist, using default location: %v", l, defaultLocation)
		if location, err = time.LoadLocation(defaultLocation); err != nil {
			// Without any zone data the panel still starts, in UTC.
			logger.Error("no time zone data, using UTC: ", err)
			return time.UTC, nil
		}
	}
	return location, nil
}

// Only Lite deployments can pin the listener. An explicit empty or wildcard
// address must not fall back to listening on every interface.
func subListenOverride() (string, error) {
	if !OpenWrtLite {
		return "", nil
	}
	raw, set := os.LookupEnv("SUI_SUB_LISTEN")
	if !set {
		return "", nil
	}
	ip := net.ParseIP(strings.TrimSpace(raw))
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() || ip.Equal(net.IPv4bcast) {
		return "", common.NewError("SUI_SUB_LISTEN requires a specific unicast IP address")
	}
	return ip.String(), nil
}

func (s *SettingService) GetSubListen() (string, error) {
	if listen, err := subListenOverride(); err != nil || listen != "" {
		return listen, err
	}
	return s.getString("subListen")
}

func (s *SettingService) GetSubPort() (int, error) {
	return s.getInt("subPort")
}

func (s *SettingService) SetSubPort(subPort int) error {
	return s.setInt("subPort", subPort)
}

func (s *SettingService) GetSubPath() (string, error) {
	subPath, err := s.getString("subPath")
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(subPath, "/") {
		subPath = "/" + subPath
	}
	if !strings.HasSuffix(subPath, "/") {
		subPath += "/"
	}
	return subPath, nil
}

func (s *SettingService) SetSubPath(subPath string) error {
	if !strings.HasPrefix(subPath, "/") {
		subPath = "/" + subPath
	}
	if !strings.HasSuffix(subPath, "/") {
		subPath += "/"
	}
	return s.setString("subPath", subPath)
}

func (s *SettingService) GetSubDomain() (string, error) {
	return s.getString("subDomain")
}

func (s *SettingService) GetSubCertFile() (string, error) {
	return s.getString("subCertFile")
}

func (s *SettingService) GetSubKeyFile() (string, error) {
	return s.getString("subKeyFile")
}

func (s *SettingService) GetSubUpdates() (int, error) {
	return s.getInt("subUpdates")
}

func (s *SettingService) GetSubEncode() (bool, error) {
	return s.getBool("subEncode")
}

func (s *SettingService) GetSubShowInfo() (bool, error) {
	return s.getBool("subShowInfo")
}

func (s *SettingService) GetSubURI() (string, error) {
	return s.getString("subURI")
}

func (s *SettingService) GetGlobalReset() (string, error) {
	return s.getString("globalReset")
}

func (s *SettingService) GetGlobalResetLast() (int64, error) {
	str, err := s.getString("globalResetLast")
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(str, 10, 64)
}

func (s *SettingService) SetGlobalResetLast(value int64) error {
	return s.setString("globalResetLast", strconv.FormatInt(value, 10))
}

func (s *SettingService) GetFinalSubURI(host string) (string, error) {
	allSetting, err := s.GetAllSetting()
	if err != nil {
		return "", err
	}
	SubURI := (*allSetting)["subURI"]
	if SubURI != "" {
		return SubURI, nil
	}
	protocol := "http"
	if (*allSetting)["subKeyFile"] != "" && (*allSetting)["subCertFile"] != "" {
		protocol = "https"
	}
	if (*allSetting)["subDomain"] != "" {
		host = (*allSetting)["subDomain"]
	}
	port := ":" + (*allSetting)["subPort"]
	if (port == ":80" && protocol == "http") || (port == ":443" && protocol == "https") {
		port = ""
	}
	return protocol + "://" + host + port + (*allSetting)["subPath"], nil
}

func (s *SettingService) GetConfig() (string, error) {
	return s.getString("config")
}

func (s *SettingService) SetConfig(config string) error {
	return s.setString("config", config)
}

func (s *SettingService) SaveConfig(tx *gorm.DB, config json.RawMessage) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(config, &fields); err != nil || len(fields) == 0 {
		return common.NewError("core configuration must be a non-empty object")
	}
	for key, value := range fields {
		switch key {
		case "log", "dns", "ntp", "route", "experimental", "certificate":
			if value[0] != '{' && string(value) != "null" {
				return common.NewErrorf("%s must be an object", key)
			}
		case "certificate_providers", "http_clients", "network_namespaces":
			if value[0] != '[' && string(value) != "null" {
				return common.NewErrorf("%s must be an array", key)
			}
		case "inbounds", "outbounds", "endpoints", "services":
			var resources []json.RawMessage
			if err := json.Unmarshal(value, &resources); err != nil || len(resources) > 0 {
				return common.NewErrorf("edit %s in its own resource editor", key)
			}
		default:
			return common.NewErrorf("unsupported core configuration field %q", key)
		}
	}
	configs, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return tx.Where(model.Setting{Key: "config"}).Assign(model.Setting{Value: string(configs)}).FirstOrCreate(&model.Setting{}).Error
}

// The editor and scheduler must accept the same five/six-field cron syntax.
var ResetCronParser = cron.NewParser(cron.SecondOptional | cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor)

func (s *SettingService) Save(tx *gorm.DB, data json.RawMessage) error {
	var raw map[string]*string
	if err := json.Unmarshal(data, &raw); err != nil || len(raw) == 0 {
		return common.NewError("settings must be a non-empty object of strings")
	}
	settings := make(map[string]string, len(raw))
	for key, value := range raw {
		if value == nil {
			return common.NewErrorf("missing setting value for %s", key)
		}
		v := *value
		switch key {
		case "secret", "config", "version", "globalResetLast":
			return common.NewErrorf("read-only setting %s", key)
		case "sessionMaxAge", "trafficAge", "statsBucketSeconds", "subUpdates":
			n, err := strconv.ParseInt(v, 10, 32)
			if err != nil || n < 0 || strconv.FormatInt(n, 10) != v || (key == "statsBucketSeconds" && n == 0) || (key == "sessionMaxAge" && n > 2147483647/60) {
				return common.NewErrorf("invalid integer for %s", key)
			}
		case "subEncode", "subShowInfo", "subClashNoDefGrp", "subClashSprtAll":
			if v != "true" && v != "false" {
				return common.NewErrorf("%s requires true or false", key)
			}
		case "globalReset":
			v = strings.TrimSpace(v)
			if v != "" && v != "off" {
				if _, err := ResetCronParser.Parse(v); err != nil {
					return common.NewErrorf("invalid traffic reset schedule: %v", err)
				}
			}
		case "timeLocation":
			v = strings.TrimSpace(v)
			if _, err := time.LoadLocation(v); err != nil || v == "" {
				return common.NewError("invalid time zone")
			}
		}
		settings[key] = v
	}
	var err error
	if err = validatePanelTLS(tx, settings); err != nil {
		return err
	}
	if err = validateBuiltInSubSettings(tx, settings); err != nil {
		return err
	}
	for key, obj := range settings {
		if protocol, ok := strings.CutPrefix(key, nodeCorePrefix); ok {
			if !selectableProtocol(protocol) || !slices.Contains(remoteQuickAddProtocols[obj], protocol) {
				return common.NewErrorf("unsupported inbound protocol/core combination %q / %q", protocol, obj)
			}
			if err := tx.Where(&model.Setting{Key: key}).Assign(model.Setting{Value: obj}).FirstOrCreate(&model.Setting{}).Error; err != nil {
				return err
			}
			continue
		}
		if SignedSubBase() != "" {
			switch key {
			case "subURI", "subListen", "subPort", "subDomain", "subPath", "subCertFile", "subKeyFile":
				continue
			}
		}
		// Do not let the generic form update internal or plugin-owned rows.
		if _, ok := defaultValueMap[key]; !ok {
			continue
		}
		switch key {
		case controllerModeKey, agentEnrollmentKey, monitorKeyHash, monitorAppProxiesKey, monitorAppSpeedtestKey, speedtestPortKey, monitorAppClientKey:
			continue
		}
		// Correct Pathes start and ends with `/`
		if key == "webPath" {
			obj, err = validateFrontendPanelPath(obj)
			if err != nil {
				return err
			}
		} else if key == "subPath" {
			if !strings.HasPrefix(obj, "/") {
				obj = "/" + obj
			}
			if !strings.HasSuffix(obj, "/") {
				obj += "/"
			}
		}
		if key == "githubMirror" {
			obj, err = normalizeGitHubMirror(obj)
			if err != nil {
				return err
			}
		}
		if key == updateSourceKey && !validUpdateSource(obj) {
			return common.NewError("invalid panel update source")
		}
		if key == "downloadLine" {
			obj, err = normalizeDownloadLine(obj)
			if err != nil {
				return err
			}
		}
		if key == "webPort" {
			port, parseErr := strconv.Atoi(obj)
			if parseErr != nil || port < 1 || port > 65535 {
				return common.NewError("panel port must be between 1 and 65535")
			}
		}

		// Delete all stats if it is set to 0
		if key == "trafficAge" && obj == "0" {
			err = tx.Where("id > 0").Delete(model.Stats{}).Error
			if err != nil {
				return err
			}
		}
		err = tx.Where(&model.Setting{Key: key}).Assign(map[string]any{"value": obj}).FirstOrCreate(&model.Setting{}).Error
		if err != nil {
			return err
		}
	}
	return err
}

// GetGitHubMirror is the mirror the administrator set for GitHub downloads,
// as a prefix to put before github.com URLs, or "".
func (s *SettingService) GetGitHubMirror() (string, error) {
	value, err := s.getString("githubMirror")
	if err != nil {
		return "", err
	}
	return normalizeGitHubMirror(value)
}

// normalizeGitHubMirror accepts an http(s) prefix such as
// "https://ghfast.top" and returns it ending in "/", ready to put before a
// github.com URL.
func normalizeGitHubMirror(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", common.NewError("GitHub mirror must be an http(s) address such as https://ghfast.top/")
	}
	if !strings.HasSuffix(value, "/") {
		value += "/"
	}
	return value, nil
}

// Download lines for panel updates and Xray-core installs:
//   - auto: GitHub first; a mirror takes over when GitHub fails or is too slow.
//   - github: GitHub and the administrator's mirror only.
//   - cn: the mirrors first (for servers in mainland China), GitHub last.
const (
	downloadLineAuto   = "auto"
	downloadLineGitHub = "github"
	downloadLineCN     = "cn"
)

// GetDownloadLine is the download line chosen under Settings.
func (s *SettingService) GetDownloadLine() (string, error) {
	value, err := s.getString("downloadLine")
	if err != nil {
		return downloadLineAuto, err
	}
	return normalizeDownloadLine(value)
}

func normalizeDownloadLine(value string) (string, error) {
	switch value = strings.ToLower(strings.TrimSpace(value)); value {
	case "":
		return downloadLineAuto, nil
	case downloadLineAuto, downloadLineGitHub, downloadLineCN:
		return value, nil
	}
	return downloadLineAuto, common.NewError("download line must be auto, github or cn")
}

func (s *SettingService) GetSubJsonExt() (string, error) {
	return s.getString("subJsonExt")
}

func (s *SettingService) GetSubClashExt() (string, error) {
	return s.getString("subClashExt")
}

func (s *SettingService) GetSubClashNoDefGrp() (bool, error) {
	return s.getBool("subClashNoDefGrp")
}

func (s *SettingService) GetSubClashSprtAll() (bool, error) {
	return s.getBool("subClashSprtAll")
}

func validatePanelTLS(tx *gorm.DB, settings map[string]string) error {
	_, certChanged := settings["webCertFile"]
	_, keyChanged := settings["webKeyFile"]
	if !certChanged && !keyChanged {
		return nil
	}
	var rows []model.Setting
	if err := tx.Where("key IN ?", []string{"webCertFile", "webKeyFile"}).Find(&rows).Error; err != nil {
		return err
	}
	current := map[string]string{}
	for _, row := range rows {
		current[row.Key] = row.Value
	}
	cert, key := current["webCertFile"], current["webKeyFile"]
	if certChanged {
		cert = settings["webCertFile"]
	}
	if keyChanged {
		key = settings["webKeyFile"]
	}
	if cert == current["webCertFile"] && key == current["webKeyFile"] || cert == "" && key == "" {
		return nil
	}
	if cert == "" || key == "" {
		return common.NewError("panel TLS requires both certificate and key")
	}
	if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
		return common.NewError("invalid panel TLS certificate/key pair")
	}
	return nil
}

// Validate only changes to the built-in listener. A stale certificate on
// disk must not prevent an administrator from saving unrelated settings.
func validateBuiltInSubSettings(tx *gorm.DB, settings map[string]string) error {
	if SignedSubBase() != "" {
		return nil
	}
	keys := []string{"subListen", "subPort", "subCertFile", "subKeyFile"}
	if !slices.ContainsFunc(keys, func(k string) bool { _, ok := settings[k]; return ok }) {
		return nil
	}

	var rows []model.Setting
	if err := tx.Where("key IN ?", keys).Find(&rows).Error; err != nil {
		return err
	}
	current := make(map[string]string, len(keys))
	for _, k := range keys {
		current[k] = defaultValueMap[k]
	}
	for _, row := range rows {
		current[row.Key] = row.Value
	}
	if listen, err := subListenOverride(); err != nil {
		return err
	} else if listen != "" {
		if v, ok := settings["subListen"]; ok && strings.TrimSpace(v) != listen {
			return common.NewError("subListen is managed by SUI_SUB_LISTEN")
		}
		delete(settings, "subListen") // Never persist the address echoed by the UI.
		current["subListen"] = listen
	}
	value := func(k string) string {
		if v, ok := settings[k]; ok {
			v = strings.TrimSpace(v)
			if k == "subListen" && net.ParseIP(strings.Trim(v, "[]")) != nil {
				v = strings.Trim(v, "[]")
			}
			settings[k] = v
			return v
		}
		return current[k]
	}
	cert, key := value("subCertFile"), value("subKeyFile")
	if cert != current["subCertFile"] || key != current["subKeyFile"] {
		if (cert == "") != (key == "") {
			return common.NewError("subscription TLS requires both certificate and key")
		}
		if cert != "" {
			if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
				return common.NewErrorf("invalid subscription TLS certificate/key pair: %v", err)
			}
		}
	}
	host, rawPort := value("subListen"), value("subPort")
	if host == current["subListen"] && rawPort == current["subPort"] {
		return nil
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return common.NewError("subscription port must be between 1 and 65535")
	}
	active := GetSubServerStatus()
	probePort := strconv.Itoa(port)
	if active.Running && active.Port == port && (sameListenAddress(host, active.Listen) || strings.EqualFold(host, active.Listen)) {
		// Our own listener would conflict. Still verify that the address is local.
		probePort = "0"
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, probePort))
	if err != nil {
		return common.NewErrorf("subscription listener unavailable: %v", err)
	}
	return ln.Close()
}
