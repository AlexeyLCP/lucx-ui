// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestTrustTunnelValidate(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	if err := cfg.Validate(); err == nil {
		t.Fatal("empty hostname must fail")
	}
	cfg.Hostname = "vpn.example.com"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	cfg.Listen = "no-port"
	if err := cfg.Validate(); err == nil {
		t.Fatal("bad listen must fail")
	}
	cfg = DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.UpstreamProtocol = "http4"
	if err := cfg.Validate(); err == nil {
		t.Fatal("bad upstream protocol must fail")
	}
	cfg = DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.ListenPreset = "turbo"
	if err := cfg.Validate(); err == nil {
		t.Fatal("bad listen preset must fail")
	}
}

func TestTrustTunnelRenderVpnToml(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.Listen = "0.0.0.0:8443"

	got := cfg.RenderVpnToml("/w/creds.toml", "/w/rules.toml", "", "")
	for _, want := range []string{
		`listen_address = "0.0.0.0:8443"`,
		`credentials_file = "/w/creds.toml"`,
		`rules_file = "/w/rules.toml"`,
		"[listen_protocols.http2]",
		"upload_buffer_size = 524288",
		"initial_stream_window_size = 4194304",
		"initial_connection_window_size = 67108864",
		"[forward_protocol]",
		"direct = {}",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("vpn.toml missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "socks5") || strings.Contains(got, "[metrics]") {
		t.Fatal("direct config must not carry socks5/metrics")
	}
	if strings.Contains(got, "[listen_protocols.quic]") {
		t.Fatal("http2 must not listen UDP")
	}
	cfg.UpstreamProtocol = "http3"
	if quic := cfg.RenderVpnToml("/w/creds.toml", "/w/rules.toml", "", ""); !strings.Contains(quic, "[listen_protocols.quic]") || !strings.Contains(quic, "[listen_protocols.http2]") {
		t.Fatalf("http3 must listen TCP and QUIC:\n%s", quic)
	}
	cfg.UpstreamProtocol = "http2"

	cfg.ListenPreset = "stock"
	got = cfg.Merge().RenderVpnToml("/w/creds.toml", "/w/rules.toml", "", "")
	for _, want := range []string{
		"upload_buffer_size = 32768",
		"initial_stream_window_size = 131072",
		"initial_connection_window_size = 8388608",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("stock vpn.toml missing %q:\n%s", want, got)
		}
	}

	got = cfg.RenderVpnToml("/w/creds.toml", "/w/rules.toml", "127.0.0.1:12345", "127.0.0.1:1987")
	if !strings.Contains(got, "[forward_protocol.socks5]") || !strings.Contains(got, `address = "127.0.0.1:12345"`) {
		t.Fatalf("routed config missing socks5 block:\n%s", got)
	}
	if !strings.Contains(got, "[metrics]") || !strings.Contains(got, `address = "127.0.0.1:1987"`) {
		t.Fatalf("metrics block missing:\n%s", got)
	}
}

func TestTrustTunnelRenderHostsAndCredentials(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	hosts := cfg.RenderHostsToml("/root/cert/d/fullchain.pem", "/root/cert/d/privkey.pem")
	for _, want := range []string{"[[main_hosts]]", `hostname = "vpn.example.com"`, `cert_chain_path = "/root/cert/d/fullchain.pem"`, `private_key_path = "/root/cert/d/privkey.pem"`} {
		if !strings.Contains(hosts, want) {
			t.Fatalf("hosts.toml missing %q:\n%s", want, hosts)
		}
	}
	creds := RenderTrustTunnelCredentials([]AuthPair{{User: "tu1", Pass: "p1"}, {User: " ", Pass: "x"}})
	if strings.Count(creds, "[[client]]") != 1 {
		t.Fatalf("blank user must be skipped:\n%s", creds)
	}
	if !strings.Contains(creds, `username = "tu1"`) || !strings.Contains(creds, `password = "p1"`) {
		t.Fatalf("credentials wrong:\n%s", creds)
	}
}

