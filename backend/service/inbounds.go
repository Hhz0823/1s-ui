package service

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"

	"gorm.io/gorm"
)

type InboundService struct {
	ClientService
	accounts map[uint]*inboundAccounts // local to one render (value receiver)
}

func (s *InboundService) Get(ids string) (*[]map[string]interface{}, error) {
	if ids == "" {
		return s.GetAll()
	}
	return s.getById(ids)
}

func (s *InboundService) getById(ids string) (*[]map[string]interface{}, error) {
	var inbound []model.Inbound
	var result []map[string]interface{}
	db := database.GetDB()
	err := db.Model(model.Inbound{}).Where("id in ?", strings.Split(ids, ",")).Scan(&inbound).Error
	if err != nil {
		return nil, err
	}
	for _, inb := range inbound {
		inbData, err := inb.MarshalFull()
		if err != nil {
			return nil, err
		}
		result = append(result, *inbData)
	}
	return &result, nil
}

func (s *InboundService) GetAll() (*[]map[string]interface{}, error) {
	db := database.GetDB()
	inbounds := []model.Inbound{}
	err := db.Model(model.Inbound{}).Scan(&inbounds).Error
	if err != nil {
		return nil, err
	}
	data := make([]map[string]interface{}, 0, len(inbounds))
	var usersByID map[uint][]string
	for _, inbound := range inbounds {
		var shadowtls_version uint
		ss_managed := false
		inbData := map[string]interface{}{
			"id":             inbound.Id,
			"type":           inbound.Type,
			"tag":            inbound.Tag,
			"core_type":      inbound.RuntimeCore(),
			"upload_limit":   inbound.UploadLimit,
			"download_limit": inbound.DownloadLimit,
			"traffic_limit":  inbound.TrafficLimit,
			"traffic_used":   inbound.TrafficUsed,
			"ip_limit":       inbound.IPLimit,
			"tls_id":         inbound.TlsId,
		}
		if entry, _ := cloudflareEntry(&inbound); entry != nil {
			inbData["cloudflare"] = entry
		}
		if inbound.HopPorts > 0 {
			inbData["hop_ports"] = inbound.HopPorts
		}
		if inbound.Options != nil {
			var restFields map[string]json.RawMessage
			if err := json.Unmarshal(inbound.Options, &restFields); err != nil {
				return nil, err
			}
			inbData["listen"] = restFields["listen"]
			inbData["listen_port"] = restFields["listen_port"]
			// Downloads through a CDN: the domain and the port it occupies.
			if raw, ok := restFields["cdn"]; ok {
				var cdn struct {
					Domain string `json:"domain"`
					Port   int    `json:"port"`
				}
				if json.Unmarshal(raw, &cdn) == nil && cdn.Domain != "" {
					inbData["cdn"] = map[string]interface{}{"domain": cdn.Domain, "port": cdn.Port}
				}
			}
			if inbound.Type == "shadowtls" {
				json.Unmarshal(restFields["version"], &shadowtls_version)
			}
			if inbound.Type == "shadowsocks" {
				json.Unmarshal(restFields["managed"], &ss_managed)
			}
		}
		if s.hasUser(inbound.Type) &&
			!(inbound.Type == "shadowtls" && shadowtls_version < 3) &&
			!(inbound.Type == "shadowsocks" && ss_managed) {
			if usersByID == nil {
				usersByID, err = inboundUserNames(db)
				if err != nil {
					return nil, err
				}
			}
			users := usersByID[inbound.Id]
			if users == nil {
				users = []string{}
			}
			inbData["users"] = users
		}

		data = append(data, inbData)
	}
	return &data, nil
}

// Only names are needed in the list view, including disabled clients.
func inboundUserNames(db *gorm.DB) (map[uint][]string, error) {
	rows, err := db.Raw(`SELECT link.value,clients.name
		FROM clients, json_each(clients.inbounds) AS link
		WHERE link.type='integer' GROUP BY clients.id,link.value ORDER BY clients.id`).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uint][]string)
	for rows.Next() {
		var id uint
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		result[id] = append(result[id], name)
	}
	return result, rows.Err()
}

