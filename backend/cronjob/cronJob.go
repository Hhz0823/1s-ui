package cronjob

import (
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"

	"github.com/robfig/cron/v3"
)

type CronJob struct {
	mu      sync.Mutex
	cron    *cron.Cron
	timers  []*time.Timer
	stopped bool
}

func NewCronJob() *CronJob {
	return &CronJob{}
}

func (c *CronJob) scheduleOnce(d time.Duration, fn func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		return
	}
	timer := time.AfterFunc(d, func() {
		c.mu.Lock()
		stopped := c.stopped
		c.mu.Unlock()
		if stopped {
			return
		}
		fn()
	})
	c.timers = append(c.timers, timer)
}

func (c *CronJob) Start(loc *time.Location, globalReset string) error {
	c.mu.Lock()
	c.stopped = false
	c.timers = nil
	c.cron = cron.New(cron.WithLocation(loc), cron.WithParser(service.ResetCronParser))
	cr := c.cron
	c.mu.Unlock()
	cr.Start()

	go func() {
		// Start stats job
		cr.AddJob("@every 10s", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(&StatsJob{}))
		// Start expiry job
		cr.AddJob("@every 1m", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(NewDepleteJob()))
		// Periodic global traffic reset, only when a valid cron spec is configured
		if globalReset != "" && globalReset != "off" {
			schedule, err := service.ResetCronParser.Parse(globalReset)
			if err != nil {
				logger.Warning("invalid globalReset cron spec <", globalReset, ">: ", err)
			} else {
				cr.AddJob(globalReset, NewResetTrafficJob(schedule))
			}
		}
		// Start deleting old stats
		cr.AddJob("@daily", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(&DelStatsJob{}))
		// Start core if it is not running
		cr.AddJob("@every 5s", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(NewCheckCoreJob()))
		// Fail SD-WAN traffic over as soon as the active exit breaks
		cr.AddJob("@every 5s", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(NewSdwanHealJob()))
		// Store server monitor history and merge old rows
		metrics := &service.AgentService{}
		cr.AddJob("@every 1m", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
			if err := metrics.FlushAgentMetrics(); err != nil {
				logger.Warning("store server metrics: ", err)
			}
		})))
		cr.AddJob("@hourly", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
			if err := metrics.CompactAgentMetrics(); err != nil {
				logger.Warning("compact server metrics: ", err)
			}
		})))
		// Check proxy and node monitors when they are due
		proxies := &service.ProxyMonitorService{}
		cr.AddJob("@every 10s", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
			proxies.RunDue(time.Now())
		})))
		// Follow changes to nodes picked from a server's inbounds
		cr.AddJob("@every 2m", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
			proxies.RefreshNodeLinks(time.Now())
		})))
		// Proxy client: subscriptions, weekly rule files, and the dnsmasq
		// hand-off on OpenWrt following whether sing-box serves DNS.
		if service.ProxyClientPanelAvailable() {
			client := &service.ProxyClientService{}
			cr.AddJob("@every 10m", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
				client.UpdateDueSubscriptions(time.Now())
			})))
			cr.AddJob("@every 6h", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
				client.RefreshOldRuleSets(time.Now())
			})))
			cr.AddJob("@every 1m", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
				client.SyncDNS()
			})))
		}
		cr.AddJob("@hourly", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(cron.FuncJob(func() {
			if err := proxies.CleanupProxyResults(); err != nil {
				logger.Warning("clean proxy checks: ", err)
			}
		})))
		// database WAL checkpoint
		cr.AddJob("@every 10m", cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(NewWALCheckpointJob()))
		// Renew generated certificates; the first run waits for the core.
		renew := cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(NewTLSRenewJob())
		cr.AddJob("@every 6h", renew)
		c.scheduleOnce(30*time.Second, renew.Run)
		// Keep the web UI at the panel's version
		repairUI := cron.NewChain(cron.SkipIfStillRunning(cron.DiscardLogger)).Then(NewFrontendRepairJob())
		cr.AddJob("@every 1h", repairUI)
		c.scheduleOnce(20*time.Second, repairUI.Run)
	}()

	return nil
}

func (c *CronJob) Stop() {
	c.mu.Lock()
	c.stopped = true
	timers := c.timers
	c.timers = nil
	cr := c.cron
	c.cron = nil
	c.mu.Unlock()
	for _, timer := range timers {
		if timer != nil {
			timer.Stop()
		}
	}
	if cr != nil {
		ctx := cr.Stop()
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}
