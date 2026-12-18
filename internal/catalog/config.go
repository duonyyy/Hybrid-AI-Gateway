// M2-T02 — trusted operator endpoint/egress configuration; never a request DTO.
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/netip"
)

type CIDREgress struct{ prefixes []netip.Prefix }

func NewCIDREgress(prefixes []netip.Prefix) (*CIDREgress, error) {
	if len(prefixes) > 256 {
		return nil, ErrEndpointDenied
	}
	copy := append([]netip.Prefix(nil), prefixes...)
	for _, p := range copy {
		if !p.IsValid() || p != p.Masked() || p.Addr().Zone() != "" || p.Addr().Is4In6() {
			return nil, ErrEndpointDenied
		}
	}
	return &CIDREgress{copy}, nil
}
func (e *CIDREgress) Authorize(ctx context.Context, _ string, address netip.AddrPort) error {
	if ctx.Err() != nil {
		return ErrEndpointDenied
	}
	for _, p := range e.prefixes {
		if p.Contains(address.Addr()) {
			return nil
		}
	}
	return ErrEndpointDenied
}
func ReadSecurityConfig(reader io.Reader) (*Security, error) {
	var config struct {
		Rules  []Rule         `json:"rules"`
		Egress []netip.Prefix `json:"egress_cidrs"`
	}
	raw, err := io.ReadAll(io.LimitReader(reader, (512<<10)+1))
	if err != nil || len(raw) > 512<<10 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, ErrEndpointDenied
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&config) != nil {
		return nil, ErrEndpointDenied
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return nil, ErrEndpointDenied
	}
	if len(config.Rules) > 0 && len(config.Egress) == 0 {
		return nil, ErrEndpointDenied
	}
	egress, err := NewCIDREgress(config.Egress)
	if err != nil {
		return nil, ErrEndpointDenied
	}
	return NewSecurity(config.Rules, nil, egress, nil)
}
