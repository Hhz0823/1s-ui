//go:build !with_naive_outbound

package core

import "github.com/sagernet/sing-box/adapter/outbound"

const NaiveOutboundSupported = false

// An optional protocol being absent is not a startup failure.
func registerNaiveOutbound(*outbound.Registry) {}
