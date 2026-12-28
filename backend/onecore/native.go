//go:build with_onecore && !openwrt_lite

package onecore

import (
	"context"
	"errors"
	"io"

	"github.com/Hhz0823/1s-ui/internal/tsout"
	"github.com/Hhz0823/1s-ui/internal/xengine"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"
)

func sing(ctx context.Context, raw []byte, slot *xengine.Slot) (io.Closer, xengine.Lookup, error) {
	ctx = include.Context(ctx)
	xengine.Register(ctx)
	tsout.Register(service.FromContext[adapter.OutboundRegistry](ctx).(*outbound.Registry))
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, raw)
	if err != nil {
		return nil, nil, err
	}
	for _, ep := range options.Endpoints {
		if err = checkVPNFiles(ep.Options); err != nil {
			return nil, nil, err
		}
	}
	checkOnly := slot == nil
	if checkOnly {
		slot = &xengine.Slot{}
		options.Log = &option.LogOptions{Disabled: true}
	}
	ctx = service.ContextWithPtr(ctx, slot)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	if err != nil || checkOnly {
		cleanupErr := releaseUnstartedEndpoints(ctx)
		if instance != nil {
			cleanupErr = errors.Join(cleanupErr, instance.Close())
		}
		return nil, nil, errors.Join(err, cleanupErr)
	}
	if err = instance.Start(); err != nil {
		return nil, nil, err
	}
	return instance, instance.Outbound().Outbound, nil
}

// sing-box 1.14 constructs VPN devices in box.New but registers their
// cleanup callbacks only at Initialize. Closing an unstarted box otherwise
// leaves gVisor workers running, including after a later constructor fails.
// Only initialize the teardown hooks of these endpoint types. Do not bind
// listeners, launch clients, or initialize a Tailscale state directory.
func releaseUnstartedEndpoints(ctx context.Context) error {
	manager := service.FromContext[adapter.EndpointManager](ctx)
	if manager == nil {
		return nil
	}
	scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
	var err error
	for _, ep := range manager.Endpoints() {
		switch ep.Type() {
		case C.TypeOpenVPNClient, C.TypeOpenVPNServer, C.TypeOpenConnect, C.TypeWireGuard:
			err = errors.Join(err, ep.Start(adapter.StartStateInitialize, scope))
		}
	}
	return errors.Join(err, scope.Close())
}
