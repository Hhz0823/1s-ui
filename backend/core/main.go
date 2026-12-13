package core

import (
	"context"
	"sync"
	"sync/atomic"

	"github.com/Hhz0823/1s-ui/core/manager"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	_ "github.com/sagernet/sing-box/experimental/clashapi"
	_ "github.com/sagernet/sing-box/experimental/v2rayapi"
	"github.com/sagernet/sing-box/log"
	_ "github.com/sagernet/sing-box/transport/v2rayquic"
	"github.com/sagernet/sing/service"
)

var (
	globalCtx        context.Context
	globalCtxOnce    sync.Once
	inbound_manager  *manager.InboundManager
	outbound_manager *manager.OutboundManager
	service_manager  *manager.ServiceManager
	endpoint_manager *manager.EndpointManager
	router           adapter.Router
	factory          log.Factory
)

type Core struct {
	activeTracker atomic.Pointer[ConnTracker]
	isRunning     bool
	instance      *Box
	runtimeCtx    context.Context
	urlHistory    *urltest.HistoryStorage
	limitsAccess  sync.RWMutex
	inboundLimits map[string]InboundBandwidthLimit
}

// NewCore creates a lightweight handle. Full sing-box protocol registries are
// initialized lazily on first Start/GetCtx so safe-mode panel boots use less RAM.
func NewCore() *Core {
	return &Core{
		isRunning:     false,
		instance:      nil,
		inboundLimits: make(map[string]InboundBandwidthLimit),
	}
}

func (c *Core) SetInboundLimits(limits map[string]InboundBandwidthLimit) {
	copyLimits := make(map[string]InboundBandwidthLimit, len(limits))
	for tag, limit := range limits {
		copyLimits[tag] = limit
	}
	c.limitsAccess.Lock()
	c.inboundLimits = copyLimits
	instance := c.instance
	c.limitsAccess.Unlock()
	if instance != nil && instance.StatsTracker() != nil {
		instance.StatsTracker().SyncInboundLimits(copyLimits)
	}
}

func (c *Core) SetInboundLimit(tag string, limit InboundBandwidthLimit) {
	c.limitsAccess.Lock()
	c.inboundLimits[tag] = limit
	instance := c.instance
	c.limitsAccess.Unlock()
	if instance != nil && instance.StatsTracker() != nil {
		instance.StatsTracker().SetInboundLimit(tag, limit)
	}
}

func (c *Core) RemoveInboundLimit(tag string) {
	c.limitsAccess.Lock()
	delete(c.inboundLimits, tag)
	instance := c.instance
	c.limitsAccess.Unlock()
	if instance != nil && instance.StatsTracker() != nil {
		instance.StatsTracker().RemoveInboundLimit(tag)
	}
}

func (c *Core) applyInboundLimits() {
	c.limitsAccess.RLock()
	limits := make(map[string]InboundBandwidthLimit, len(c.inboundLimits))
	for tag, limit := range c.inboundLimits {
		limits[tag] = limit
	}
	instance := c.instance
	c.limitsAccess.RUnlock()
	if instance != nil && instance.StatsTracker() != nil {
		instance.StatsTracker().SyncInboundLimits(limits)
	}
}

func ensureGlobalCtx() {
	globalCtxOnce.Do(func() {
		globalCtx = newContext(context.Background())
	})
}

func (c *Core) GetCtx() context.Context {
	if c.runtimeCtx != nil {
		return c.runtimeCtx
	}
	ensureGlobalCtx()
	return globalCtx
}

func (c *Core) GetInstance() *Box {
	return c.instance
}

// ValidateConfig builds the configured components without binding ports.
func ValidateConfig(raw []byte) error {
	ensureGlobalCtx()
	ctx := service.ExtendContext(globalCtx)
	instance, err := newBox(ctx, raw)
	if err != nil {
		return err
	}
	return instance.Close()
}

func (c *Core) Start(sbConfig []byte) error {
	ensureGlobalCtx()

	history := urltest.NewHistoryStorage()
	ctx := service.ContextWithPtr(service.ExtendContext(globalCtx), history)
	var err error
	c.instance, err = newBox(ctx, sbConfig)
	if err != nil {
		return err
	}
	c.applyInboundLimits()

	err = c.instance.Start()
	if err != nil {
		_ = c.instance.Close()
		c.instance = nil
		return err
	}

	c.runtimeCtx = ctx
	c.urlHistory = history
	inbound_manager = c.instance.Inbound()
	outbound_manager = c.instance.Outbound()
	service_manager = c.instance.service
	endpoint_manager = c.instance.Endpoint()
	router = c.instance.Router()
	factory = c.instance.LogFactory()

	c.activeTracker.Store(c.instance.ConnTracker())
	c.isRunning = true
	return nil
}

func (c *Core) RouteCounts() map[RouteTags]int {
	if c == nil {
		return nil
	}
	return c.activeTracker.Load().RouteCounts()
}

func (c *Core) Stop() error {
	c.activeTracker.Store(nil)
	c.isRunning = false
	c.runtimeCtx = nil
	if c.instance == nil {
		return nil
	}
	err := c.instance.Close()
	c.instance = nil
	return err
}

func (c *Core) IsRunning() bool {
	return c.isRunning
}