// writeTestCert generates a self-signed cert+key for the given DNS SANs into
// dir and returns their paths.
func writeTestCert(t *testing.T, dir string, notAfter time.Time, dnsNames ...string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsNames[0]},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     dnsNames,
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "fullchain.pem")
	keyPath := filepath.Join(dir, "privkey.pem")
	certOut, _ := os.Create(certPath)
	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		t.Fatal(err)
	}
	certOut.Close()
	keyDer, _ := x509.MarshalECPrivateKey(key)
	keyOut, _ := os.Create(keyPath)
	if err := pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDer}); err != nil {
		t.Fatal(err)
	}
	keyOut.Close()
	return certPath, keyPath
}

func writeFutureCert(t *testing.T, dir, dns string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: dns},
		NotBefore:    time.Now().Add(24 * time.Hour),
		NotAfter:     time.Now().Add(48 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{dns},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(dir, "future.pem")
	keyPath := filepath.Join(dir, "future-key.pem")
	certOut, _ := os.Create(certPath)
	if err := pem.Encode(certOut, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		t.Fatal(err)
	}
	certOut.Close()
	keyDer, _ := x509.MarshalECPrivateKey(key)
	keyOut, _ := os.Create(keyPath)
	if err := pem.Encode(keyOut, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDer}); err != nil {
		t.Fatal(err)
	}
	keyOut.Close()
	return certPath, keyPath
}

func TestValidateCertFiles(t *testing.T) {
	dir := t.TempDir()
	certPath, keyPath := writeTestCert(t, dir, time.Now().Add(24*time.Hour), "vpn.example.com")

	if err := ValidateCertFiles(certPath, keyPath, "vpn.example.com"); err != nil {
		t.Fatalf("valid cert rejected: %v", err)
	}
	if err := ValidateCertFiles(certPath, keyPath, "other.example.com"); err == nil {
		t.Fatal("cert must not cover a foreign domain")
	}
	if err := ValidateCertFiles("", keyPath, "vpn.example.com"); err == nil {
		t.Fatal("missing cert path must fail")
	}
	if err := ValidateCertFiles(filepath.Join(dir, "nope.pem"), keyPath, "vpn.example.com"); err == nil {
		t.Fatal("unreadable cert must fail")
	}

	expired, expiredKey := writeTestCert(t, dir, time.Now().Add(-time.Hour), "vpn.example.com")
	if err := ValidateCertFiles(expired, expiredKey, "vpn.example.com"); err == nil {
		t.Fatal("expired cert must fail")
	}

	futC, futK := writeFutureCert(t, t.TempDir(), "vpn.example.com")
	if err := ValidateCertFiles(futC, futK, "vpn.example.com"); err == nil {
		t.Fatal("not-yet-valid cert must fail")
	}
}

func TestCertFileHash(t *testing.T) {
	dir := t.TempDir()
	certPath, _ := writeTestCert(t, dir, time.Now().Add(time.Hour), "a.example.com")
	h1 := CertFileHash(certPath)
	if len(h1) != 64 {
		t.Fatalf("hash = %q", h1)
	}
	if CertFileHash(filepath.Join(dir, "missing")) != "" {
		t.Fatal("missing file must yield empty hash")
	}
}

