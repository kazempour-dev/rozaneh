// Package certs makes self-signed certificates and obtains trusted ones
// through ACME, for domains and for bare addresses.
package certs

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/go-acme/lego/v5/acme"
	"github.com/go-acme/lego/v5/certcrypto"
	"github.com/go-acme/lego/v5/certificate"
	"github.com/go-acme/lego/v5/challenge"
	"github.com/go-acme/lego/v5/challenge/http01"
	"github.com/go-acme/lego/v5/lego"
	acmelog "github.com/go-acme/lego/v5/log"
	"github.com/go-acme/lego/v5/registration"
)

// Pair is a certificate chain with its key, in PEM.
type Pair struct {
	Chain string `json:"chain"`
	Key   string `json:"key"`
	// Trusted certificates come from a public authority.
	Trusted bool `json:"trusted"`
}

// Leaf returns the first certificate of the chain.
func (p Pair) Leaf() (*x509.Certificate, error) {
	block, _ := pem.Decode([]byte(p.Chain))
	if block == nil {
		return nil, errors.New("no certificate")
	}
	return x509.ParseCertificate(block.Bytes)
}

// Fingerprint is the SHA-256 that browsers show for the certificate.
func (p Pair) Fingerprint() string {
	leaf, err := p.Leaf()
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(leaf.Raw)
	return hex.EncodeToString(sum[:])
}

// TLS returns the form that Go's servers and clients use.
func (p Pair) TLS() (tls.Certificate, error) {
	return tls.X509KeyPair([]byte(p.Chain), []byte(p.Key))
}

// Due reports whether two thirds of the lifetime are over.
func (p Pair) Due(now time.Time) bool {
	leaf, err := p.Leaf()
	if err != nil {
		return true
	}
	life := leaf.NotAfter.Sub(leaf.NotBefore)
	return now.After(leaf.NotAfter.Add(-life / 3))
}

const (
	selfSignedLife = 10 * 365 * 24 * time.Hour
	// Some apps refuse server certificates that are valid for longer.
	leafLife = 820 * 24 * time.Hour
)

// SelfSigned makes a certificate for names and addresses.
func SelfSigned(hosts ...string) (Pair, error) {
	return issue(nil, nil, selfSignedLife, hosts...)
}

// NewIdentity makes a self-signed certificate with an Ed25519 key. Its public
// key is short enough for a code that people copy.
func NewIdentity(name string) (Pair, error) {
	_, pair, err := NewNamedIdentity(func([32]byte) string { return name })
	return pair, err
}

// NewNamedIdentity derives the name in the certificate from its key.
func NewNamedIdentity(name func(key [32]byte) string) ([32]byte, Pair, error) {
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return [32]byte{}, Pair{}, err
	}
	template := identityTemplate(name([32]byte(public)))
	pair, err := sign(template, template, public, key, key)
	return [32]byte(public), pair, err
}

func identityTemplate(name string) *x509.Certificate {
	return &x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(selfSignedLife),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, BasicConstraintsValid: true, IsCA: true,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
}

// Anchor trusts one Ed25519 key under one name, and nothing else. The ordinary
// verification of TLS then accepts exactly the owner of this key.
func Anchor(name string, key ed25519.PublicKey) (*x509.CertPool, error) {
	_, throwaway, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	// Without the DNS name, the anchor differs from the certificate that it vouches for.
	template := identityTemplate(name)
	template.DNSNames = nil
	der, err := x509.CreateCertificate(rand.Reader, template, template, key, throwaway)
	if err != nil {
		return nil, err
	}
	anchor, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(anchor)
	return pool, nil
}

// Pool trusts exactly the certificates in the PEM text.
func Pool(pem string) *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(pem))
	return pool
}

// Authority is a small private CA, for services whose apps expect one.
type Authority struct {
	Pair
}

// NewAuthority makes a CA with a neutral name.
func NewAuthority(name string) (Authority, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Authority{}, err
	}
	template := x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(selfSignedLife),
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign, BasicConstraintsValid: true, IsCA: true, MaxPathLenZero: true,
	}
	pair, err := sign(&template, &template, key.Public(), key, key)
	return Authority{pair}, err
}

