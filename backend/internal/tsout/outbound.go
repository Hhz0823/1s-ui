// Package tsout connects the 1S-Core outbound registry to Yamabiko.
package tsout

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/Hhz0823/1s-ui/internal/tsubasa"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/socks"
	M "github.com/sagernet/sing/common/metadata"
)

func Register(registry *outbound.Registry) {
	outbound.Register[TsubasaOptions](registry, tsubasa.Scheme, newTsubasaOutbound)
}

type TsubasaOptions struct {
	Link string `json:"link"`
	node tsubasa.Node
}

// The standalone "check" command decodes options without creating the outbound.
func (o *TsubasaOptions) UnmarshalJSON(raw []byte) error {
	var fields map[string]string
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 1 {
		return errors.New("Tsubasa 出站只接受分享链接")
	}
	n, err := tsubasa.Parse(fields["link"])
	if err != nil {
		return err
	}
	o.Link, o.node = n.URI(), n
	return nil
}

type tsubasaOutbound struct {
	outbound.Adapter
	node    tsubasa.Node
	ctx     context.Context
	router  adapter.Router
	logger  log.ContextLogger
	mu      sync.Mutex
	process *tsubasa.Process
	local   adapter.Outbound
	closed  bool
	retry   time.Time
}

func newTsubasaOutbound(ctx context.Context, r adapter.Router, l log.ContextLogger, tag string, opt TsubasaOptions) (adapter.Outbound, error) {
	if opt.node.Host == "" {
		return nil, errors.New("Tsubasa 出站缺少分享链接")
	}
	return &tsubasaOutbound{Adapter: outbound.NewAdapter(tsubasa.Scheme, tag, []string{"tcp", "udp"}, nil), node: opt.node, ctx: ctx, router: r, logger: l}, nil
}

func (o *tsubasaOutbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	// Creating a preview or checking a configuration must never launch a
	// program. The first actual proxied request starts this outbound's child.
	if stage == adapter.StartStateStart {
		scope.Add(func() error {
			o.mu.Lock()
			o.closed = true
			p := o.process
			o.mu.Unlock()
			p.Stop()
			return nil
		})
	}
	return nil
}

func (o *tsubasaOutbound) startClient() (adapter.Outbound, *tsubasa.Process, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.closed || o.ctx.Err() != nil {
		return nil, nil, net.ErrClosed
	}
	if o.process.Running() {
		return o.local, o.process, nil
	}
	if time.Now().Before(o.retry) {
		return nil, nil, errors.New("Yamabiko 正在等待重试")
	}
	o.retry = time.Now().Add(5 * time.Second)
	child, port, e := tsubasa.StartClient(o.node)
	if e != nil {
		return nil, nil, e
	}
	local, e := socks.NewOutbound(o.ctx, o.router, o.logger, o.Tag(), option.SOCKSOutboundOptions{ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port}, Version: "5"})
	if e != nil {
		child.Stop()
		return nil, nil, e
	}
	o.process, o.local = child, local
	return local, child, nil
}

func (o *tsubasaOutbound) ready(ctx context.Context) (adapter.Outbound, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	local, p, e := o.startClient()
	if e != nil {
		return nil, e
	}
	wait, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if e = p.Ready(wait); e != nil {
		return nil, e
	}
	return local, nil
}

func (o *tsubasaOutbound) DialContext(ctx context.Context, network string, d M.Socksaddr) (net.Conn, error) {
	local, e := o.ready(ctx)
	if e != nil {
		return nil, e
	}
	return local.DialContext(ctx, network, d)
}

func (o *tsubasaOutbound) ListenPacket(ctx context.Context, d M.Socksaddr) (net.PacketConn, error) {
	local, e := o.ready(ctx)
	if e != nil {
		return nil, e
	}
	return local.ListenPacket(ctx, d)
}