func TestTrustTunnelClientURI_Throne(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "bgt3.intozwift.online"
	got := cfg.ClientURI("bgt3.intozwift.online:8443",
		AuthPair{User: "tr32ec152d1d", Pass: "s3F6-zCMYjCNgw3VAj8wTA36K1g"},
		"I_am_PC")
	want := "tt://tr32ec152d1d:s3F6-zCMYjCNgw3VAj8wTA36K1g@bgt3.intozwift.online:8443?security=tls&sni=bgt3.intozwift.online&alpn=h2#I_am_PC"
	if got != want {
		t.Fatalf("ClientURI =\n%s\nwant\n%s", got, want)
	}
	cfg.UpstreamProtocol = "http3"
	got = cfg.ClientURI("bgt3.intozwift.online:8443",
		AuthPair{User: "tr32ec152d1d", Pass: "s3F6-zCMYjCNgw3VAj8wTA36K1g"}, "")
	if !strings.Contains(got, "alpn=h3") || strings.Contains(got, "alpn=h2") {
		t.Fatalf("http3 must emit alpn=h3, got %s", got)
	}
	if cfg.ClientURI("", AuthPair{User: "u", Pass: "p"}, "") != "" {
		t.Fatal("empty address must yield empty URI")
	}
	cfg.ClientRandomPrefix = "deadbeef/ffffffff"
	got = cfg.ClientURI("bgt3.intozwift.online:8443",
		AuthPair{User: "tr32ec152d1d", Pass: "s3F6-zCMYjCNgw3VAj8wTA36K1g"}, "")
	if !strings.Contains(got, "client_random_prefix=deadbeef/ffffffff") {
		t.Fatalf("prefix must be in Throne URI with raw /, got %s", got)
	}
	if strings.Contains(got, "%2F") {
		t.Fatalf("prefix must not URL-encode / (NekoBox+), got %s", got)
	}
}

func TestTrustTunnelClientDeepLink(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.ClientDNS = "1.1.1.1, tls://8.8.8.8"
	link := cfg.ClientDeepLink("vpn.example.com:8443", AuthPair{User: "tu1", Pass: "p1"}, "my-vpn")
	if !strings.HasPrefix(link, "tt://?") {
		t.Fatalf("link prefix: %s", link)
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(link, "tt://?"))
	if err != nil {
		t.Fatalf("base64url decode: %v", err)
	}
	// Parse TLVs back.
	tlvs := map[byte][][]byte{}
	i := 0
	for i < len(payload) {
		tag := payload[i]
		i++
		// varint length (test values are small — 1-byte varints)
		l := int(payload[i])
		i++
		tlvs[tag] = append(tlvs[tag], payload[i:i+l])
		i += l
	}
	if string(tlvs[0x00][0]) != string([]byte{0x01}) {
		t.Fatalf("version tag = %v", tlvs[0x00])
	}
	if string(tlvs[0x01][0]) != "vpn.example.com" {
		t.Fatalf("hostname = %q", tlvs[0x01][0])
	}
	if string(tlvs[0x02][0]) != "vpn.example.com:8443" {
		t.Fatalf("address = %q", tlvs[0x02][0])
	}
	if string(tlvs[0x05][0]) != "tu1" || string(tlvs[0x06][0]) != "p1" {
		t.Fatal("credentials wrong")
	}
	if string(tlvs[0x0C][0]) != "my-vpn" {
		t.Fatalf("name = %q", tlvs[0x0C][0])
	}
	if _, ok := tlvs[0x04]; ok {
		t.Fatal("has_ipv6=true (default) must be omitted")
	}
	if got := tlvs[0x09]; len(got) != 1 || len(got[0]) != 1 || got[0][0] != 1 {
		t.Fatalf("http2 must set upstream_protocol=1, got %v", tlvs[0x09])
	}
	dnsVal := tlvs[0x0D][0]
	// [len][elem][len][elem]
	if int(dnsVal[0]) != 7 || string(dnsVal[1:8]) != "1.1.1.1" {
		t.Fatalf("dns list first elem wrong: %v", dnsVal)
	}

	if cfg.ClientDeepLink("", AuthPair{User: "u", Pass: "p"}, "") != "" {
		t.Fatal("empty address must yield empty link")
	}
}