func (s *InboundService) FromIds(ids []uint) ([]*model.Inbound, error) {
	db := database.GetDB()
	inbounds := []*model.Inbound{}
	err := db.Model(model.Inbound{}).Where("id in ?", ids).Scan(&inbounds).Error
	if err != nil {
		return nil, err
	}
	return inbounds, nil
}

func (s *InboundService) Save(tx *gorm.DB, act string, data json.RawMessage, initUserIds string, hostname string) error {
	plan, err := s.prepareInboundSave(tx, act, data, initUserIds, hostname)
	if err != nil {
		return err
	}
	return applySingBoxInboundPlanStandalone(plan)
}

func applySingBoxInboundPlanStandalone(plan *inboundHandoffPlan) error {
	if plan == nil || corePtr == nil {
		return nil
	}
	if plan.hadOld && plan.oldCore == model.CoreTypeSingBox {
		if !plan.hasNew || plan.newCore != model.CoreTypeSingBox || plan.oldTag != plan.newTag {
			corePtr.RemoveInboundLimit(plan.oldTag)
		}
		if corePtr.IsRunning() {
			if err := corePtr.RemoveInbound(plan.oldTag); err != nil && err != os.ErrInvalid {
				return err
			}
			if inst := corePtr.GetInstance(); inst != nil {
				inst.ConnTracker().CloseConnByInbound(plan.oldTag)
			}
		}
	}
	if plan.hasNew && plan.newCore == model.CoreTypeSingBox {
		corePtr.SetInboundLimit(plan.newTag, plan.newLimit)
		if corePtr.IsRunning() && plan.newSingBoxCfg != nil {
			if err := corePtr.AddInbound(plan.newSingBoxCfg); err != nil {
				return err
			}
		}
	}
	return nil
}

