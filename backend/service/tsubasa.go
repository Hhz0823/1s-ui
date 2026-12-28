package service

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/database/model"
	"github.com/Hhz0823/1s-ui/internal/tsubasa"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// Private settings: neither the general settings API nor the change log
// should contain the credentials or generated files.
const tsubasaKey = "tsubasa.server.v1"

var tsubasaProcess *tsubasa.Process // protected by configSaveMu

type storedTsubasa struct {
	Server  tsubasa.Server `json:"server"`
	Peers   []tsubasa.Peer `json:"peers"`
	Enabled bool           `json:"enabled"`
}
type TsubasaRequest struct {
	Action   string         `json:"action"`
	Revision *uint64        `json:"revision"`
	Server   tsubasa.Server `json:"server"`
	ID       uint           `json:"id"`
	Name     string         `json:"name"`
	IP       string         `json:"ip"`
	Password string         `json:"password"`
	Confirm  bool           `json:"confirm"`
}
type TsubasaReport struct {
	Revision     uint64         `json:"revision"`
	Server       tsubasa.Server `json:"server"`
	Peers        []tsubasa.Peer `json:"peers"`
	Enabled      bool           `json:"enabled"`
	Running      bool           `json:"running"`
	Installed    bool           `json:"installed"`
	Tun          bool           `json:"tun"`
	Linux        bool           `json:"linux"`
	NextIP       string         `json:"next_ip"`
	URI          string         `json:"uri,omitempty"`
	ClientConfig string         `json:"client_config,omitempty"`
	ServerConfig string         `json:"server_config,omitempty"`
	PeersConfig  string         `json:"peers_config,omitempty"`
}

func readTsubasa(db *gorm.DB) (storedTsubasa, error) {
	var row model.Setting
	var s storedTsubasa
	if err := db.Where("key = ?", tsubasaKey).Find(&row).Error; err != nil {
		return s, err
	}
	if row.Id == 0 {
		s.Server = tsubasa.DefaultServer()
		return s, nil
	}
	if json.Unmarshal([]byte(row.Value), &s) != nil {
		return s, errors.New("无法读取 Tsubasa 设置")
	}
	return s, nil
}