func TestTrustTunnelShareLines(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	pair := AuthPair{User: "u", Pass: "p"}
	lines := cfg.ShareLines("vpn.example.com:443", pair, "r")
	if len(lines) != 1 {
		t.Fatalf("http2 lines = %d, want single TLV link: %q", len(lines), lines)
	}
	if !strings.HasPrefix(lines[0], "tt://?") {
		t.Fatalf("http2 must emit the spec TLV deep link: %s", lines[0])
	}
	for _, line := range lines {
		if strings.Contains(line, "alpn=h3") {
			t.Fatalf("http2 must not advertise quic: %s", line)
		}
	}
	cfg.UpstreamProtocol = "http3"
	lines = cfg.ShareLines("vpn.example.com:443", pair, "r")
	if len(lines) != 2 {
		t.Fatalf("http3 lines = %d, want https+quic TLV links: %q", len(lines), lines)
	}
	var h2, h3 int
	for _, line := range lines {
		payload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(line, "tt://?"))
		if err != nil {
			t.Fatalf("links must be TLV deep links: %v (%s)", err, line)
		}
		proto, err := tlvcUpstreamProto(payload)
		if err != nil {
			t.Fatalf("upstream_protocol TLV: %v (%s)", err, line)
		}
		switch proto {
		case ttProtoHTTP2:
			h2++
		case ttProtoHTTP3:
			h3++
		}
	}
	if h2 != 1 || h3 != 1 {
		t.Fatalf("http3 must advertise one https and one quic TLV, h2=%d h3=%d", h2, h3)
	}
	// The two profiles must be distinguishable in the client: remarks carry
	// the " TCP" / " QUIC" suffixes (tester /// fragile, 17.11.2026).
	var sawTcp, sawQuic bool
	for _, line := range lines {
		payload, _ := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(line, "tt://?"))
		remark, err := tlvcRemark(payload)
		if err != nil {
			t.Fatalf("remark TLV: %v (%s)", err, line)
		}
		switch remark {
		case "r TCP":
			sawTcp = true
		case "r QUIC":
			sawQuic = true
		default:
			t.Fatalf("http3 share remark must be suffixed, got %q", remark)
		}
	}
	if !sawTcp || !sawQuic {
		t.Fatalf("http3 share must label both profiles, sawTcp=%v sawQuic=%v", sawTcp, sawQuic)
	}
	// The flag turns the extra TCP profile off; the lone QUIC line keeps the
	// suffixed remark.
	off := false
	cfg.ShareTcpWithQuic = &off
	lines = cfg.ShareLines("vpn.example.com:443", pair, "r")
	if len(lines) != 1 {
		t.Fatalf("http3 with TCP shares off lines = %d, want one quic TLV: %q", len(lines), lines)
	}
	payload, _ := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(lines[0], "tt://?"))
	if proto, _ := tlvcUpstreamProto(payload); proto != ttProtoHTTP3 {
		t.Fatalf("lone profile must be quic, got %d", proto)
	}
	if remark, _ := tlvcRemark(payload); remark != "r QUIC" {
		t.Fatalf("lone quic line remark = %q, want \"r QUIC\"", remark)
	}
	// A single-profile share (plain http2) must not grow a suffix.
	cfg.UpstreamProtocol = "http2"
	cfg.ShareTcpWithQuic = nil
	lines = cfg.ShareLines("vpn.example.com:443", pair, "r")
	payload, _ = base64.RawURLEncoding.DecodeString(strings.TrimPrefix(lines[0], "tt://?"))
	if remark, _ := tlvcRemark(payload); remark != "r" {
		t.Fatalf("http2 share remark = %q, want the bare operator remark", remark)
	}
}

// tlvcRemark walks the TLV stream and returns tag 0x0C's value.
func tlvcRemark(payload []byte) (string, error) {
	i := 0
	for i < len(payload) {
		tag, n := tlsVarintDecode(payload[i:])
		if n == 0 {
			return "", io.ErrUnexpectedEOF
		}
		i += n
		l, n := tlsVarintDecode(payload[i:])
		if n == 0 {
			return "", io.ErrUnexpectedEOF
		}
		i += n
		if int(l) > len(payload)-i {
			return "", io.ErrUnexpectedEOF
		}
		if tag == 0x0C {
			return string(payload[i : i+int(l)]), nil
		}
		i += int(l)
	}
	return "", io.ErrUnexpectedEOF
}

