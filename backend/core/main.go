package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/Hhz0823/1s-ui/internal/xengine"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	_ "github.com/sagernet/sing-box/experimental/clashapi"
	_ "github.com/sagernet/sing-box/experimental/v2rayapi"
	_ "github.com/sagernet/sing-box/transport/v2rayquic"
	"github.com/sagernet/sing/service"
)

var (
	globalCtx     context.Context
	globalCtxOnce sync.Once
)

type Core struct {
	xray          xengine.Slot
	activeBox     atomic.Pointer[Box]
	lifecycle     sync.Mutex
	inboundLimits map[string]InboundBandwidthLimit
}

// NewCore creates a lightweight handle. Full sing-box protocol registries are
// initialized lazily on first Start/GetCtx so safe-mode panel boots use less RAM.
func NewCore() *Core {
	return &Core{
		inboundLimits: make(map[string]InboundBandwidthLimit),
	}
}

func (c *Core) SetInboundLimits(limits map[string]InboundBandwidthLimit) {
	copyLimits := make(map[string]InboundBandwidthLimit, len(limits))
	for tag, limit := range limits {
		copyLimits[tag] = limit
	}
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.inboundLimits = copyLimits
	instance := c.GetInstance()
	if instance != nil && instance.StatsTracker() != nil {
		instance.StatsTracker().SyncInboundLimits(copyLimits)
	}
}

func (c *Core) SetInboundLimit(tag string, limit InboundBandwidthLimit) {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	c.inboundLimits[tag] = limit
	instance := c.GetInstance()
	if instance != nil && instance.StatsTracker() != nil {
		instance.StatsTracker().SetInboundLimit(tag, limit)
	}
}

func (c *Core) RemoveInboundLimit(tag string) {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	delete(c.inboundLimits, tag)
	instance := c.GetInstance()
	if instance != nil && instance.StatsTracker() != nil {
		instance.StatsTracker().RemoveInboundLimit(tag)
	}
}

func ensureGlobalCtx() {
	globalCtxOnce.Do(func() {
		globalCtx = newContext(context.Background())
		xengine.Register(globalCtx)
	})
}

func (c *Core) GetCtx() context.Context {
	if instance := c.GetInstance(); instance != nil {
		return instance.runtimeCtx
	}
	ensureGlobalCtx()
	return globalCtx
}

func (c *Core) GetInstance() *Box {
	if c == nil {
		return nil
	}
	return c.activeBox.Load()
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
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	if c.IsRunning() {
		return errors.New("sing-box is already running")
	}
	ensureGlobalCtx()
	history := urltest.NewHistoryStorage()
	ctx := service.ContextWithPtr(service.ExtendContext(globalCtx), history)
	ctx = service.ContextWithPtr(ctx, &c.xray)
	instance, err := newBox(ctx, sbConfig)
	if err != nil {
		return err
	}
	instance.runtimeCtx, instance.urlHistory = ctx, history
	instance.StatsTracker().SyncInboundLimits(c.inboundLimits)
	// Publish the complete set of managers together, only after ports are bound.
	if err = instance.Start(); err != nil {
		return err
	}
	c.activeBox.Store(instance)
	return nil
}

func (c *Core) RouteCounts() map[RouteTags]int {
	if c == nil {
		return nil
	}
	if b := c.activeBox.Load(); b != nil {
		return b.ConnTracker().RouteCounts()
	}
	return nil
}

func (c *Core) LandingCounts() map[string]int {
	if c != nil {
		if b := c.activeBox.Load(); b != nil {
			return b.ConnTracker().LandingCounts()
		}
	}
	return nil
}

func (c *Core) resolveExit(tag string) (adapter.Outbound, bool) {
	if c != nil {
		if b := c.activeBox.Load(); b != nil {
			return b.Outbound().Outbound(tag)
		}
	}
	return nil, false
}

func (c *Core) Stop() error {
	c.lifecycle.Lock()
	defer c.lifecycle.Unlock()
	if old := c.activeBox.Swap(nil); old != nil {
		return old.Close()
	}
	return nil
}

func (c *Core) IsRunning() bool { return c.GetInstance() != nil }