func (s *ConfigService) ManageTsubasa(req TsubasaRequest, actor string) (TsubasaReport, error) {
	var report TsubasaReport
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	db := database.GetDB()
	mode, err := s.SettingService.GetControllerModeStatus()
	if err != nil || mode.MonitorOnly {
		return report, errors.New("仅监控模式无法管理 Tsubasa")
	}
	saved, err := readTsubasa(db)
	if err != nil {
		return report, err
	}
	report.Revision, err = s.CurrentRevision()
	if err != nil {
		return report, err
	}
	if req.Action != "status" && (req.Revision == nil || *req.Revision != report.Revision) {
		return report, errors.New("配置已有变更，请刷新后重试")
	}
	index := slices.IndexFunc(saved.Peers, func(p tsubasa.Peer) bool { return p.ID == req.ID })
	write := false
	switch req.Action {
	case "status":
	case "share":
		if index < 0 || saved.Peers[index].Disabled {
			return report, errors.New("请选择启用的客户端")
		}
		if _, e := saved.Server.PeersConfig(saved.Peers); e != nil {
			return report, e
		}
		n := saved.Server.Client(saved.Peers[index])
		report.URI = n.URI()
		report.ClientConfig = n.ClientConfig(10818, true)
	case "export":
		peers, e := saved.Server.PeersConfig(saved.Peers)
		if e != nil {
			return report, e
		}
		if peers == "" {
			return report, errors.New("请先添加并启用客户端")
		}
		report.ServerConfig, report.PeersConfig = saved.Server.Config(), peers
	case "start":
		if !req.Confirm {
			return report, errors.New("启动前请确认 TUN 与网关设置")
		}
		if tsubasaProcess.Running() {
			return report, errors.New("Tsubasa 已在运行")
		}
		saved.Enabled, write = true, true
	case "stop":
		saved.Enabled, write = false, true
	case "save", "add", "remove", "disable", "enable", "rotate":
		if saved.Enabled || tsubasaProcess.Running() {
			return report, errors.New("请先停止 Tsubasa 再编辑，避免中断现有连接")
		}
		write = true
		switch req.Action {
		case "save":
			saved.Server = req.Server
		case "add":
			p := tsubasa.Peer{ID: 1, Name: strings.TrimSpace(req.Name), IP: strings.TrimSpace(req.IP), Password: req.Password}
			for _, old := range saved.Peers {
				if old.ID >= p.ID {
					p.ID = old.ID + 1
				}
			}
			if p.Password == "" {
				p.Password = rand.Text()
			}
			if p.IP == "" {
				p.IP = saved.Server.NextIP(saved.Peers)
			}
			saved.Peers = append(saved.Peers, p)
		default:
			if index < 0 {
				return report, errors.New("客户端不存在")
			}
			switch req.Action {
			case "disable", "enable":
				saved.Peers[index].Disabled = req.Action == "disable"
			case "remove", "rotate":
				if !req.Confirm {
					return report, errors.New("请确认旧密钥失效")
				}
				if req.Action == "rotate" {
					saved.Peers[index].Password = rand.Text()
				} else {
					saved.Peers = slices.Delete(saved.Peers, index, index+1)
				}
			}
		}
		if _, err = saved.Server.PeersConfig(saved.Peers); err != nil {
			return report, err
		}
	default:
		return report, errors.New("不支持的 Tsubasa 操作")
	}
	if write {
		var candidate *tsubasa.Process
		if req.Action == "start" {
			candidate, err = tsubasa.StartServer(saved.Server, saved.Peers)
			if err != nil {
				return report, err
			}
		}
		err = db.Transaction(func(tx *gorm.DB) error {
			private := tx.Session(&gorm.Session{Logger: gormlogger.Discard})
			if err := private.Where(model.Setting{Key: tsubasaKey}).Assign(model.Setting{Value: string(mustJSON(saved))}).FirstOrCreate(&model.Setting{}).Error; err != nil {
				return err
			}
			return tx.Create(&model.Changes{Actor: actor, DateTime: time.Now().Unix(), Key: "tsubasa", Action: req.Action, Obj: mustJSON(map[string]uint{"id": req.ID})}).Error
		})
		if err != nil {
			candidate.Stop()
			return report, errors.New("Tsubasa 设置保存失败")
		}
		if req.Action == "start" {
			tsubasaProcess = candidate
		}
		if req.Action == "stop" {
			tsubasaProcess.Stop()
			tsubasaProcess = nil
		}
		report.Revision, err = s.CurrentRevision()
		if err != nil {
			return report, err
		}
	}
	report.Server = saved.Server
	report.Enabled, report.Running = saved.Enabled, tsubasaProcess.Running()
	report.Installed = tsubasa.Binary(tsubasa.ServerBinary) != ""
	report.Linux = runtime.GOOS == "linux"
	_, e := os.Stat("/dev/net/tun")
	report.Tun = e == nil
	report.NextIP = saved.Server.NextIP(saved.Peers)
	report.Peers = make([]tsubasa.Peer, 0, len(saved.Peers))
	for _, p := range saved.Peers {
		p.Password = ""
		report.Peers = append(report.Peers, p)
	}
	return report, nil
}

func (s *ConfigService) RestoreTsubasa() error {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	if tsubasaProcess.Running() {
		return nil
	}
	saved, e := readTsubasa(database.GetDB())
	if e != nil || !saved.Enabled {
		return e
	}
	mode, e := s.SettingService.GetControllerModeStatus()
	if e != nil || mode.MonitorOnly {
		return e
	}
	tsubasaProcess, e = tsubasa.StartServer(saved.Server, saved.Peers)
	return e
}

func StopTsubasa() {
	configSaveMu.Lock()
	defer configSaveMu.Unlock()
	tsubasaProcess.Stop()
	tsubasaProcess = nil
}
