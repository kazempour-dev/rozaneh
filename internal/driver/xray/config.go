package xray

// The types below mirror the parts of Xray's configuration that Rozaneh uses.
// Field names follow https://xtls.github.io/en/config/.

type config struct {
	Log       logConfig  `json:"log"`
	DNS       *dnsConfig `json:"dns,omitempty"`
	API       apiConfig  `json:"api"`
	Stats     struct{}   `json:"stats"`
	Policy    policy     `json:"policy"`
	Inbounds  []inbound  `json:"inbounds"`
	Outbounds []outbound `json:"outbounds"`
}

type dnsConfig struct {
	Servers []string `json:"servers"`
}

type logConfig struct {
	Access      string `json:"access"`
	Error       string `json:"error"`
	LogLevel    string `json:"logLevel"`
	DNSLog      bool   `json:"dnsLog"`
	MaskAddress string `json:"maskAddress"`
}

type apiConfig struct {
	Tag      string   `json:"tag"`
	Listen   string   `json:"listen"`
	Services []string `json:"services"`
}

type policy struct {
	Levels map[string]level `json:"levels"`
	System systemPolicy     `json:"system"`
}

type systemPolicy struct {
	StatsInboundUplink   bool `json:"statsInboundUplink"`
	StatsInboundDownlink bool `json:"statsInboundDownlink"`
}

type level struct {
	StatsUserUplink   bool `json:"statsUserUplink"`
	StatsUserDownlink bool `json:"statsUserDownlink"`
	StatsUserOnline   bool `json:"statsUserOnline"`
}

type inbound struct {
	Tag            string         `json:"tag"`
	Listen         string         `json:"listen"`
	Port           uint16         `json:"port"`
	Protocol       string         `json:"protocol"`
	Settings       settings       `json:"settings"`
	StreamSettings streamSettings `json:"streamSettings,omitzero"`
}

type settings struct {
	Version    int    `json:"version,omitempty"`
	Users      []user `json:"users"`
	Decryption string `json:"decryption,omitempty"`
	// Network, Method and Password belong to Shadowsocks.
	Network   string     `json:"network,omitempty"`
	Method    string     `json:"method,omitempty"`
	Password  string     `json:"password,omitempty"`
	Fallbacks []fallback `json:"fallbacks,omitempty"`
}

type user struct {
	ID       string `json:"id,omitempty"`
	Flow     string `json:"flow,omitempty"`
	Password string `json:"password,omitempty"`
	Method   string `json:"method,omitempty"`
	Auth     string `json:"auth,omitempty"`
	Email    string `json:"email"`
}

type fallback struct {
	Dest string `json:"dest"`
}

type streamSettings struct {
	Method    string            `json:"method"`
	Security  string            `json:"security,omitempty"`
	Reality   *realitySettings  `json:"realitySettings,omitempty"`
	TLS       *tlsSettings      `json:"tlsSettings,omitempty"`
	XHTTP     *pathSettings     `json:"xhttpSettings,omitempty"`
	WebSocket *pathSettings     `json:"wsSettings,omitempty"`
	Upgrade   *pathSettings     `json:"httpupgradeSettings,omitempty"`
	GRPC      *grpcSettings     `json:"grpcSettings,omitempty"`
	Hysteria  *hysteriaSettings `json:"hysteriaSettings,omitempty"`
	FinalMask *finalMask        `json:"finalmask,omitempty"`
	Socket    *socketSettings   `json:"sockopt,omitempty"`
}

type socketSettings struct {
	TrustedXForwardedFor []string `json:"trustedXForwardedFor"`
}

type realitySettings struct {
	Target      string   `json:"target"`
	ServerNames []string `json:"serverNames"`
	PrivateKey  string   `json:"privateKey"`
	ShortIDs    []string `json:"shortIds"`
}

type tlsSettings struct {
	ALPN         []string      `json:"alpn"`
	MinVersion   string        `json:"minVersion"`
	Certificates []certificate `json:"certificates"`
}

type certificate struct {
	Certificate []string `json:"certificate"`
	Key         []string `json:"key"`
}

type pathSettings struct {
	Path string `json:"path"`
}

type grpcSettings struct {
	ServiceName string `json:"serviceName"`
}

type hysteriaSettings struct {
	Version    int        `json:"version"`
	Masquerade masquerade `json:"masquerade"`
}

type masquerade struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

type finalMask struct {
	UDP []mask `json:"udp"`
}

type mask struct {
	Type     string       `json:"type"`
	Settings maskSettings `json:"settings"`
}

type maskSettings struct {
	Password string `json:"password"`
}

type outbound struct {
	Tag      string `json:"tag"`
	Protocol string `json:"protocol"`
	// TargetStrategy decides whether Xray looks a name up itself before it connects.
	TargetStrategy string         `json:"targetStrategy,omitempty"`
	Settings       directSettings `json:"settings"`
}

type directSettings struct {
	Firewall []firewallRule `json:"firewall"`
}

type firewallRule struct {
	Action   string   `json:"action"`
	Network  string   `json:"network,omitempty"`
	Port     string   `json:"port,omitempty"`
	IP       []string `json:"ip,omitempty"`
	LogLevel string   `json:"logLevel"`
}
