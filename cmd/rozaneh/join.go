package main

import (
	"context"
	"encoding/json"
	"flag"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"

	"github.com/kazempour-dev/rozaneh/internal/code"
	"github.com/kazempour-dev/rozaneh/internal/console"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/system"
)

func join(ctx context.Context, args []string) error {
	var file, input, address string
	var port uint
	err := parse("join", args, func(f *flag.FlagSet) {
		f.StringVar(&file, "invitation", "", "file that came with the program")
		f.StringVar(&input, "code", "", "code from the panel; without one, this server waits for a call")
		f.StringVar(&address, "address", "", "public address of this server (default: found automatically)")
		f.UintVar(&port, "port", 0, "port on which the server abroad can call (default: random)")
	})
	if err != nil {
		return err
	}
	if input != "" {
		// A mistyped code must not change anything here.
		if _, err := code.ParsePairing(input); err != nil {
			return err
		}
	}
	var invitation edge.Invitation
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &invitation); err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	m, err := release.ReadManifest(filepath.Dir(program))
	if err != nil {
		return err
	}
	console.Say("installing", "version", m.Version)
	if _, err := system.Prepare(ctx, filepath.Dir(program), system.Edge); err != nil {
		return err
	}
	if err := system.WriteSource(invitation.Source); err != nil {
		return err
	}
	memory, err := edge.OpenMemory(edge.DefaultMemory(system.DataDir))
	if err != nil {
		return err
	}
	if port == 0 || port > 65535 {
		port = uint(system.FreePort(rand.IntN))
	}
	if input == "" {
		return joinOffline(ctx, memory, invitation, address, uint16(port))
	}
	if memory.Belongs(ctx, invitation) {
		if err := startEdge(ctx); err != nil {
			return err
		}
		console.Say("stillJoined")
		return nil
	}
	if err := memory.Join(ctx, invitation, input, uint16(port)); err != nil {
		return err
	}
	if err := startEdge(ctx); err != nil {
		return err
	}
	console.Say("joined")
	return nil
}

func joinOffline(ctx context.Context, memory *edge.Memory, invitation edge.Invitation, own string, port uint16) error {
	var address netip.Addr
	var err error
	if own != "" {
		address, err = netip.ParseAddr(own)
	} else {
		address, err = system.PublicAddress(ctx)
	}
	if err != nil {
		return err
	}
	reply, err := memory.JoinOffline(invitation, address, port)
	if err != nil {
		return err
	}
	if err := startEdge(ctx); err != nil {
		return err
	}
	console.Say("reply")
	console.Code(reply)
	console.Say("replyPort", "port", strconv.Itoa(int(port)))
	return nil
}

func startEdge(ctx context.Context) error {
	if err := system.Own(system.DataDir); err != nil {
		return err
	}
	host := system.Host{Role: system.Edge}
	if err := host.Restart(ctx); err != nil {
		return err
	}
	return host.Healthy(ctx)
}