// Issue makes a server certificate that the authority has signed.
func (a Authority) Issue(host string) (Pair, error) {
	parent, err := a.Leaf()
	if err != nil {
		return Pair{}, err
	}
	pair, err := a.TLS()
	if err != nil {
		return Pair{}, err
	}
	return issue(parent, pair.PrivateKey, leafLife, host)
}

func issue(parent *x509.Certificate, parentKey crypto.PrivateKey, life time.Duration, hosts ...string) (Pair, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Pair{}, err
	}
	template := x509.Certificate{
		SerialNumber: serial(), Subject: pkix.Name{CommonName: hosts[0]},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(life),
		KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if parent == nil {
		template.ExtKeyUsage = append(template.ExtKeyUsage, x509.ExtKeyUsageClientAuth)
		parent, parentKey = &template, key
	}
	for _, host := range hosts {
		if ip := net.ParseIP(host); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, host)
		}
	}
	return sign(&template, parent, key.Public(), key, parentKey)
}

func sign(template, parent *x509.Certificate, public crypto.PublicKey, key, parentKey crypto.PrivateKey) (Pair, error) {
	der, err := x509.CreateCertificate(rand.Reader, template, parent, public, parentKey)
	if err != nil {
		return Pair{}, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return Pair{}, err
	}
	return Pair{
		Chain: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		Key:   string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})),
	}, nil
}

func serial() *big.Int {
	n, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		panic(err)
	}
	return n.Add(n, big.NewInt(1))
}

// ACME says where trusted certificates come from.
type ACME struct {
	// Directory is empty for Let's Encrypt.
	Directory string `json:"directory"`
	// CA is the PEM of a private authority's root, for tests and company networks.
	CA string `json:"ca"`
}

const letsEncrypt = "https://acme-v02.api.letsencrypt.org/directory"

type acmeUser struct {
	key     crypto.Signer
	account *acme.ExtendedAccount
}

func (u *acmeUser) GetEmail() string                       { return "" }
func (u *acmeUser) GetRegistration() *acme.ExtendedAccount { return u.account }
func (u *acmeUser) GetPrivateKey() crypto.Signer           { return u.key }

// Obtain asks for a trusted certificate. The key of an earlier certificate is
// used again, so that pins of clients stay valid. With a DNS provider the proof
// goes through DNS; without one it goes through port 80.
func (a ACME) Obtain(ctx context.Context, host string, old Pair, dns challenge.Provider) (Pair, error) {
	accountKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Pair{}, err
	}
	// The errors say what matters, and the library would write into the terminal of the installer.
	acmelog.SetDefault(slog.New(slog.DiscardHandler))
	who := &acmeUser{key: accountKey}
	config := lego.NewConfig(who)
	config.CADirURL = letsEncrypt
	config.UserAgent = "acme-client"
	if a.Directory != "" {
		config.CADirURL = a.Directory
	}
	if a.CA != "" {
		pool := x509.NewCertPool()
		pool.AppendCertsFromPEM([]byte(a.CA))
		config.HTTPClient = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	}
	client, err := lego.NewClient(config)
	if err != nil {
		return Pair{}, err
	}
	if dns != nil {
		err = client.Challenge.SetDNS01Provider(dns)
	} else {
		err = client.Challenge.SetHTTP01Provider(http01.NewProviderServer("", "80"))
	}
	if err != nil {
		return Pair{}, err
	}
	if who.account, err = client.Registration.Register(ctx, registration.RegisterOptions{TermsOfServiceAgreed: true}); err != nil {
		return Pair{}, err
	}
	request := certificate.ObtainRequest{Domains: []string{host}, Bundle: true, KeyType: certcrypto.EC256}
	if net.ParseIP(host) != nil {
		// Public authorities certify addresses for a few days only.
		request.Profile = "shortlived"
	}
	if block, _ := pem.Decode([]byte(old.Key)); block != nil {
		if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
			request.PrivateKey, _ = key.(crypto.Signer)
		}
	}
	result, err := client.Certificate.Obtain(ctx, request)
	if err != nil {
		return Pair{}, err
	}
	key, err := certcrypto.ParsePEMPrivateKey(result.PrivateKey)
	if err != nil {
		return Pair{}, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return Pair{}, err
	}
	return Pair{
		Chain:   strings.TrimSpace(string(result.Certificate)) + "\n",
		Key:     string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		Trusted: true,
	}, nil
}
