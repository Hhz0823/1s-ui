package app

import (
	"context"
	"log"

	"github.com/Hhz0823/1s-ui/config"
	"github.com/Hhz0823/1s-ui/core"
	"github.com/Hhz0823/1s-ui/cronjob"
	"github.com/Hhz0823/1s-ui/database"
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/sub"
	"github.com/Hhz0823/1s-ui/web"

	"github.com/op/go-logging"
)

type APP struct {
	service.SettingService
	configService *service.ConfigService
	webServer     *web.Server
	subServer     *sub.Server
	cronJob       *cronjob.CronJob
	logger        *logging.Logger
	core          *core.Core
	stopNetwork   context.CancelFunc
}

func NewApp() *APP {
	return &APP{}
}

func (a *APP) Init() error {
	log.Printf("%v %v", config.GetName(), config.GetVersion())

	a.initLog()

	err := database.InitDB(config.GetDBPath())
	if err != nil {
		return err
	}

	// Init Setting
	a.SettingService.GetAllSetting()
	if !service.ProxyClientPanelAvailable() {
		service.DisableProxyClientRuntime()
	}

	a.core = core.NewCore()

	a.cronJob = cronjob.NewCronJob()
	a.webServer = web.NewServer()
	a.subServer = sub.NewServer()

	a.configService = service.NewConfigService(a.core)
	if repaired, repairErr := a.configService.RepairGeneratedTLSPins(); repairErr != nil {
		return repairErr
	} else if repaired > 0 {
		log.Printf("repaired %d generated TLS certificate pin(s)", repaired)
	}
	if refreshed, refreshErr := (&service.ClientService{}).UpgradeLinks(); refreshErr != nil {
		logger.Warning("refresh client share links on startup: ", refreshErr)
	} else if len(refreshed.Skipped) > 0 {
		logger.Warning("incomplete share link refresh for client IDs: ", refreshed.Skipped)
	} else if refreshed.Updated > 0 {
		log.Printf("refreshed share links for %d client(s)", refreshed.Updated)
	}

	return nil
}

func (a *APP) Start() error {
	loc, err := a.SettingService.GetTimeLocation()
	if err != nil {
		return err
	}

	globalReset, err := a.SettingService.GetGlobalReset()
	if err != nil {
		return err
	}

	err = a.cronJob.Start(loc, globalReset)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.stopNetwork = cancel
	service.StartNetworkCenter(ctx)
	err = a.webServer.Start()
	if err != nil {
		cancel()
		return err
	}

	if err = a.subServer.Start(); err != nil {
		logger.Warning("start sub server err (retrying in background): ", err)
	}

	if config.GetFrontendDir() != "" && service.FrontendEntryApplyRequired() {
		if err := service.ClearFrontendEntryApplyRequired(); err != nil {
			logger.Warning("clear frontend entry apply marker: ", err)
		}
	}

	// OpenWrt: the agent runs in this process once the control socket is up.
	if service.EmbeddedAgentEnabled() {
		if err := service.StartEmbeddedAgent(); err != nil {
			logger.Warning("embedded agent: ", err)
		}
	}

	if e := service.StartDomainDNS(); e != nil {
		logger.Warning("SD-WAN DNS: ", e)
	}

	// Low-memory / safe install path: keep panel UI up without loading cores.
	if config.IsSkipCore() && !service.ProxyClientWantsCore() {
		logger.Warning("SUI_SKIP_CORE is enabled: sing-box/Xray will not auto-start. Start cores from the panel when ready.")
		return nil
	}

	if err := a.configService.RestoreRelayIPv6(); err != nil {
		logger.Warning("restore relay IPv6 addresses failed: ", err)
	}
	if e := a.configService.RestoreTsubasa(); e != nil {
		logger.Warning("Tsubasa: ", e)
	}
	err = a.configService.StartCore()
	if err != nil {
		logger.Error(err)
	} else if err = service.RestoreLinks(); err != nil {
		logger.Warning("1S-Link: ", err)
	}

	return nil
}

func (a *APP) Stop() {
	if a.stopNetwork != nil {
		a.stopNetwork()
	}
	service.StopTsubasa()
	service.StopLinks()
	service.StopDomainDNS()
	service.StopEmbeddedAgent()
	a.cronJob.Stop()
	if err := a.subServer.Stop(); err != nil {
		logger.Warning("stop Sub Server err:", err)
	}
	if err := a.webServer.Stop(); err != nil {
		logger.Warning("stop Web Server err:", err)
	}
	if err := a.configService.StopCore(); err != nil {
		logger.Warning("stop Core err:", err)
	}
}

func (a *APP) initLog() {
	switch config.GetLogLevel() {
	case config.Debug:
		logger.InitLogger(logging.DEBUG)
	case config.Info:
		logger.InitLogger(logging.INFO)
	case config.Warn:
		logger.InitLogger(logging.WARNING)
	case config.Error:
		logger.InitLogger(logging.ERROR)
	default:
		log.Fatal("unknown log level:", config.GetLogLevel())
	}
}

func (a *APP) RestartApp() {
	a.Stop()
	if err := a.Start(); err != nil {
		logger.Error("restart app err: ", err)
	}
}

func (a *APP) GetCore() *core.Core {
	return a.core
}
