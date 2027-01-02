package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/mtproto/mtprototest"
)

// centres serves the data centres of Telegram at one address.
func centres(address string) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	for {
		conn, err := listener.Accept()
		if err != nil {
			return err
		}
		go func() { _ = mtprototest.ServeCentre(conn) }()
	}
}

// app plays the Telegram app behind a proxy link: it sends some bytes and
// expects them back. With "hold" it repeats this until the connection breaks.
func app(args []string) error {
	const want = 4
	if len(args) != 2 {
		return errors.New("world app LINK BYTES|hold")
	}
	link, err := mtprototest.ParseLink(args[0])
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := link.Dial(ctx, want)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	centre := make([]byte, 2)
	if _, err := io.ReadFull(conn, centre); err != nil {
		return err
	}
	if centre[0] != want || centre[1] != 0 {
		return fmt.Errorf("the proxy asked for centre %v", centre)
	}
	if args[1] == "hold" {
		for {
			if err := exchange(conn, 100); err != nil {
				return err
			}
			time.Sleep(time.Second)
		}
	}
	size, err := strconv.Atoi(args[1])
	if err != nil {
		return err
	}
	return exchange(conn, size)
}

func exchange(conn net.Conn, size int) error {
	_ = conn.SetDeadline(time.Now().Add(60 * time.Second))
	sent, got := make([]byte, size), make([]byte, size)
	rand.Read(sent)
	failed := make(chan error, 1)
	go func() { _, err := conn.Write(sent); failed <- err }()
	if _, err := io.ReadFull(conn, got); err != nil {
		return err
	}
	if !bytes.Equal(sent, got) {
		return errors.New("something else came back")
	}
	return <-failed
}
