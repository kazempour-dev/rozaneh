package core

import (
	"context"
	"errors"
	"maps"
	"net/netip"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

const (
	seenDocument = "seen"
	// seenEvery is how often the last times are written. A crash loses no more than that.
	seenEvery = 5 * time.Minute
	// meetTime limits how long a personal page waits to tell the agent about a device.
	meetTime = 10 * time.Second
	// meetMost limits how many pages do so at once.
	meetMost = 16
)

// presence tells whether the last times must be written. Only poll uses it.
type presence struct {
	changed bool
	written time.Time
}

// loadSeen reads the last times of an earlier run.
func (c *Core) loadSeen(ctx context.Context) error {
	c.watch.seen = map[string]time.Time{}
	if err := c.Store.Get(ctx, seenDocument, &c.watch.seen); err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	return nil
}

// noteSeen remembers who is connected now: one moment for each user, to the
// minute and without any history. The watch is locked.
func (c *Core) noteSeen(users []model.User, moved map[string]bool) {
	now := c.now().UTC().Truncate(time.Minute)
	known := make(map[string]time.Time, len(users))
	for _, u := range users {
		at, ok := c.watch.seen[u.ID]
		if c.watch.devices[u.Alias].Devices > 0 || moved[u.Alias] {
			c.presence.changed = c.presence.changed || !at.Equal(now)
			at, ok = now, true
		}
		if ok {
			known[u.ID] = at
		}
	}
	// Whoever was deleted is forgotten.
	c.presence.changed = c.presence.changed || len(known) != len(c.watch.seen)
	c.watch.seen = known
}

// saveSeen writes the last times, if there is something new.
func (c *Core) saveSeen(ctx context.Context) error {
	if !c.presence.changed {
		return nil
	}
	if err := c.Store.Put(ctx, seenDocument, c.LastSeen()); err != nil {
		return err
	}
	c.presence.changed, c.presence.written = false, c.now()
	return nil
}

// LastSeen returns when each user was last connected, by ID. Who never was is not in it.
func (c *Core) LastSeen() map[string]time.Time {
	c.watch.Lock()
	defer c.watch.Unlock()
	return maps.Clone(c.watch.seen)
}

// Connected tells how many devices of a user are connected now.
type Connected struct {
	Devices int
	// Relayed is how many of them come through a server in Iran.
	Relayed int
	// List describes each of them.
	List []device.Online
}

// Devices returns the connected devices of each user, by alias, and who is held back for having too many.
func (c *Core) Devices() (connected map[string]Connected, blocked map[string]bool) {
	c.watch.Lock()
	defer c.watch.Unlock()
	blocked = map[string]bool{}
	for alias, until := range c.watch.blocked {
		blocked[alias] = c.now().Before(until)
	}
	return maps.Clone(c.watch.devices), blocked
}

// Opened implements connect.Source: it tells the agent which kind of device has
// opened a personal link, so that the list of connected devices can name it. The
// address is not kept here, and the agent keeps only a salted hash in memory.
func (c *Core) Opened(u model.User, peer, userAgent string) {
	kind := device.Recognise(userAgent)
	from, err := netip.ParseAddrPort(peer)
	if err != nil || kind == (device.Kind{}) {
		return
	}
	select {
	case c.meeting <- struct{}{}:
	default:
		return
	}
	go func() {
		defer func() { <-c.meeting }()
		ctx, cancel := context.WithTimeout(context.Background(), meetTime)
		defer cancel()
		// Without the agent's answer, the device only stays nameless.
		_ = c.agent.Meet(ctx, agent.Meeting{Alias: u.Alias, Address: from.Addr(), Kind: kind})
	}()
}
