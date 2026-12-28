//go:build !with_onecore || openwrt_lite

package onecore

import (
	"context"
	"errors"
	"io"

	"github.com/Hhz0823/1s-ui/internal/xengine"
)

func sing(context.Context, []byte, *xengine.Slot) (io.Closer, xengine.Lookup, error) {
	return nil, nil, errors.New("requires the full 1S-Core build")
}
