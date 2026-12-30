package score

// Cause is an estimate of why a path fails. It is never a proof.
type Cause string

// The causes that the panel can explain.
const (
	CauseNone        Cause = ""
	CauseUDPBlocked  Cause = "udp-blocked"
	CauseAddress     Cause = "address-blocked"
	CauseReset       Cause = "handshake-reset"
	CauseSlowed      Cause = "slowed"
	CauseNoData      Cause = "no-data"
	CauseNoRoute     Cause = "no-route"
	CauseUnspecified Cause = "unknown"
)

// Evidence is what the probes of all paths to one server have seen.
type Evidence struct {
	// TCPAlive and UDPAlive tell whether any path of this kind moves data.
	TCPAlive, UDPAlive, DNSAlive bool
	// HasUDP and HasDNS tell whether such paths exist.
	HasUDP, HasDNS bool
	// Connects is true when a plain TCP connection to the server opens.
	Connects bool
	// Resets is true when connections open and are then reset.
	Resets bool
	// OtherHosts is true when well-connected hosts abroad can be reached.
	OtherHosts bool
}

// Estimate explains why the path of the given kind is weak or dead.
func Estimate(udp bool, q Quality, e Evidence) Cause {
	if q.Alive {
		if q.Weak {
			return CauseSlowed
		}
		return CauseNone
	}
	switch {
	case !q.Known:
		return CauseUnspecified
	case udp && e.TCPAlive:
		return CauseUDPBlocked
	case !e.TCPAlive && !e.Connects && !e.OtherHosts:
		return CauseNoRoute
	case !e.TCPAlive && !e.Connects:
		return CauseAddress
	case e.Resets:
		return CauseReset
	case e.Connects:
		return CauseNoData
	}
	return CauseUnspecified
}
