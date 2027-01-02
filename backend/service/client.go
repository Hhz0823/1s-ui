package service

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/util"
	"github.com/Hhz0823/1s-ui/util/common"

	"gorm.io/gorm"
)

type ClientService struct{}

func (s *ClientService) Get(id string) (*[]model.Client, error) {
	if id == "" {
		return s.GetAll()
	}
	return s.getById(id)
}

func (s *ClientService) getById(id string) (*[]model.Client, error) {
	db := database.GetDB()
	var client []model.Client
	err := db.Model(model.Client{}).Where("id in ?", strings.Split(id, ",")).Scan(&client).Error
	if err != nil {
		return nil, err
	}
	presentClientLinks(client)
	if base := SignedSubBase(); base != "" {
		for i := range client {
			token, e := SubscriptionToken(&client[i])
			if e != nil {
				return nil, e
			}
			client[i].SubscriptionURL = base + token
		}
	}
	return &client, nil
}

func (s *ClientService) GetAll() (*[]model.Client, error) {
	db := database.GetDB()
	var clients []model.Client
	err := db.Model(model.Client{}).
		Select("`id`, `enable`, `name`, `desc`, `group`, `remark`, `inbounds`, `up`, `down`, `volume`, `expiry`, `created_at`, `online_at`").
		Scan(&clients).Error
	if err != nil {
		return nil, err
	}
	return &clients, nil
}

func (s *ClientService) Save(tx *gorm.DB, act string, data json.RawMessage, hostname string) ([]uint, error) {
	var err error
	var inboundIds []uint

	switch act {
	case "new", "edit":
		var client model.Client
		err = json.Unmarshal(data, &client)
		if err != nil {
			return nil, err
		}
		if (act == "new") != (client.Id == 0) || strings.TrimSpace(client.Name) == "" {
			return nil, common.NewError("invalid client name or ID")
		}
		if err = setConfigIdentity(&client); err != nil {
			return nil, err
		}
		err = s.updateLinksWithFixedInbounds(tx, []*model.Client{&client}, hostname)
		if err != nil {
			return nil, err
		}
		if act == "edit" {
			// Find changed inbounds
			inboundIds, err = s.findInboundsChanges(tx, &client, false)
			if err != nil {
				return nil, err
			}
		} else {
			client.CreatedAt = time.Now().Unix()
			err = json.Unmarshal(client.Inbounds, &inboundIds)
			if err != nil {
				return nil, err
			}
		}
		err = tx.Save(&client).Error
		if err != nil {
			return nil, err
		}
	case "addbulk":
		var clients []*model.Client
		err = json.Unmarshal(data, &clients)
		if err != nil {
			return nil, err
		}
		now := time.Now().Unix()
		for _, client := range clients {
			if client == nil || client.Id != 0 || strings.TrimSpace(client.Name) == "" {
				return nil, common.NewError("invalid client in batch")
			}
			if err = setConfigIdentity(client); err != nil {
				return nil, err
			}
			client.CreatedAt = now
			var ids []uint
			if err = json.Unmarshal(client.Inbounds, &ids); err != nil {
				return nil, err
			}
			inboundIds = common.UnionUintArray(inboundIds, ids)
		}
		err = s.updateLinksWithFixedInbounds(tx, clients, hostname)
		if err != nil {
			return nil, err
		}
		err = tx.Save(clients).Error
		if err != nil {
			return nil, err
		}
	case "editbulk":
		var clients []*model.Client
		err = json.Unmarshal(data, &clients)
		if err != nil {
			return nil, err
		}
		seen := make(map[uint]bool, len(clients))
		for _, client := range clients {
			if client == nil || client.Id == 0 || seen[client.Id] || strings.TrimSpace(client.Name) == "" {
				return nil, common.NewError("invalid or duplicate client in batch")
			}
			seen[client.Id] = true
			changedInboundIds, err := s.findInboundsChanges(tx, client, true)
			if err != nil {
				return nil, err
			}
			if err = setConfigIdentity(client); err != nil {
				return nil, err
			}
			if len(changedInboundIds) > 0 {
				inboundIds = common.UnionUintArray(inboundIds, changedInboundIds)
			}
		}
		if len(inboundIds) > 0 {
			err = s.updateLinksWithFixedInbounds(tx, clients, hostname)
			if err != nil {
				return nil, err
			}
		}
		err = tx.Save(clients).Error
		if err != nil {
			return nil, err
		}
	case "delbulk":
		var ids []uint
		err = json.Unmarshal(data, &ids)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, common.NewError("empty client selection")
		}
		for _, id := range ids {
			var client model.Client
			err = tx.Where("id = ?", id).First(&client).Error
			if err != nil {
				return nil, err
			}
			var clientInbounds []uint
			err = json.Unmarshal(client.Inbounds, &clientInbounds)
			if err != nil {
				return nil, err
			}
			inboundIds = common.UnionUintArray(inboundIds, clientInbounds)
		}
		err = tx.Where("id in ?", ids).Delete(model.Client{}).Error
		if err != nil {
			return nil, err
		}
	case "del":
		var id uint
		err = json.Unmarshal(data, &id)
		if err != nil {
			return nil, err
		}
		var client model.Client
		err = tx.Where("id = ?", id).First(&client).Error
		if err != nil {
			return nil, err
		}
		err = json.Unmarshal(client.Inbounds, &inboundIds)
		if err != nil {
			return nil, err
		}
		err = tx.Where("id = ?", id).Delete(model.Client{}).Error
		if err != nil {
			return nil, err
		}
	default:
		return nil, common.NewErrorf("unknown action: %s", act)
	}

	return inboundIds, nil
}