// tlvcUpstreamProto walks the TLV stream and returns tag 0x09's varint value.
func tlvcUpstreamProto(payload []byte) (int, error) {
	i := 0
	for i < len(payload) {
		tag, n := tlsVarintDecode(payload[i:])
		if n == 0 {
			return 0, io.ErrUnexpectedEOF
		}
		i += n
		l, n := tlsVarintDecode(payload[i:])
		if n == 0 {
			return 0, io.ErrUnexpectedEOF
		}
		i += n
		if int(l) > len(payload)-i {
			return 0, io.ErrUnexpectedEOF
		}
		if tag == 0x09 {
			v, _ := tlsVarintDecode(payload[i:])
			return int(v), nil
		}
		i += int(l)
	}
	return 0, io.ErrUnexpectedEOF
}

func tlsVarintDecode(b []byte) (uint64, int) {
	if len(b) == 0 {
		return 0, 0
	}
	switch prefix := b[0] >> 6; prefix {
	case 0:
		return uint64(b[0] & 0x3f), 1
	case 1:
		if len(b) < 2 {
			return 0, 0
		}
		return uint64(b[0]&0x3f)<<8 | uint64(b[1]), 2
	case 2:
		if len(b) < 4 {
			return 0, 0
		}
		return uint64(b[0]&0x3f)<<24 | uint64(b[1])<<16 | uint64(b[2])<<8 | uint64(b[3]), 4
	default:
		if len(b) < 8 {
			return 0, 0
		}
		v := binary.BigEndian.Uint64(b[:8])
		return v & 0x3fffffffffffffff, 8
	}
}

func TestPreserveOmittedClients(t *testing.T) {
	old := `{"password":"p","clients":[{"email":"a@b","enable":true}]}`
	stripped := `{"password":"q","sni":"x"}`
	got := PreserveOmittedClients(old, stripped)
	if !strings.Contains(got, `"email": "a@b"`) && !strings.Contains(got, `"email":"a@b"`) {
		t.Fatalf("omitted clients must be restored: %s", got)
	}
	explicit := `{"clients":[]}`
	if got := PreserveOmittedClients(old, explicit); strings.Contains(got, "a@b") {
		t.Fatalf("explicit empty clients must stay empty: %s", got)
	}
}

func TestParseTrustTunnelMetrics(t *testing.T) {
	body := `# HELP client_sessions Number of active client sessions
# TYPE client_sessions gauge
client_sessions{protocol_type="http2"} 5
# HELP inbound_traffic_bytes Total number of bytes uploaded by clients
# TYPE inbound_traffic_bytes counter
inbound_traffic_bytes{protocol_type="http1"} 1000
inbound_traffic_bytes{protocol_type="http2"} 2345
# HELP outbound_traffic_bytes Total number of bytes downloaded by clients
# TYPE outbound_traffic_bytes counter
outbound_traffic_bytes{protocol_type="http2"} 7654321
outbound_tcp_sockets 12
`
	up, down, sessions, ok := parseTrustTunnelMetrics(body)
	if !ok {
		t.Fatal("parse must succeed")
	}
	// inbound_traffic_bytes is what clients download (see the parser).
	if up != 7654321 {
		t.Fatalf("up = %d", up)
	}
	if down != 3345 {
		t.Fatalf("down = %d", down)
	}
	if sessions != 5 {
		t.Fatalf("sessions = %d", sessions)
	}
	if _, _, _, ok := parseTrustTunnelMetrics("# only comments\n"); ok {
		t.Fatal("no counters must yield ok=false")
	}
}

