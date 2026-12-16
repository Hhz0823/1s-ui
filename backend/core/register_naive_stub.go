//go:build !with_naive_outbound

package core

import (
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/sagernet/sing-box/adapter/outbound"
)

const NaiveOutboundSupported = false

func registerNaiveOutbound(registry *outbound.Registry) {
	// naive outbound is disabled when built without with_naive_outbound tag
	logger.Error("naive outbound is disabled when built without with_naive_outbound tag")
}