// Existing accounts predate MASQUE. Provision an independent password only
// when the account is assigned to a MASQUE inbound.
func clientInboundLinks(client *model.Client, inbound *model.Inbound, hostname string) ([]string, error) {
	if inbound.Type == "masque" {
		if client.Name == "" || strings.Contains(client.Name, ":") {
			return nil, common.NewError("MASQUE requires a non-empty username without a colon")
		}
		cfg := map[string]json.RawMessage{}
		if len(client.Config) > 0 {
			if err := json.Unmarshal(client.Config, &cfg); err != nil {
				return nil, err
			}
		}
		if cfg == nil {
			cfg = map[string]json.RawMessage{}
		}
		if _, ok := cfg["masque"]; !ok {
			cfg["masque"] = mustJSON(map[string]string{"username": client.Name, "password": rand.Text()})
			raw, err := json.Marshal(cfg)
			if err != nil {
				return nil, err
			}
			client.Config = raw
		}
	}
	links := util.LinkGenerator(client.Config, inbound, inboundClientHost(hostname, inbound), client.Remark)
	if inbound.Type == "masque" && len(links) == 0 {
		return nil, common.NewError("MASQUE requires a username and password")
	}
	return links, nil
}

func (s *ClientService) updateLinksWithFixedInbounds(tx *gorm.DB, clients []*model.Client, hostname string) error {
	clientInboundIds := make([][]uint, len(clients))
	var allIds []uint
	seen := make(map[uint]bool)
	for i, client := range clients {
		var ids []uint
		if err := json.Unmarshal(client.Inbounds, &ids); err != nil {
			return err
		}
		clientInboundIds[i] = ids
		for _, id := range ids {
			if !seen[id] {
				seen[id] = true
				allIds = append(allIds, id)
			}
		}
	}

	// Zero inbounds means removing local links only
	var inbounds []model.Inbound
	if len(allIds) > 0 {
		err := tx.Model(model.Inbound{}).Preload("Tls").Where("id in ?", allIds).Find(&inbounds).Error
		if err != nil {
			return err
		}
		if len(inbounds) != len(allIds) {
			return common.NewError("selected inbound no longer exists")
		}

	}
	inboundById := make(map[uint]*model.Inbound, len(inbounds))
	for i := range inbounds {
		if slices.Contains(util.InboundTypeWithLink, inbounds[i].Type) {
			inboundById[inbounds[i].Id] = &inbounds[i]
		}
	}

	for index, client := range clients {
		var clientLinks []map[string]string
		if err := json.Unmarshal(client.Links, &clientLinks); err != nil {
			return err
		}

		newClientLinks := []map[string]string{}
		for _, id := range clientInboundIds[index] {
			inbound, ok := inboundById[id]
			if !ok {
				continue
			}
			if inbound.RuntimeCore() == model.CoreTypeHysteria && clientHysteria2Password(client.Config) == "" {
				continue
			}
			newLinks, err := clientInboundLinks(client, inbound, hostname)
			if err != nil {
				return err
			}
			for _, newLink := range newLinks {
				newClientLinks = append(newClientLinks, map[string]string{
					"remark": inbound.Tag,
					"type":   "local",
					"uri":    newLink,
				})
			}
		}

		// Add non local links
		for _, clientLink := range clientLinks {
			if clientLink["type"] != "local" {
				newClientLinks = append(newClientLinks, clientLink)
			}
		}

		links, err := json.MarshalIndent(newClientLinks, "", "  ")
		if err != nil {
			return err
		}
		clients[index].Links = links
	}
	return nil
}