// prepareInboundSave validates and applies inbound DB mutations inside tx and
// snapshots the previous/next sing-box inbound configs without mutating any
// live core listener yet. ConfigService.saveLocked uses the returned plan to
// hand off listeners across sing-box, Xray, and official Hysteria 2 in strict
// release-then-bind order.
func (s *InboundService) prepareInboundSave(tx *gorm.DB, act string, data json.RawMessage, initUserIds string, hostname string) (*inboundHandoffPlan, error) {
	var err error
	plan := &inboundHandoffPlan{}
	if initUserIds == newInboundUser && act != "new" {
		return nil, common.NewError("a dedicated user can only be requested for a new inbound")
	}

	switch act {
	case "new", "edit":
		var inbound model.Inbound
		err = inbound.UnmarshalJSON(data)
		if err != nil {
			return nil, err
		}
		if inbound.Tag == "" || strings.TrimSpace(inbound.Tag) != inbound.Tag || strings.ContainsAny(inbound.Tag, "\r\n\x00") || (act == "new") != (inbound.Id == 0) {
			return nil, common.NewError("invalid inbound tag or ID")
		}
		if err = verifyCFOrigin(tx, &inbound); err != nil {
			return nil, err
		}
		if err = validateHYTransport(&inbound); err != nil {
			return nil, err
		}
		if err = checkHopSockets(&inbound); err != nil {
			return nil, err
		}
		if err = checkLinkReferences(tx, inbound, false); err != nil {
			return nil, err
		}
		if err = validateInboundRuntimeCore(&inbound); err != nil {
			return nil, err
		}
		if full, marshalErr := inbound.MarshalFull(); marshalErr == nil {
			if err = validateXHTTPCDN(*full); err != nil {
				return nil, err
			}
		}
		if inbound.RuntimeCore() == model.CoreTypeXray && inbound.HasSingBoxOnlyLimits() {
			return nil, common.NewError("Xray inbound speed, traffic and IP limits are not supported; set upload_limit, download_limit, traffic_limit and ip_limit to 0")
		}
		if err = checkListenConflict(tx, &inbound, act == "edit"); err != nil {
			return nil, err
		}
		if inbound.TlsId > 0 {
			err = tx.Model(model.Tls{}).Where("id = ?", inbound.TlsId).First(&inbound.Tls).Error
			if err != nil {
				return nil, err
			}
		}
		if inbound.RuntimeCore() == model.CoreTypeSingBox {
			raw, marshalErr := inbound.MarshalJSON()
			if marshalErr != nil {
				return nil, marshalErr
			}
			if err = core.ValidateInboundJSON(raw); err != nil {
				return nil, err
			}
		}

		if act == "edit" {
			var oldInbound model.Inbound
			err = tx.Model(model.Inbound{}).Preload("Tls").Where("id = ?", inbound.Id).First(&oldInbound).Error
			if err != nil {
				return nil, err
			}
			hostname = inboundClientHost(hostname, &oldInbound)
			if oldInbound.HopPorts > 0 && inbound.HopPorts == 0 {
				o := mapFromRaw(inbound.OutJson)
				delete(o, "server_ports")
				delete(o, "hop_interval")
				inbound.OutJson, err = json.Marshal(o)
				if err != nil {
					return nil, err
				}
			}
			plan.hadOld = true
			plan.oldID = oldInbound.Id
			plan.oldTag = oldInbound.Tag
			plan.oldCore = oldInbound.RuntimeCore()
			plan.oldLimit = inboundCoreLimit(oldInbound)
			if plan.oldTag != inbound.Tag || plan.oldCore != inbound.RuntimeCore() {
				if err = checkInboundReferences(tx, plan.oldTag); err != nil {
					return nil, err
				}
				bound, e := usesLanding(tx, inbound.Id, true)
				if e != nil {
					return nil, e
				}
				if bound {
					return nil, common.NewError("remove the SD-WAN landing binding before renaming the entry or changing its core")
				}
			}
			if plan.oldCore != inbound.RuntimeCore() && oldInbound.Type == "mixed" && inbound.Type == "mixed" {
				var different bool
				err = tx.Raw(`SELECT EXISTS(SELECT 1 FROM clients WHERE enable AND ? IN (SELECT value FROM json_each(inbounds))
					AND json_extract(config,'$.mixed') IS NOT NULL AND json_extract(config,'$.socks') IS NOT NULL
					AND (json_extract(config,'$.mixed.username') IS NOT json_extract(config,'$.socks.username')
					OR json_extract(config,'$.mixed.password') IS NOT json_extract(config,'$.socks.password')))`, inbound.Id).Scan(&different).Error
				if err != nil {
					return nil, err
				}
				if different {
					return nil, common.NewError("请先统一该入口用户的 Mixed 和 SOCKS 账号密码 / Match Mixed and SOCKS credentials before changing cores")
				}
			}
			// Usage is counted by the stats job; the editor never sets it.
			inbound.TrafficUsed = oldInbound.TrafficUsed
			inbound.TrafficPeriodStart = oldInbound.TrafficPeriodStart
			if plan.oldCore == model.CoreTypeSingBox && corePtr != nil && corePtr.IsRunning() {
				oldRaw, marshalErr := oldInbound.MarshalJSON()
				if marshalErr != nil {
					return nil, marshalErr
				}
				plan.oldSingBoxCfg, err = s.addUsers(tx, oldRaw, oldInbound.Id, oldInbound.Type)
				if err != nil {
					return nil, err
				}
			}
		} else {
			inbound.TrafficUsed = 0
			inbound.TrafficPeriodStart = trafficPeriodStart(time.Now().In(trafficLocation()), inbound.TrafficResetDay).Unix()
		}

		err = util.FillOutJson(&inbound, hostname)
		if err != nil {
			return nil, err
		}

		// Keep traffic counted by the stats job while this edit was open.
		err = tx.Omit("traffic_used", "traffic_period_start").Save(&inbound).Error
		if err != nil {
			return nil, err
		}
		if act == "new" {
			err = tx.Model(&model.Inbound{}).Where("id = ?", inbound.Id).
				Update("traffic_period_start", inbound.TrafficPeriodStart).Error
			if err != nil {
				return nil, err
			}
		}
		switch act {
		case "new":
			if initUserIds == newInboundUser {
				err = s.createInboundUser(tx, &inbound, hostname)
			} else {
				err = s.ClientService.UpdateClientsOnInboundAdd(tx, initUserIds, inbound.Id, hostname)
			}
		case "edit":
			err = s.ClientService.UpdateLinksByInboundChange(tx, &[]model.Inbound{inbound}, hostname, plan.oldTag)
		}
		if err != nil {
			return nil, err
		}

		plan.hasNew = true
		plan.newID = inbound.Id
		plan.newTag = inbound.Tag
		plan.newCore = inbound.RuntimeCore()
		plan.newLimit = inboundCoreLimit(inbound)
		checkShadow := act == "new" && inbound.Type == "shadowtls"
		if plan.newCore == model.CoreTypeSingBox && (checkShadow || corePtr != nil && corePtr.IsRunning()) {
			inboundConfig, marshalErr := inbound.MarshalJSON()
			if marshalErr != nil {
				return nil, marshalErr
			}
			// The client assignments above are already visible in this transaction.
			// Use exactly the same enabled users for hot reload and cold start.
			plan.newSingBoxCfg, err = s.addUsers(tx, inboundConfig, inbound.Id, inbound.Type)
			if err != nil {
				return nil, err
			}
			if checkShadow && plan.newSingBoxCfg == nil {
				return nil, common.NewError("ShadowTLS v3 需要至少一个已启用的用户 / Assign an enabled ShadowTLS v3 user")
			}
		}
	case "del":
		var tag string
		err = json.Unmarshal(data, &tag)
		if err != nil {
			return nil, err
		}
		var oldInbound model.Inbound
		err = tx.Model(model.Inbound{}).Preload("Tls").Where("tag = ?", tag).First(&oldInbound).Error
		if err != nil {
			return nil, err
		}
		if err = checkLinkReferences(tx, oldInbound, true); err != nil {
			return nil, err
		}
		if err = checkInboundReferences(tx, oldInbound.Tag); err != nil {
			return nil, err
		}
		if bound, e := usesLanding(tx, oldInbound.Id, true); e != nil {
			return nil, e
		} else if bound {
			return nil, common.NewError("请先解除固定落地绑定 / Unbind the fixed exit before deleting this entry")
		}
		plan.hadOld = true
		plan.oldID = oldInbound.Id
		plan.oldTag = oldInbound.Tag
		plan.oldCore = oldInbound.RuntimeCore()
		plan.oldLimit = inboundCoreLimit(oldInbound)
		if plan.oldCore == model.CoreTypeSingBox && corePtr != nil && corePtr.IsRunning() {
			oldRaw, marshalErr := oldInbound.MarshalJSON()
			if marshalErr != nil {
				return nil, marshalErr
			}
			plan.oldSingBoxCfg, err = s.addUsers(tx, oldRaw, oldInbound.Id, oldInbound.Type)
			if err != nil {
				return nil, err
			}
		}
		err = s.ClientService.UpdateClientsOnInboundDelete(tx, oldInbound.Id, tag)
		if err != nil {
			return nil, err
		}
		err = tx.Where("tag = ?", tag).Delete(model.Inbound{}).Error
		if err != nil {
			return nil, err
		}
	default:
		return nil, common.NewErrorf("unknown action: %s", act)
	}
	return plan, nil
}

