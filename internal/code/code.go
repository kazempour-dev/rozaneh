// Package code reads and writes the short texts that join two servers: the
// single-use pairing code of the exit and the reply code of an offline edge.
// Both have a version and a checksum against typing errors, and neither holds a
// long-lived secret.
package code

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
)

// alphabet is Crockford's: no I, L, O or U, which people confuse.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

var encoding = base32.NewEncoding(alphabet).WithPadding(base32.NoPadding)

// Errors that the panel and the scripts explain in words.
var (
	ErrFormat   = errors.New("this is not a complete code")
	ErrVersion  = errors.New("this code comes from another version of Rozaneh")
	ErrChecksum = errors.New("the code has a typing error")
)

const (
	version       = '1'
	pairingPrefix = "RZ-"
	replyPrefix   = "RY-"
	pairingRandom = 9
	pairingLength = 1 + pairingRandom + 2
)

// NewPairing returns a fresh pairing code such as RZ-1K4M-92QX-7T0B.
func NewPairing() string {
	raw := make([]byte, pairingRandom)
	rand.Read(raw)
	text := make([]byte, 0, pairingLength)
	text = append(text, version)
	for _, b := range raw {
		text = append(text, alphabet[b&31])
	}
	return pairingPrefix + group(string(text)+checksum(string(text)))
}

// ParsePairing accepts a code with any spacing and case, and returns its canonical form.
func ParsePairing(input string) (string, error) {
	text, ok := strings.CutPrefix(clean(input), "RZ")
	if !ok || len(text) != pairingLength {
		return "", ErrFormat
	}
	if err := verify(text); err != nil {
		return "", err
	}
	return pairingPrefix + group(text), nil
}

// Reply tells the exit where an offline edge listens and which key it has.
type Reply struct {
	// PairingID names the offline bundle that the edge was installed from.
	PairingID uint32
	Address   netip.AddrPort
	// Key is the Ed25519 public key of the edge.
	Key [32]byte
	// Proof shows that the edge knows the one-time secret of the bundle.
	Proof [8]byte
}

const replyFixed = 4 + 2 + 32 + 8

// String returns the code to paste into the panel.
func (r Reply) String() string {
	raw := binary.BigEndian.AppendUint32(nil, r.PairingID)
	raw = binary.BigEndian.AppendUint16(raw, r.Address.Port())
	raw = append(raw, r.Key[:]...)
	raw = append(raw, r.Proof[:]...)
	raw = append(raw, r.Address.Addr().Unmap().AsSlice()...)
	text := string(version) + encoding.EncodeToString(raw)
	return replyPrefix + group(text+checksum(text))
}

// ParseReply reads a reply code with any spacing and case.
func ParseReply(input string) (Reply, error) {
	text, ok := strings.CutPrefix(clean(input), "RY")
	if !ok || len(text) < 4 {
		return Reply{}, ErrFormat
	}
	if err := verify(text); err != nil {
		return Reply{}, err
	}
	raw, err := encoding.DecodeString(text[1 : len(text)-2])
	if err != nil {
		return Reply{}, ErrFormat
	}
	if len(raw) != replyFixed+4 && len(raw) != replyFixed+16 {
		return Reply{}, ErrFormat
	}
	addr, _ := netip.AddrFromSlice(raw[replyFixed:])
	r := Reply{
		PairingID: binary.BigEndian.Uint32(raw),
		Address:   netip.AddrPortFrom(addr, binary.BigEndian.Uint16(raw[4:])),
		Key:       [32]byte(raw[6:38]),
		Proof:     [8]byte(raw[38:46]),
	}
	if r.Address.Port() == 0 || addr.IsUnspecified() || addr.IsMulticast() {
		return Reply{}, ErrFormat
	}
	return r, nil
}

// clean removes spaces and dashes and repairs letters that look alike.
func clean(input string) string {
	if len(input) > 1024 {
		return ""
	}
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '\t', '\r', '\n', '\u200c', '\u200e', '\u200f':
			return -1
		case 'o', 'O':
			return '0'
		case 'i', 'I', 'l', 'L':
			return '1'
		}
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}, input)
}

func verify(text string) error {
	for _, c := range []byte(text) {
		if strings.IndexByte(alphabet, c) < 0 {
			return ErrFormat
		}
	}
	body, sum := text[:len(text)-2], text[len(text)-2:]
	if checksum(body) != sum {
		return ErrChecksum
	}
	if text[0] != version {
		return ErrVersion
	}
	return nil
}

func checksum(text string) string {
	sum := sha256.Sum256([]byte("rozaneh code\x00" + text))
	return string([]byte{alphabet[sum[0]&31], alphabet[sum[1]&31]})
}

func group(text string) string {
	var b strings.Builder
	for i := 0; i < len(text); i += 4 {
		if i > 0 {
			b.WriteByte('-')
		}
		b.WriteString(text[i:min(i+4, len(text))])
	}
	return b.String()
}