// existingLinkHost recovers the host previously published for an inbound tag so
// headless/startup link refreshes never replace a real public host with empty text.
func existingLinkHost(links []map[string]string, tag string) string {
	for _, link := range links {
		if link["type"] != "local" || link["remark"] != tag {
			continue
		}
		if host := util.PublishedHost(link["uri"]); host != "" {
			return host
		}
	}
	return ""
}

type LinkRefreshResult struct {
	Updated int    `json:"updated"`
	Skipped []uint `json:"skipped,omitempty"`
}

const clientLinkFormatKey = "clientLinkFormat"

// Upgrade only once per link format. A failed or partial migration can be retried.
func (s *ClientService) UpgradeLinks() (LinkRefreshResult, error) {
	const format = "1.9.1-3"
	settings := SettingService{}
	row, err := settings.getSetting(clientLinkFormatKey)
	if err != nil && !database.IsNotFound(err) {
		return LinkRefreshResult{}, err
	}
	if row != nil && row.Value == format {
		return LinkRefreshResult{}, nil
	}
	result, err := s.RefreshLinks(0)
	if err == nil && len(result.Skipped) == 0 {
		err = settings.saveSetting(clientLinkFormatKey, format)
	}
	return result, err
}

// A refresh may change the format of published links, never provision credentials
// or substitute the host used to reach the management panel.
func (s *ClientService) RefreshLinks(clientID uint) (LinkRefreshResult, error) {
	var result LinkRefreshResult
	err := database.GetDB().Transaction(func(tx *gorm.DB) error {
		var inbounds []model.Inbound
		q := tx.Model(&model.Client{}).Select("id", "inbounds", "links", "config", "remark")
		if clientID != 0 {
			q = q.Where("id = ?", clientID)
		}
		var clients []model.Client
		byID := make(map[uint]*model.Inbound)
		rows := q.FindInBatches(&clients, 128, func(_ *gorm.DB, batch int) error {
			if batch == 1 {
				if err := tx.Preload("Tls").Where("type IN ?", util.InboundTypeWithLink).Find(&inbounds).Error; err != nil {
					return err
				}
				for i := range inbounds {
					byID[inbounds[i].Id] = &inbounds[i]
				}
			}
			for i := range clients {
				c := &clients[i]
				links, complete := refreshedLinks(c, byID)
				if !complete {
					result.Skipped = append(result.Skipped, c.Id)
				}
				if links == nil || bytes.Equal(c.Links, links) {
					continue
				}
				if err := tx.Model(c).UpdateColumn("links", links).Error; err != nil {
					return err
				}
				result.Updated++
			}
			return nil
		})
		if rows.Error != nil {
			return rows.Error
		}
		if clientID != 0 && rows.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if err != nil {
		return LinkRefreshResult{}, err
	}
	return result, nil
}

func refreshedLinks(c *model.Client, byID map[uint]*model.Inbound) ([]byte, bool) {
	var ids []uint
	var old []map[string]string
	if json.Unmarshal(c.Inbounds, &ids) != nil || (len(c.Links) > 0 && json.Unmarshal(c.Links, &old) != nil) {
		return nil, false
	}
	var accounts util.LinkAccounts
	if len(ids) > 0 && json.Unmarshal(c.Config, &accounts) != nil {
		return nil, false
	}
	// Index once per client. A single account may have hundreds of listeners.
	local := make(map[string][]map[string]string, len(ids))
	for _, link := range old {
		if link["type"] == "local" {
			local[link["remark"]] = append(local[link["remark"]], link)
		}
	}
	links := make([]map[string]string, 0, len(old))
	complete := true
	for _, id := range ids {
		in := byID[id]
		if in == nil {
			continue
		}
		host, _ := normalizeAgentPublicHost(existingLinkHost(local[in.Tag], in.Tag))
		host = inboundClientHost(host, in)
		var generated []string
		keys := inboundAccountKeys(in)
		if (host != "" || explicitLinkHosts(in.Addrs)) && (len(keys) == 0 || hasAccountCredentials(accounts, keys)) {
			generated = accounts.Links(in, host, c.Remark)
		}
		if len(generated) == 0 {
			// Only retain old links for this still-assigned inbound.
			complete = false
			links = append(links, local[in.Tag]...)
			continue
		}
		for _, uri := range generated {
			links = append(links, map[string]string{"remark": in.Tag, "type": "local", "uri": uri})
		}
	}
	for _, link := range old {
		if link["type"] != "local" {
			links = append(links, link)
		}
	}
	encoded, err := json.MarshalIndent(links, "", "  ")
	return encoded, complete && err == nil
}

func explicitLinkHosts(raw json.RawMessage) bool {
	var addresses []struct{ Server string }
	if json.Unmarshal(raw, &addresses) != nil || len(addresses) == 0 {
		return false
	}
	for _, addr := range addresses {
		if host, err := normalizeAgentPublicHost(addr.Server); err != nil || host == "" {
			return false
		}
	}
	return true
}

func inboundAccountKeys(in *model.Inbound) []string {
	if keys := util.AccountKeys(in.Type, in.RuntimeCore()); len(keys) != 0 {
		return keys
	}
	switch in.Type {
	case "shadowsocks":
		opts := mapFromRaw(in.Options)
		method, _ := opts["method"].(string)
		if opts["managed"] == true || method == "none" {
			return nil
		}
		return []string{shadowsocksAccountKey(method)}
	case "shadowtls":
		if mapFromRaw(in.Options)["version"] != float64(3) {
			return nil
		}
	case "masque":
		// Existing accounts are provisioned by clientInboundLinks below.
		return nil
	case "vmess", "vless", "trojan", "naive", "hysteria", "tuic", "hysteria2", "anytls":
	default:
		return nil
	}
	return []string{in.Type}
}

func hasInboundCredentials(raw json.RawMessage, keys []string) bool {
	var accounts util.LinkAccounts
	return json.Unmarshal(raw, &accounts) == nil && hasAccountCredentials(accounts, keys)
}

func hasAccountCredentials(accounts util.LinkAccounts, keys []string) bool {
	for _, key := range keys {
		account := accounts[key]
		if account == nil {
			continue
		}
		present := func(k string) bool { value, _ := account[k].(string); return value != "" }
		switch key {
		case "http", "mixed", "socks", "naive":
			return present("username") && present("password")
		case "vmess", "vless":
			return present("uuid")
		case "tuic":
			return present("uuid") && present("password")
		case "hysteria":
			return present("auth_str") || present("auth")
		default:
			return present("password")
		}
	}
	return false
}

func (s *ClientService) UpdateClientsOnInboundAdd(tx *gorm.DB, initIds string, inboundId uint, hostname string) error {
	initIds = strings.TrimSpace(initIds)
	if initIds == "" {
		return nil
	}
	rawIds := strings.Split(initIds, ",")
	clientIds := make([]string, 0, len(rawIds))
	for _, id := range rawIds {
		id = strings.TrimSpace(id)
		if id != "" {
			clientIds = append(clientIds, id)
		}
	}
	if len(clientIds) == 0 {
		return nil
	}
	var clients []model.Client
	err := tx.Model(model.Client{}).Where("id in ?", clientIds).Find(&clients).Error
	if err != nil {
		return err
	}
	if len(clients) != len(clientIds) {
		return common.NewError("selected users no longer exist; reload before creating the listener")
	}
	var inbound model.Inbound
	err = tx.Model(model.Inbound{}).Preload("Tls").Where("id = ?", inboundId).Find(&inbound).Error
	if err != nil {
		return err
	}
	// Quick-created accounts can be specific to another protocol. Do not
	// record a grant which the selected listener cannot actually use.
	keys := inboundAccountKeys(&inbound)
	for _, client := range clients {
		if client.Enable && len(keys) > 0 && !hasInboundCredentials(client.Config, keys) {
			return common.NewErrorf("所选用户缺少 %s 凭据，请选择兼容用户或新建独立用户 / Select compatible users or create a dedicated user", inbound.Type)
		}
		// Add inbounds
		var clientInbounds []uint
		json.Unmarshal(client.Inbounds, &clientInbounds)
		if !slices.Contains(clientInbounds, inboundId) {
			clientInbounds = append(clientInbounds, inboundId)
		}
		client.Inbounds, err = json.MarshalIndent(clientInbounds, "", "  ")
		if err != nil {
			return err
		}
		// Add links
		var clientLinks, newClientLinks []map[string]string
		if err = json.Unmarshal(client.Links, &clientLinks); err != nil && len(client.Links) > 0 {
			return err
		}
		newLinks, err := clientInboundLinks(&client, &inbound, hostname)
		if err != nil {
			return err
		}
		for _, newLink := range newLinks {
			newClientLinks = append(newClientLinks, map[string]string{
				"remark": inbound.Tag,
				"type":   "local",
				"uri":    newLink,
			})
		}
		for _, clientLink := range clientLinks {
			if clientLink["type"] != "local" || clientLink["remark"] != inbound.Tag {
				newClientLinks = append(newClientLinks, clientLink)
			}
		}

		client.Links, err = json.MarshalIndent(newClientLinks, "", "  ")
		if err != nil {
			return err
		}
		err = tx.Save(&client).Error
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *ClientService) UpdateClientsOnInboundDelete(tx *gorm.DB, id uint, tag string) error {
	var clientIds []uint
	err := tx.Raw("SELECT clients.id FROM clients, json_each(clients.inbounds) AS je WHERE je.value = ?", id).Scan(&clientIds).Error
	if err != nil {
		return err
	}
	if len(clientIds) == 0 {
		return nil
	}
	var clients []model.Client
	err = tx.Model(model.Client{}).Where("id IN ?", clientIds).Find(&clients).Error
	if err != nil {
		return err
	}
	for _, client := range clients {
		// Delete inbounds
		var clientInbounds, newClientInbounds []uint
		json.Unmarshal(client.Inbounds, &clientInbounds)
		for _, clientInbound := range clientInbounds {
			if clientInbound != id {
				newClientInbounds = append(newClientInbounds, clientInbound)
			}
		}
		client.Inbounds, err = json.MarshalIndent(newClientInbounds, "", "  ")
		if err != nil {
			return err
		}
		// Delete links
		var clientLinks, newClientLinks []map[string]string
		if err = json.Unmarshal(client.Links, &clientLinks); err != nil && len(client.Links) > 0 {
			return err
		}
		for _, clientLink := range clientLinks {
			if clientLink["type"] != "local" || clientLink["remark"] != tag {
				newClientLinks = append(newClientLinks, clientLink)
			}
		}
		client.Links, err = json.MarshalIndent(newClientLinks, "", "  ")
		if err != nil {
			return err
		}
		err = tx.Save(&client).Error
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *ClientService) UpdateLinksByInboundChange(tx *gorm.DB, inbounds *[]model.Inbound, hostname string, oldTag string) error {
	var err error
	for _, inbound := range *inbounds {
		var clientIds []uint
		err = tx.Raw("SELECT clients.id FROM clients, json_each(clients.inbounds) AS je WHERE je.value = ?", inbound.Id).Scan(&clientIds).Error
		if err != nil {
			return err
		}
		if len(clientIds) == 0 {
			continue
		}
		var clients []model.Client
		err = tx.Model(model.Client{}).Where("id IN ?", clientIds).Find(&clients).Error
		if err != nil {
			return err
		}
		for _, client := range clients {
			var clientLinks, newClientLinks []map[string]string
			if err = json.Unmarshal(client.Links, &clientLinks); err != nil && len(client.Links) > 0 {
				return err
			}
			var newLinks []string
			if inbound.RuntimeCore() != model.CoreTypeHysteria || clientHysteria2Password(client.Config) != "" {
				newLinks, err = clientInboundLinks(&client, &inbound, hostname)
				if err != nil {
					return err
				}
			}
			for _, newLink := range newLinks {
				newClientLinks = append(newClientLinks, map[string]string{
					"remark": inbound.Tag,
					"type":   "local",
					"uri":    newLink,
				})
			}
			for _, clientLink := range clientLinks {
				if clientLink["type"] != "local" || (clientLink["remark"] != inbound.Tag && clientLink["remark"] != oldTag) {
					newClientLinks = append(newClientLinks, clientLink)
				}
			}

			client.Links, err = json.MarshalIndent(newClientLinks, "", "  ")
			if err != nil {
				return err
			}
			err = tx.Save(&client).Error
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *ClientService) DepleteClients() ([]uint, error) {
	var err error
	var clients []model.Client
	var changes []model.Changes
	var users []string
	var inboundIds []uint

	dt := time.Now().Unix()
	db := database.GetDB()

	tx := db.Begin()
	defer func() {
		if err == nil {
			tx.Commit()
			if err1 := db.Exec("PRAGMA wal_checkpoint(FULL)").Error; err1 != nil {
				logger.Error("Error checkpointing WAL: ", err1.Error())
			}
		} else {
			tx.Rollback()
		}
	}()

	// Reset clients
	inboundIds, err = s.ResetClients(tx, dt)
	if err != nil {
		return nil, err
	}

	// Deplete clients
	err = tx.Model(model.Client{}).Where("enable = true AND ((volume >0 AND up+down > volume) OR (expiry > 0 AND expiry < ?))", dt).Scan(&clients).Error
	if err != nil {
		return nil, err
	}

	for _, client := range clients {
		logger.Debug("Client ", client.Name, " is going to be disabled")
		users = append(users, client.Name)
		var userInbounds []uint
		json.Unmarshal(client.Inbounds, &userInbounds)
		// Find changed inbounds
		inboundIds = common.UnionUintArray(inboundIds, userInbounds)
		changes = append(changes, model.Changes{
			DateTime: dt,
			Actor:    "DepleteJob",
			Key:      "clients",
			Action:   "disable",
			Obj:      json.RawMessage("\"" + client.Name + "\""),
		})
	}

	// Save changes
	if len(changes) > 0 {
		err = tx.Model(model.Client{}).Where("enable = true AND ((volume >0 AND up+down > volume) OR (expiry > 0 AND expiry < ?))", dt).Update("enable", false).Error
		if err != nil {
			return nil, err
		}
		err = tx.Model(model.Changes{}).Create(&changes).Error
		if err != nil {
			return nil, err
		}
		LastUpdate.Store(time.Now().UnixMilli())
	}

	return inboundIds, nil
}

func (s *ClientService) ResetClients(tx *gorm.DB, dt int64) ([]uint, error) {
	var err error
	var resetClients, allClients []*model.Client
	var changes []model.Changes
	var inboundIds []uint
	// Set delay start without periodic reset
	err = tx.Model(model.Client{}).
		Where("enable = true AND delay_start = true AND auto_reset = false AND (Up + Down) > 0").Find(&resetClients).Error
	if err != nil {
		return nil, err
	}
	for _, client := range resetClients {
		client.Expiry = dt + (int64(client.ResetDays) * 86400)
		client.DelayStart = false
		changes = append(changes, model.Changes{
			DateTime: dt,
			Actor:    "ResetJob",
			Key:      "clients",
			Action:   "reset",
			Obj:      json.RawMessage("\"" + client.Name + "\""),
		})
	}
	allClients = append(allClients, resetClients...)

	// Set delay start with periodic reset
	err = tx.Model(model.Client{}).
		Where("enable = true AND delay_start = true AND auto_reset = true AND (Up + Down) > 0").Find(&resetClients).Error
	if err != nil {
		return nil, err
	}
	for _, client := range resetClients {
		client.NextReset = dt + (int64(client.ResetDays) * 86400)
		client.DelayStart = false
		changes = append(changes, model.Changes{
			DateTime: dt,
			Actor:    "ResetJob",
			Key:      "clients",
			Action:   "reset",
			Obj:      json.RawMessage("\"" + client.Name + "\""),
		})
	}
	allClients = append(allClients, resetClients...)

	// Set periodic reset
	err = tx.Model(model.Client{}).
		Where("delay_start = false AND auto_reset = true AND next_reset < ?", dt).Find(&resetClients).Error
	if err != nil {
		return nil, err
	}
	for _, client := range resetClients {
		client.NextReset = dt + (int64(client.ResetDays) * 86400)
		client.TotalUp += client.Up
		client.TotalDown += client.Down
		client.Up = 0
		client.Down = 0
		if !client.Enable {
			client.Enable = true
			var clientInboundIds []uint
			json.Unmarshal(client.Inbounds, &clientInboundIds)
			inboundIds = common.UnionUintArray(inboundIds, clientInboundIds)
		}
	}
	allClients = append(allClients, resetClients...)

	// Save clients
	if len(allClients) > 0 {
		err = tx.Save(allClients).Error
		if err != nil {
			return nil, err
		}
	}

	// Save changes
	if len(changes) > 0 {
		err = tx.Model(model.Changes{}).Create(&changes).Error
		if err != nil {
			return nil, err
		}
		LastUpdate.Store(time.Now().UnixMilli())
	}
	return inboundIds, nil
}

// ResetAllClientsTraffic zeroes up/down for every client, moves current usage
// into total counters, and re-enables disabled clients for global reset.
func (s *ClientService) ResetAllClientsTraffic() error {
	db := database.GetDB()
	dt := time.Now().Unix()

	result := db.Model(model.Client{}).
		Where("(up + down) > 0 OR enable = false").
		UpdateColumns(map[string]interface{}{
			"total_up":   gorm.Expr("total_up + up"),
			"total_down": gorm.Expr("total_down + down"),
			"up":         0,
			"down":       0,
			"enable":     true,
		})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected > 0 {
		if err := db.Create(&model.Changes{
			DateTime: dt,
			Actor:    "ResetTrafficJob",
			Key:      "clients",
			Action:   "reset",
			Obj:      json.RawMessage("\"all\""),
		}).Error; err != nil {
			return err
		}
		LastUpdate.Store(time.Now().UnixMilli())
	}

	return nil
}

func clientHysteria2Password(raw json.RawMessage) string {
	var cfg struct{ Hysteria2 struct{ Password string } }
	if json.Unmarshal(raw, &cfg) != nil {
		return ""
	}
	return cfg.Hysteria2.Password
}

func setConfigIdentity(client *model.Client) error {
	if client.Name == "" || len(client.Config) < 2 {
		return nil
	}
	var configs map[string]map[string]interface{}
	if err := json.Unmarshal(client.Config, &configs); err != nil {
		return err
	}
	for _, cfg := range configs {
		if _, ok := cfg["name"]; ok {
			cfg["name"] = client.Name
		} else if _, ok := cfg["username"]; ok {
			cfg["username"] = client.Name
		}
	}
	newConfig, err := json.Marshal(configs)
	if err != nil {
		return err
	}
	client.Config = newConfig
	return nil
}

func (s *ClientService) findInboundsChanges(tx *gorm.DB, client *model.Client, fillOmitted bool) ([]uint, error) {
	var err error
	var oldClient model.Client
	var oldInboundIds, newInboundIds []uint
	err = tx.Model(model.Client{}).Where("id = ?", client.Id).First(&oldClient).Error
	if err != nil {
		return nil, err
	}
	client.CreatedAt, client.OnlineAt = oldClient.CreatedAt, oldClient.OnlineAt
	// The editor can have an older sample than the accounting job. Older
	// clients signal a reset by moving the displayed counters into totals.
	reset := client.ResetUsage || (!fillOmitted && client.Up == 0 && client.Down == 0 &&
		(client.TotalUp > oldClient.TotalUp || client.TotalDown > oldClient.TotalDown))
	client.TotalUp, client.TotalDown = oldClient.TotalUp, oldClient.TotalDown
	if reset {
		client.TotalUp += oldClient.Up
		client.TotalDown += oldClient.Down
		client.Up, client.Down = 0, 0
	} else {
		client.Up, client.Down = oldClient.Up, oldClient.Down
	}
	if fillOmitted {
		client.Links = oldClient.Links
		client.Config = oldClient.Config
	}
	err = json.Unmarshal(oldClient.Inbounds, &oldInboundIds)
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(client.Inbounds, &newInboundIds)
	if err != nil {
		return nil, err
	}

	// Check client.Config changes
	if !bytes.Equal(oldClient.Config, client.Config) ||
		oldClient.Name != client.Name ||
		oldClient.Enable != client.Enable {
		return common.UnionUintArray(oldInboundIds, newInboundIds), nil
	}

	// Check client.Inbounds changes
	diffInbounds := common.DiffUintArray(oldInboundIds, newInboundIds)

	return diffInbounds, nil
}