func TestGenerateClientRandomPrefix(t *testing.T) {
	p := GenerateClientRandomPrefix()
	if !ValidClientRandomPrefix(p) {
		t.Fatalf("generated %q invalid", p)
	}
	if !strings.Contains(p, "/") {
		t.Fatalf("want prefix/mask, got %q", p)
	}
	if ValidClientRandomPrefix("") || ValidClientRandomPrefix("zz") || ValidClientRandomPrefix("ab/gg") {
		t.Fatal("invalid prefixes must fail")
	}
}

func TestRenderTrustTunnelRules(t *testing.T) {
	if RenderTrustTunnelRules("", "") != "" {
		t.Fatal("empty prefix → empty rules")
	}
	got := RenderTrustTunnelRules("aabbccdd/ffffffff", "")
	for _, want := range []string{"[[rule]]", `client_random_prefix = "aabbccdd/ffffffff"`, `action = "allow"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("rules missing %q:\n%s", want, got)
		}
	}
	got = RenderTrustTunnelRules("", "0011223344556677")
	for _, want := range []string{"[[rule]]", `client_random_auth_key = "0011223344556677"`, `action = "allow"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("auth-key rules missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "client_random_prefix") {
		t.Fatalf("auth-key rule must not carry a prefix:\n%s", got)
	}
	if RenderTrustTunnelRules("", "zz") != "" {
		t.Fatal("non-hex auth key must render no rule")
	}
}

func TestTrustTunnelAuthKeyValidate(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.ClientRandomAuthKey = "00112233"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("auth key alone must validate: %v", err)
	}
	cfg.ClientRandomPrefix = "deadbeef/ffffffff"
	if err := cfg.Validate(); err == nil {
		t.Fatal("prefix + auth key must fail validation")
	}
	cfg.ClientRandomAuthKey = "abc"
	if err := cfg.Validate(); err == nil {
		t.Fatal("odd-length auth key must fail validation")
	}
}

// The save path auto-fills an empty prefix; with an auth key set the auto-fill
// must stay off, or an auth-key-only save generates the prefix its own Validate
// refuses (tester report, 417: "set either ... not both" with an empty field).
func TestEnsureClientRandomPrefixSkipsAuthKey(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.ClientRandomAuthKey = "00112233"
	cfg.EnsureClientRandomPrefix()
	if cfg.ClientRandomPrefix != "" {
		t.Fatalf("prefix auto-generated alongside an auth key: %q", cfg.ClientRandomPrefix)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("auth-key-only config must validate after normalize: %v", err)
	}

	cfg = DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.EnsureClientRandomPrefix()
	if cfg.ClientRandomPrefix == "" {
		t.Fatal("a prefix-less config without an auth key must still get one generated")
	}
}

