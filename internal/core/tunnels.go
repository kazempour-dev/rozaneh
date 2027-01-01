package core

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
)

// TunnelChoice is what the owner decides about one tunnel of an edge.
type TunnelChoice struct {
	Kind tunnel.Kind `json:"kind" enum:"gost,gost-ws,rathole,backpack,hysteria2,dns"`
	On   bool        `json:"on"`
	// Port is where the listening server accepts the tunnel. DNS has none.
	Port uint16 `json:"port,omitempty"`
	// Reverse is true when the exit opens the tunnel.
	Reverse bool           `json:"reverse"`
	Carrier tunnel.Carrier `json:"carrier,omitempty" enum:"stealth,http,websocket"`
}

// ErrTunnels is returned for a choice of tunnels that cannot work.
var ErrTunnels = errors.New("leave at least one tunnel besides DNS switched on")

// firstKinds are the tunnels of edges that are too old to tell which ones they know.
var firstKinds = []tunnel.Kind{tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.Hysteria2, tunnel.DNS}

// kinds lists the tunnels that the edge knows, in the usual order.
func (e Edge) kinds() []tunnel.Kind {
	if said := e.ParseReport().Kinds; len(said) > 0 {
		return slices.DeleteFunc(slices.Clone(tunnel.Kinds), func(k tunnel.Kind) bool { return !slices.Contains(said, k) })
	}
	return firstKinds
}

// Selects reports whether the edge understands an order of tunnels.
func (e Edge) Selects() bool { return len(e.ParseReport().Kinds) > 0 }

// Choices lists the tunnels of the edge: as the owner has set them, or all of them as Rozaneh runs them.
func (e Edge) Choices() []TunnelChoice {
	list := slices.Clone(e.Manual)
	for _, kind := range e.kinds() {
		if slices.ContainsFunc(e.Manual, func(c TunnelChoice) bool { return c.Kind == kind }) {
			continue
		}
		c := TunnelChoice{Kind: kind, On: len(e.Manual) == 0, Reverse: kind.ByExit() || (e.Reverse && kind.Reversible())}
		if kind != tunnel.DNS {
			c.Port = e.Tunnels[kind].Port
		}
		if kind == tunnel.BackPack {
			c.Carrier = tunnel.Stealth
		}
		list = append(list, c)
	}
	return list
}

// ChooseTunnels stores the order and settings of the owner. An empty list gives the choice back to Rozaneh.
func (c *Core) ChooseTunnels(ctx context.Context, id string, choices []TunnelChoice) error {
	edges, err := c.Edges(ctx)
	if err != nil {
		return err
	}
	return c.ChangeEdge(ctx, id, func(e *Edge) error {
		if len(choices) > 0 {
			if !e.Selects() {
				return ErrOldEdge
			}
			state := c.State()
			taken := state.tunnelPorts(*e, edges)
			taken[c.Config.Listen] = true
			if err := e.check(choices, taken); err != nil {
				return err
			}
		}
		e.Manual = choices
		return nil
	})
}

// tunnelPorts lists what the tunnels of an edge must leave alone on both servers.
func (s *State) tunnelPorts(e Edge, edges []Edge) map[uint16]bool {
	taken := map[uint16]bool{22: true, 53: true, 80: true, e.Control: true}
	for _, name := range PortNames {
		taken[s.port(name)], taken[e.port(s, name)] = true, true
	}
	for _, o := range s.Settings.Own {
		taken[o.Port], taken[e.port(s, o.portName())] = true, true
	}
	for _, p := range []uint16{s.Local.API, s.Local.Fallback, s.Local.Ingress, s.Local.VayDNS, s.Local.DNSTT, s.Local.DNSProxy} {
		taken[p] = true
	}
	for _, t := range e.Tunnels {
		taken[t.Entry] = true
	}
	for _, other := range edges {
		if other.ID == e.ID {
			continue
		}
		for _, choice := range other.Choices() {
			taken[choice.Port] = true
		}
	}
	return taken
}

func (e Edge) check(choices []TunnelChoice, taken map[uint16]bool) error {
	known, seen, on := e.kinds(), map[tunnel.Kind]bool{}, false
	for i := range choices {
		choice := &choices[i]
		if !slices.Contains(known, choice.Kind) || seen[choice.Kind] {
			return ErrTunnels
		}
		seen[choice.Kind] = true
		choice.Reverse = choice.Kind.ByExit() || (choice.Reverse && choice.Kind.Reversible())
		if choice.Kind != tunnel.BackPack {
			choice.Carrier = ""
		} else if !slices.Contains(tunnel.Carriers, choice.Carrier) {
			return ErrTunnels
		}
		if choice.Kind == tunnel.DNS {
			choice.Port = 0
			continue
		}
		if choice.Port == 0 || taken[choice.Port] {
			return fmt.Errorf("%w: %d", ErrPort, choice.Port)
		}
		taken[choice.Port] = true
		on = on || choice.On
	}
	if !on {
		return ErrTunnels
	}
	return nil
}
