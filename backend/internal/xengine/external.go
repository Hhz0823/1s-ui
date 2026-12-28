//go:build !with_onecore || openwrt_lite

package xengine

import (
	"context"
	"errors"
)

const Built = false

type Lookup = any

func Enabled() bool            { return false }
func Version() string          { return "" }
func Register(context.Context) {}

type Prepared struct{}

func Prepare([]byte, []byte) (*Prepared, error)  { return nil, Validate(nil) }
func (*Prepared) Start(Lookup) (*Runtime, error) { return nil, Validate(nil) }
func Validate([]byte) error                      { return errors.New("embedded Xray unavailable") }
func Start([]byte, Lookup) (*Runtime, error)     { return nil, Validate(nil) }
