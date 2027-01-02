package core

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"
)

type OutboundDelay struct {
	Delay uint16
	Time  time.Time
}

// OutboundGroupStatus describes a running selector/urltest group.
type OutboundGroupStatus struct {
	Now     string
	TCP     string
	UDP     string
	Members []string
	Delays  map[string]OutboundDelay
}

func (b *Box) runningGroup(tag string) (adapter.OutboundGroup, error) {
	if b == nil {
		return nil, errors.New("sing-box is not running")
	}
	outbound, found := b.outbound.Outbound(tag)
	if !found {
		return nil, errors.New("outbound group not found")
	}
	group, ok := outbound.(adapter.OutboundGroup)
	if !ok {
		return nil, errors.New("outbound is not a group")
	}
	return group, nil
}

func selectedGroupTag(group adapter.OutboundGroup) string {
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		if outbound := group.Selected(network); outbound != nil {
			return outbound.Tag()
		}
	}
	return ""
}

// GroupStatus returns the member currently selected by a group outbound and
// the latest delay sing-box measured for each member.
func (c *Core) GroupStatus(tag string) (*OutboundGroupStatus, error) {
	b := c.GetInstance()
	group, err := b.runningGroup(tag)
	if err != nil {
		return nil, err
	}
	status := &OutboundGroupStatus{Members: group.All(), Delays: map[string]OutboundDelay{}}
	if tcp := group.Selected(N.NetworkTCP); tcp != nil {
		status.TCP = tcp.Tag()
	}
	if udp := group.Selected(N.NetworkUDP); udp != nil {
		status.UDP = udp.Tag()
	}
	status.Now = status.TCP
	if status.Now == "" {
		status.Now = status.UDP
	}
	for _, member := range status.Members {
		if history := b.urlHistory.LoadURLTestHistory(member); history != nil {
			status.Delays[member] = OutboundDelay{Delay: history.Delay, Time: history.Time}
		}
	}
	return status, nil
}

// groupChecker is implemented by sing-box urltest outbounds; unlike URLTest it
// re-tests members that were measured recently and then re-selects.
type groupChecker interface {
	CheckOutbounds()
}

// GroupCheckNow re-tests every member of a urltest group immediately and lets
// the group switch to the best one.
func (c *Core) GroupCheckNow(tag string) error {
	b := c.GetInstance()
	group, err := b.runningGroup(tag)
	if err != nil {
		return err
	}
	checker, ok := group.(groupChecker)
	if !ok {
		return errors.New("outbound group does not support URL tests")
	}
	checker.CheckOutbounds()
	return nil
}

// GroupHeal speeds up failover. sing-box drops the URL-test history of a
// member when a connection through it fails, but only re-selects on its next
// periodic test. When the active member has no history, re-test right away.
func (c *Core) GroupHeal(tag string) (bool, error) {
	b := c.GetInstance()
	group, err := b.runningGroup(tag)
	if err != nil {
		return false, err
	}
	if now := selectedGroupTag(group); now != "" && b.urlHistory.LoadURLTestHistory(now) != nil {
		return false, nil
	}
	checker, ok := group.(groupChecker)
	if !ok {
		return false, nil
	}
	checker.CheckOutbounds()
	return true, nil
}

// GroupURLTest runs a URL test for the members of a urltest group whose last
// result is older than the group interval.
func (c *Core) GroupURLTest(ctx context.Context, tag string) (map[string]uint16, error) {
	b := c.GetInstance()
	group, err := b.runningGroup(tag)
	if err != nil {
		return nil, err
	}
	tester, ok := group.(adapter.URLTestGroup)
	if !ok {
		return nil, errors.New("outbound group does not support URL tests")
	}
	return tester.URLTest(ctx)
}

// ValidateOutboundJSON decodes an outbound with the same registries sing-box
// uses at start, so invalid generated configs are caught before they can stop
// the whole core from starting.
func ValidateOutboundJSON(raw []byte) error {
	ensureGlobalCtx()
	var outbound option.Outbound
	return outbound.UnmarshalJSONContext(globalCtx, raw)
}

// ValidateInboundJSON decodes an inbound with the runtime's protocol registry.
func ValidateInboundJSON(raw []byte) error {
	ensureGlobalCtx()
	var inbound option.Inbound
	if err := inbound.UnmarshalJSONContext(globalCtx, raw); err != nil {
		return err
	}
	switch opts := inbound.Options.(type) {
	case *option.NaiveInboundOptions:
		if opts.Network != "tcp" {
			return ValidateNaiveCongestion(opts.QUICCongestionControl)
		}
	case *option.TunInboundOptions:
		if !opts.AutoRoute && (opts.AutoRedirect || opts.StrictRoute) {
			return errors.New("TUN strict_route and auto_redirect require auto_route")
		}
	case *option.ShadowTLSInboundOptions:
		if strings.TrimSpace(opts.Handshake.Server) == "" || opts.Handshake.ServerPort == 0 {
			return errors.New("ShadowTLS requires a handshake server and port")
		}
	case *option.HysteriaInboundOptions:
		if opts.UpMbps < 0 || opts.DownMbps < 0 || opts.UpMbps == 0 && opts.Up.Value() == 0 || opts.DownMbps == 0 && opts.Down.Value() == 0 {
			return errors.New("Hysteria requires positive upload and download rates")
		}
	}
	return nil
}

// ValidateNaiveCongestion mirrors the server, whose choices differ from Cronet's.
func ValidateNaiveCongestion(name string) error {
	switch name {
	case "", "bbr", "cubic", "reno":
		return nil
	}
	return errors.New("NaiveProxy QUIC inbound congestion control must be bbr, cubic or reno")
}

// ValidateEndpointJSON decodes an endpoint with the runtime's protocol registry.
func ValidateEndpointJSON(raw []byte) error {
	ensureGlobalCtx()
	var endpoint option.Endpoint
	return endpoint.UnmarshalJSONContext(globalCtx, raw)
}

func ValidateServiceJSON(raw []byte) error {
	ensureGlobalCtx()
	var service option.Service
	return service.UnmarshalJSONContext(globalCtx, raw)
}

// HasInbound reports whether the running core serves an inbound with tag.
func (c *Core) HasInbound(tag string) bool {
	b := c.GetInstance()
	if b == nil {
		return false
	}
	_, found := b.inbound.Get(tag)
	return found
}

// HasOutbound reports whether the running core has an outbound or endpoint
// with tag, i.e. whether it can be measured.
func (c *Core) HasOutbound(tag string) bool {
	_, err := c.OutboundDialer(tag)
	return err == nil
}
