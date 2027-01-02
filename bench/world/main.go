// Command world plays the public internet inside the test bench: websites,
// the DNS tree, the API of a CDN, and the CDN itself.
//
// It listens on real ports of the addresses that the bench gives to its
// container, and signs certificates with the bench's own authority.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "app" {
		if err := app(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	dir := flag.String("dir", "/srv/world", "folder for the authority")
	self := flag.String("self", "11.1.0.10", "address of websites, DNS and the API")
	front := flag.String("cdn", "11.1.0.20", "address of the CDN")
	centre := flag.String("telegram", "149.154.167.91", "address of data centre 4 of Telegram")
	flag.Parse()
	ca, err := openAuthority(*dir)
	if err != nil {
		log.Fatal(err)
	}
	d := newRecords(*self, *front)
	failed := make(chan error)
	run := func(f func() error) { go func() { failed <- f() }() }

	run(func() error { return d.serveDNS("udp") })
	run(func() error { return d.serveDNS("tcp") })
	run(func() error { return web(*self+":80", site()).ListenAndServe() })
	secure := web(*self+":443", route(d.api(), new(telegram).handler(), site()))
	secure.TLSConfig = &tls.Config{GetCertificate: ca.forName, NextProtos: []string{"h2", "http/1.1"}}
	run(func() error { return secure.ListenAndServeTLS("", "") })
	for _, address := range []string{"1.1.1.1", "8.8.8.8", "9.9.9.9"} {
		// Well-known hosts that prove an open route abroad.
		run(func() error { return web(address+":443", http.NotFoundHandler()).ListenAndServe() })
	}
	run(func() error { return centres(*centre + ":443") })
	run(func() error { return echo(*self + ":7") })
	for _, port := range []int{443, 2053, 2083, 2087, 2096, 8443} {
		server := web(net.JoinHostPort(*front, strconv.Itoa(port)), d.cdn(ca, port, *front))
		server.TLSConfig = &tls.Config{GetCertificate: ca.forName, NextProtos: []string{"h2", "http/1.1"}}
		run(func() error { return server.ListenAndServeTLS("", "") })
	}
	log.Fatal(<-failed)
}

func web(address string, handler http.Handler) *http.Server {
	return &http.Server{Addr: address, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
}

// site is what test clients visit.
func site() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "hello from outside") })
	mux.HandleFunc("GET /ip", func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		fmt.Fprintln(w, host)
	})
	mux.HandleFunc("GET /bytes/{n}", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.ParseInt(r.PathValue("n"), 10, 64)
		_, _ = io.CopyN(w, zeros{}, n)
	})
	mux.Handle("GET /mirror/", http.StripPrefix("/mirror", http.FileServer(http.Dir("/share/mirror"))))
	return mux
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func route(api, telegram, rest http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Host {
		case "api.cdn.bench":
			api.ServeHTTP(w, r)
		case "telegram.bench":
			telegram.ServeHTTP(w, r)
		default:
			rest.ServeHTTP(w, r)
		}
	})
}

// echo answers UDP packets, to prove that a way carries UDP.
func echo(address string) error {
	conn, err := net.ListenPacket("udp", address)
	if err != nil {
		return err
	}
	buffer := make([]byte, 2048)
	for {
		n, from, err := conn.ReadFrom(buffer)
		if err != nil {
			return err
		}
		_, _ = conn.WriteTo(buffer[:n], from)
	}
}

type authority struct {
	cert  *x509.Certificate
	key   *ecdsa.PrivateKey
	mu    sync.Mutex
	names map[string]*tls.Certificate
}

func openAuthority(dir string) (*authority, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Bench authority"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(1, 0, 0),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	a := &authority{cert: cert, key: key, names: map[string]*tls.Certificate{}}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return a, os.WriteFile(filepath.Join(dir, "ca.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

func (a *authority) forName(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	name := hello.ServerName
	if name == "" {
		name = "site.bench"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.names[name]; c != nil {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(0, 6, 0), KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, a.cert, &key.PublicKey, a.key)
	if err != nil {
		return nil, err
	}
	c := &tls.Certificate{Certificate: [][]byte{der, a.cert.Raw}, PrivateKey: key}
	a.names[name] = c
	return c, nil
}