// Editing through a local tunnel must not publish the management loopback
// address to clients. Read only the saved template, never a submitted override.
func inboundClientHost(host string, saved *model.Inbound) string {
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if host != "" && !strings.EqualFold(strings.TrimSuffix(host, "."), "localhost") && !ip.IsLoopback() && !ip.IsUnspecified() {
		return host
	}
	var template struct{ Server string }
	if json.Unmarshal(saved.OutJson, &template) == nil {
		if name, err := normalizeAgentPublicHost(template.Server); err == nil && name != "" {
			return name
		}
	}
	return host
}

func (s *InboundService) UpdateOutJsons(tx *gorm.DB, inboundIds []uint, hostname string) error {
	var inbounds []model.Inbound
	err := tx.Model(model.Inbound{}).Preload("Tls").Where("id in ?", inboundIds).Find(&inbounds).Error
	if err != nil {
		return err
	}
	for _, inbound := range inbounds {
		err = util.FillOutJson(&inbound, inboundClientHost(hostname, &inbound))
		if err != nil {
			return err
		}
		err = tx.Model(model.Inbound{}).Where("tag = ?", inbound.Tag).Update("out_json", inbound.OutJson).Error
		if err != nil {
			return err
		}
	}

	return nil
}

func (s InboundService) GetAllConfig(db *gorm.DB) ([]json.RawMessage, error) {
	var inboundsJson []json.RawMessage
	var inbounds []*model.Inbound
	err := db.Model(model.Inbound{}).Preload("Tls").
		Where("core_type = ? OR core_type = '' OR core_type IS NULL", model.CoreTypeSingBox).
		Find(&inbounds).Error
	if err != nil {
		return nil, err
	}
	if err = s.loadAccounts(db, inbounds); err != nil {
		return nil, err
	}
	for _, inbound := range inbounds {
		inboundJson, err := inbound.MarshalJSON()
		if err != nil {
			return nil, err
		}
		inboundJson, err = s.addUsers(db, inboundJson, inbound.Id, inbound.Type)
		if err != nil {
			return nil, err
		}
		if inboundJson != nil {
			inboundsJson = append(inboundsJson, inboundJson)
		}
	}
	return inboundsJson, nil
}