func TestClientDeepLinkIncludesRandomPrefix(t *testing.T) {
	cfg := DefaultTrustTunnelConfig()
	cfg.Hostname = "vpn.example.com"
	cfg.ClientRandomPrefix = "deadbeef/ffffffff"
	link := cfg.ClientDeepLink("vpn.example.com:443", AuthPair{User: "u", Pass: "p"}, "")
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(link, "tt://?"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	i := 0
	for i < len(payload) {
		tag := payload[i]
		i++
		l := int(payload[i])
		i++
		val := payload[i : i+l]
		i += l
		if tag == 0x0B {
			found = true
			if string(val) != "deadbeef/ffffffff" {
				t.Fatalf("0x0B = %q", val)
			}
		}
	}
	if !found {
		t.Fatal("TLV 0x0B missing")
	}
}

func TestOrphanKeyFromFilename(t *testing.T) {
	cases := map[string]string{
		"trusttunnel-3.toml":             "trusttunnel-3",
		"trusttunnel-3-hosts.toml":       "trusttunnel-3",
		"trusttunnel-3-credentials.toml": "trusttunnel-3",
		"trusttunnel-3-rules.toml":       "trusttunnel-3",
		"trusttunnel-3-data":             "trusttunnel-3",
		"mieru-12.json":                  "mieru-12",
		"naive.caddyfile":                "",
		"trusttunnel.toml":               "",
	}
	for name, want := range cases {
		prefix := "trusttunnel-"
		if strings.HasPrefix(name, "mieru-") {
			prefix = "mieru-"
		}
		if got := orphanKeyFromFilename(prefix, name); got != want {
			t.Errorf("%s: got %q want %q", name, got, want)
		}
	}
}

func TestTrustTunnelSoleClient(t *testing.T) {
	if got := TrustTunnelSoleClient(nil); got != "" {
		t.Fatalf("nil = %q", got)
	}
	if got := TrustTunnelSoleClient([]string{" ", ""}); got != "" {
		t.Fatalf("blank = %q", got)
	}
	if got := TrustTunnelSoleClient([]string{"a@b"}); got != "a@b" {
		t.Fatalf("one = %q", got)
	}
	if got := TrustTunnelSoleClient([]string{"a@b", "c@d"}); got != "" {
		t.Fatalf("two = %q", got)
	}
}

func TestTrustTunnelInstanceFromInbound(t *testing.T) {
	dir := t.TempDir()
	old := tunnelDir
	tunnelDir = func() string { return dir }
	t.Cleanup(func() { tunnelDir = old })

	certPath, keyPath := writeTestCert(t, dir, time.Now().Add(time.Hour), "vpn.example.com")
	secret := []byte("panel-secret")
	settings := `{"hostname":"vpn.example.com","listen":"0.0.0.0:8443","ipv6":true,"upstreamProtocol":"http2","certFile":"` +
		strings.ReplaceAll(certPath, `\`, `\\`) + `","keyFile":"` + strings.ReplaceAll(keyPath, `\`, `\\`) +
		`","clients":[{"email":"u@m","enable":true}]}`
	ib := &model.Inbound{Id: 5, Enable: true, Protocol: model.TrustTunnel, Settings: settings}

	inst, ok := TrustTunnelInstanceFromInbound(ib, secret, "", "")
	if !ok || !inst.Enabled {
		t.Fatalf("valid inbound must be enabled: ok=%v enabled=%v", ok, inst.Enabled)
	}
	if inst.Key != "trusttunnel-5" {
		t.Fatalf("key = %s", inst.Key)
	}
	if len(inst.ExtraFiles) != 3 {
		t.Fatalf("extra files = %d", len(inst.ExtraFiles))
	}
	if !strings.Contains(inst.ConfigText, "listen_address") {
		t.Fatal("vpn.toml missing")
	}
	if inst.ProbePort != 8443 {
		t.Fatalf("probe port = %d", inst.ProbePort)
	}

	// No clients → down.
	ibNoClients := &model.Inbound{Id: 6, Enable: true, Protocol: model.TrustTunnel, Settings: `{"hostname":"vpn.example.com","certFile":"` + strings.ReplaceAll(certPath, `\`, `\\`) + `","keyFile":"` + strings.ReplaceAll(keyPath, `\`, `\\`) + `"}`}
	inst, _ = TrustTunnelInstanceFromInbound(ibNoClients, secret, "", "")
	if inst.Enabled {
		t.Fatal("clientless inbound must be down")
	}

	// Foreign hostname vs cert SAN → down.
	ibBadHost := &model.Inbound{Id: 7, Enable: true, Protocol: model.TrustTunnel, Settings: `{"hostname":"other.example.com","certFile":"` + strings.ReplaceAll(certPath, `\`, `\\`) + `","keyFile":"` + strings.ReplaceAll(keyPath, `\`, `\\`) + `","clients":[{"email":"u@m","enable":true}]}`}
	inst, _ = TrustTunnelInstanceFromInbound(ibBadHost, secret, "", "")
	if inst.Enabled {
		t.Fatal("SAN mismatch must keep the instance down")
	}
}
