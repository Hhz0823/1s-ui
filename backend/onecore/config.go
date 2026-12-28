// Package onecore hosts one or both upstream engines and authenticated links
// within a single process. A failed start releases previously opened listeners.
package onecore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/Hhz0823/1s-ui/internal/xengine"
	"github.com/Hhz0823/1s-ui/onecore/transport"
)

const Version = "0.1.0"

// ErrVPNCredentials carries no paths or key material, so clients may display it directly.
var ErrVPNCredentials = errors.New("check the VPN certificate, key pair and credential file paths")

type Config struct {
	Version int                `json:"version"`
	SingBox json.RawMessage    `json:"sing_box,omitempty"`
	Xray    json.RawMessage    `json:"xray,omitempty"`
	Links   []transport.Config `json:"links,omitempty"`
}

func LinkFile(c transport.Config) Config { return Config{Version: 1, Links: []transport.Config{c}} }

// Guess only from engine-specific keys. Shared fields such as log and DNS
// cannot select an engine, and mixed documents must use the explicit wrapper.
func detectFormat(raw []byte) (string, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return "", errors.New("expected a JSON object")
	}
	if top["version"] != nil || top["sing_box"] != nil || top["xray"] != nil || top["links"] != nil {
		return "onecore", nil
	}
	sb, xr := top["route"] != nil || top["endpoints"] != nil, top["routing"] != nil || top["observatory"] != nil
	for _, k := range []string{"inbounds", "outbounds"} {
		if top[k] == nil {
			continue
		}
		var items []struct{ Type, Protocol string }
		if err := json.Unmarshal(top[k], &items); err != nil {
			return "", errors.New("invalid inbound or outbound list")
		}
		for _, item := range items {
			sb = sb || item.Type != ""
			xr = xr || item.Protocol != ""
		}
	}
	if sb == xr {
		return "", errors.New("ambiguous configuration, choose -format sing-box or xray, or use a version 1 wrapper")
	}
	if sb {
		return "sing-box", nil
	}
	return "xray", nil
}

// Parse decodes and validates a configuration without starting its listeners.
func Parse(raw []byte, format string) (Config, error) {
	c, err := Decode(raw, format)
	if err != nil {
		return c, err
	}
	return c, c.Check()
}

// Decode selects a configuration format. Call Check for offline validation
// or Start to validate and run it without constructing the engines twice.
func Decode(raw []byte, format string) (Config, error) {
	c := Config{Version: 1}
	if !json.Valid(raw) {
		return c, errors.New("invalid JSON")
	}
	if format == "auto" || format == "json" {
		kind, err := detectFormat(raw)
		if err != nil {
			return c, err
		}
		format = kind
	}
	switch format {
	case "onecore":
		c.Version = 0
		d := json.NewDecoder(bytes.NewReader(raw))
		d.DisallowUnknownFields()
		if err := d.Decode(&c); err != nil {
			return c, errors.New("invalid 1S-Core file or unsupported field")
		}
	case "sing-box":
		c.SingBox = raw
	case "xray":
		c.Xray = raw
	default:
		return c, errors.New("choose auto, onecore, sing-box or xray format")
	}
	return c, nil
}

func (c Config) Check() error {
	if _, err := c.prepare(); err != nil {
		return err
	}
	if len(c.SingBox) > 0 {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		if _, _, err := sing(ctx, c.SingBox, nil); err != nil {
			return fmt.Errorf("sing-box: %w", err)
		}
	}
	return nil
}

func (c Config) prepare() (*xengine.Prepared, error) {
	if c.Version != 1 {
		return nil, errors.New("expected version 1")
	}
	if len(c.SingBox)+len(c.Xray)+len(c.Links) == 0 {
		return nil, errors.New("no engines or links configured")
	}
	if len(c.Links) > 64 {
		return nil, errors.New("maximum 64 links per process")
	}
	tags := map[string]bool{}
	for i, link := range c.Links {
		if err := link.Check(); err != nil {
			return nil, fmt.Errorf("link #%d: %w", i+1, err)
		}
		if tags[link.Tag] {
			return nil, fmt.Errorf("duplicate link tag at #%d", i+1)
		}
		tags[link.Tag] = true
	}
	for _, v := range []json.RawMessage{c.SingBox, c.Xray} {
		if len(v) > 0 && (!xengine.Built || !bytes.HasPrefix(bytes.TrimSpace(v), []byte("{"))) {
			return nil, errors.New("native engine requires a full build and a JSON object")
		}
	}
	if len(c.Xray) > 0 || len(c.SingBox) > 0 {
		prepared, err := xengine.Prepare(c.SingBox, c.Xray)
		if err != nil {
			return nil, fmt.Errorf("Xray: %w", err)
		}
		return prepared, nil
	}
	return nil, nil
}

type Instance struct {
	Links     []*transport.Link
	resources []io.Closer
	cancel    context.CancelFunc
	slot      xengine.Slot
}

func Start(c Config) (*Instance, error) {
	prepared, err := c.prepare()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Instance{cancel: cancel}
	var lookup xengine.Lookup
	if len(c.SingBox) > 0 {
		b, resolve, err := sing(ctx, c.SingBox, &r.slot)
		lookup = resolve
		if err != nil {
			r.Close()
			return nil, fmt.Errorf("sing-box start: %w", err)
		}
		r.resources = append(r.resources, b)
	}
	if len(c.Xray) > 0 {
		x, err := prepared.Start(lookup)
		if err != nil {
			r.Close()
			return nil, fmt.Errorf("Xray start: %w", err)
		}
		r.resources = append(r.resources, x)
		r.slot.Store(x)
	}
	for i, link := range c.Links {
		running, err := transport.Start(link)
		if err != nil {
			r.Close()
			return nil, fmt.Errorf("start link #%d: %w", i+1, err)
		}
		r.Links = append(r.Links, running)
		r.resources = append(r.resources, running)
	}
	return r, nil
}

func (r *Instance) Close() error {
	r.slot.Store(nil)
	var errs []error
	for i := len(r.resources) - 1; i >= 0; i-- {
		if err := r.resources[i].Close(); err != nil {
			errs = append(errs, err)
		}
	}
	r.resources = nil
	r.cancel()
	return errors.Join(errs...)
}