func (s *InboundService) BandwidthLimits(db *gorm.DB) (map[string]core.InboundBandwidthLimit, error) {
	var inbounds []model.Inbound
	err := db.Model(&model.Inbound{}).
		Select("tag", "upload_limit", "download_limit", "traffic_limit", "traffic_used", "ip_limit").
		Where("core_type = ? OR core_type = '' OR core_type IS NULL", model.CoreTypeSingBox).
		Find(&inbounds).Error
	if err != nil {
		return nil, err
	}
	limits := make(map[string]core.InboundBandwidthLimit, len(inbounds))
	for _, inbound := range inbounds {
		limits[inbound.Tag] = inboundCoreLimit(inbound)
	}
	return limits, nil
}

func (s *InboundService) SyncCoreBandwidthLimits(db *gorm.DB) error {
	if corePtr == nil || db == nil {
		return nil
	}
	limits, err := s.BandwidthLimits(db)
	if err != nil {
		return err
	}
	corePtr.SetInboundLimits(limits)
	return nil
}

// The explicit form choice is handled inside the inbound transaction.
// Never change an existing account to make it compatible with a new protocol.
const newInboundUser = "auto"

func (s *InboundService) createInboundUser(tx *gorm.DB, inbound *model.Inbound, hostname string) error {
	opts := mapFromRaw(inbound.Options)
	if inbound.Type != "masque" && len(inboundAccountKeys(inbound)) == 0 {
		return common.NewError("this inbound does not support a dedicated user")
	}
	method, _ := opts["method"].(string)
	request := RemoteQuickAddRequest{Protocol: inbound.Type, Method: method, CoreType: inbound.RuntimeCore()}
	name := "user-" + common.Random(12)
	raw, err := protocolClient(request, name, quickAddPassword(request, 0), []uint{inbound.Id})
	if err != nil {
		return err
	}
	_, err = s.ClientService.Save(tx, "new", raw, hostname)
	return err
}

func (s *InboundService) hasUser(inboundType string) bool {
	switch inboundType {
	case "mixed", "socks", "http", "shadowsocks", "vmess", "trojan", "naive", "hysteria", "shadowtls", "tuic", "hysteria2", "vless", "anytls", "masque":
		return true
	}
	return false
}

// Resolve legacy accounts per client, not once for the entire inbound.
// Missing credentials on an assigned account must never enable anonymous access.
func clientConfigExpr(protocol, coreType string) string {
	keys := util.AccountKeys(protocol, coreType)
	if len(keys) == 0 {
		return fmt.Sprintf("json_extract(clients.config, '$.%s')", strings.ReplaceAll(protocol, "'", "''"))
	}
	var fields []string
	for _, key := range keys {
		fields = append(fields, "json_extract(clients.config, '$."+key+"')")
	}
	return "COALESCE(" + strings.Join(fields, ",") + ", '{}')"
}

type clientCredential struct {
	Name   string
	Config []byte
}

type inboundAccounts struct {
	assigned, enabled bool
	users             []clientCredential
}

// Group the IDs before expanding the client arrays. Only the required protocol
// is read. No credentials survive the current transaction or render.
func (s *InboundService) loadAccounts(db *gorm.DB, inbounds []*model.Inbound) error {
	s.accounts = make(map[uint]*inboundAccounts, len(inbounds))
	groups := make(map[string][]uint)
	for _, in := range inbounds {
		if !s.hasUser(in.Type) {
			continue
		}
		kind := in.Type
		if kind == "shadowsocks" {
			var opts struct{ Method string }
			if len(in.Options) > 0 {
				if err := json.Unmarshal(in.Options, &opts); err != nil {
					return err
				}
			}
			kind = shadowsocksAccountKey(opts.Method)
		}
		groups[kind] = append(groups[kind], in.Id)
	}
	for kind, ids := range groups {
		if err := s.readAccounts(db, ids, kind, inbounds[0].RuntimeCore()); err != nil {
			return err
		}
	}
	return nil
}

func shadowsocksAccountKey(method string) string {
	if method == "2022-blake3-aes-128-gcm" {
		return "shadowsocks16"
	}
	return "shadowsocks"
}

func (s *InboundService) readAccounts(db *gorm.DB, ids []uint, kind, engine string) error {
	for _, id := range ids {
		s.accounts[id] = &inboundAccounts{}
	}
	// Bind a single JSON array so large installations do not hit SQLite's
	// parameter limit. A duplicate ID in one client's list is a single grant.
	filter, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	rows, err := db.Raw(`SELECT link.value, clients.id, clients.name, clients.enable,
		CASE WHEN clients.enable THEN `+clientConfigExpr(kind, engine)+` END
		FROM clients, json_each(clients.inbounds) AS link
		WHERE link.value IN (SELECT value FROM json_each(?))
		ORDER BY clients.id`, string(filter)).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	last := make(map[uint]uint, len(ids))
	for rows.Next() {
		var id, clientID uint
		var user clientCredential
		var enabled bool
		if err := rows.Scan(&id, &clientID, &user.Name, &enabled, &user.Config); err != nil {
			return err
		}
		a := s.accounts[id]
		if a.assigned && last[id] == clientID {
			continue
		}
		last[id] = clientID
		a.assigned = true
		if enabled {
			a.enabled = true
			if user.Config != nil {
				a.users = append(a.users, user)
			}
		}
	}
	return rows.Err()
}

func (s InboundService) accountsFor(db *gorm.DB, id uint, kind, engine string) (*inboundAccounts, error) {
	if a := s.accounts[id]; a != nil {
		return a, nil
	}
	s.accounts = make(map[uint]*inboundAccounts, 1)
	if err := s.readAccounts(db, []uint{id}, kind, engine); err != nil {
		return nil, err
	}
	return s.accounts[id], nil
}

func (s *InboundService) fetchUsers(db *gorm.DB, inboundType string, id uint, inbound map[string]interface{}) ([]json.RawMessage, error) {
	if inboundType == "shadowtls" {
		version, _ := inbound["version"].(float64)
		if int(version) < 3 {
			return nil, nil
		}
	}
	kind := inboundType
	if kind == "shadowsocks" {
		method, _ := inbound["method"].(string)
		kind = shadowsocksAccountKey(method)
	}
	a, err := s.accountsFor(db, id, kind, model.CoreTypeSingBox)
	if err != nil {
		return nil, err
	}
	if a.inactive(inboundType) {
		return nil, nil
	}
	users := make([]json.RawMessage, 0, len(a.users))
	account := len(util.AccountKeys(inboundType, model.CoreTypeSingBox)) > 0
	stripVision := inboundType == "vless" && !vlessInboundSupportsVision(inbound)
	for _, row := range a.users {
		user := row.Config
		if account {
			var cred struct{ Username, Password string }
			if json.Unmarshal(user, &cred) != nil || cred.Username == "" || cred.Password == "" {
				return nil, common.NewError("missing username or password on an assigned proxy account")
			}
		}
		if stripVision {
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(user, &fields); err != nil {
				return nil, err
			}
			if string(fields["flow"]) == `"xtls-rprx-vision"` {
				delete(fields, "flow")
				user, err = json.Marshal(fields)
				if err != nil {
					return nil, err
				}
			}
		}
		users = append(users, user)
	}
	return users, nil
}

// vlessInboundSupportsVision mirrors the client link rules: XTLS Vision needs
// TLS or Reality on a raw TCP transport. Keeping the default Vision flow on
// WS/gRPC/HTTP inbounds makes every client fail with a flow mismatch.
func vlessInboundSupportsVision(inbound map[string]interface{}) bool {
	tlsConfig, ok := inbound["tls"].(map[string]interface{})
	if !ok {
		return false
	}
	if enabled, _ := tlsConfig["enabled"].(bool); !enabled {
		return false
	}
	if transport, ok := inbound["transport"].(map[string]interface{}); ok {
		transportType, _ := transport["type"].(string)
		return transportType == "" || transportType == "tcp"
	}
	return true
}

// An empty account list means anonymous access to HTTP/SOCKS. Never publish
// such a listener just because the last account expired or was disabled.
func (a *inboundAccounts) inactive(kind string) bool {
	switch kind {
	case "mixed", "socks", "http", "shadowsocks":
		return a.assigned && !a.enabled
	}
	return false
}

func (s *InboundService) addUsers(db *gorm.DB, inboundJson []byte, inboundId uint, inboundType string) ([]byte, error) {
	if !s.hasUser(inboundType) {
		return inboundJson, nil
	}

	var inbound map[string]interface{}
	err := json.Unmarshal(inboundJson, &inbound)
	if err != nil {
		return nil, err
	}

	users, err := s.fetchUsers(db, inboundType, inboundId, inbound)
	if err != nil || (users == nil && inboundType != "shadowtls") {
		return nil, err
	}
	// A ShadowTLS v3 listener with no users prevents the entire core starting.
	if inboundType == "shadowtls" && inbound["version"] == float64(3) && len(users) == 0 {
		return nil, nil
	}
	inbound["users"] = users
	return json.Marshal(inbound)
}

func (s InboundService) RestartInbounds(tx *gorm.DB, ids []uint) error {
	if corePtr == nil || !corePtr.IsRunning() {
		return nil
	}
	var inbounds []*model.Inbound
	err := tx.Model(model.Inbound{}).Preload("Tls").Where("id in ?", ids).
		Where("core_type = ? OR core_type = '' OR core_type IS NULL", model.CoreTypeSingBox).Find(&inbounds).Error
	if err != nil {
		return err
	}
	if err = s.loadAccounts(tx, inbounds); err != nil {
		return err
	}
	// Resolve all credentials before dropping any live listeners.
	configs := make([][]byte, len(inbounds))
	for i, inbound := range inbounds {
		cfg, err := inbound.MarshalJSON()
		if err != nil {
			return err
		}
		configs[i], err = s.addUsers(tx, cfg, inbound.Id, inbound.Type)
		if err != nil {
			return err
		}
	}
	for i, inbound := range inbounds {
		err = corePtr.RemoveInbound(inbound.Tag)
		if err != nil && err != os.ErrInvalid {
			return err
		}
		// Close all existing connections
		if box := corePtr.GetInstance(); box != nil {
			box.ConnTracker().CloseConnByInbound(inbound.Tag)
		}
		corePtr.SetInboundLimit(inbound.Tag, inboundCoreLimit(*inbound))

		inboundConfig := configs[i]
		if inboundConfig == nil {
			continue
		}
		err = corePtr.AddInbound(inboundConfig)
		if err != nil {
			return err
		}
	}
	return nil
}
