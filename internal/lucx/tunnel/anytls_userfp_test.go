package tunnel

import (
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// User-set changes must move the fingerprint: live overlay builds never
// re-read the users file in-process (stand test 28.11.2026 — a client
// disabled minutes earlier still authenticated with its dropped password and
// no reload lines were logged), so adding/removing/disabling a client has to
// restart the sidecar to actually enforce the new user table.
func TestAnytlsUserSetRidesFingerprint(t *testing.T) {
	dir := t.TempDir()
	cert, key := writeTestCert(t, dir, time.Now().Add(24*time.Hour), "vpn.example.com")
	mk := func(clients string) *model.Inbound {
		return &model.Inbound{
			Id: 12, Protocol: model.Anytls, Enable: true, Remark: "anytls-home",
			Settings: `{"port": 9443, "password": "shared", "sni": "vpn.example.com","clients":` + clients + `}`,
		}
	}
	secret := []byte("master-secret")

	one, ok := AnytlsInstanceFromInbound(mk(`[{"email":"a@x","enable":true}]`), secret, cert, key)
	if !ok {
		t.Fatal("one: expected ok")
	}
	two, ok := AnytlsInstanceFromInbound(mk(`[{"email":"a@x","enable":true},{"email":"b@x","enable":true}]`), secret, cert, key)
	if !ok {
		t.Fatal("two: expected ok")
	}
	same, ok := AnytlsInstanceFromInbound(mk(`[{"email":"a@x","enable":true}]`), secret, cert, key)
	if !ok || same.Fingerprint() != one.Fingerprint() {
		t.Fatal("identical user set must keep the fingerprint stable across reconcile ticks")
	}
	if !AnytlsSupportsUsers() {
		// Old overlay binary: no users file at all, fingerprints stay equal.
		if one.Fingerprint() != two.Fingerprint() {
			t.Fatal("without users-file support the user set must not affect the fingerprint")
		}
		return
	}
	disabled, ok := AnytlsInstanceFromInbound(mk(`[{"email":"a@x","enable":false}]`), secret, cert, key)
	if !ok {
		t.Fatal("disabled: expected ok")
	}
	if one.Fingerprint() == two.Fingerprint() {
		t.Fatal("adding a client must move the fingerprint (restart enforces the new users)")
	}
	if one.Fingerprint() == disabled.Fingerprint() {
		t.Fatal("disabling a client must move the fingerprint (restart cuts revoked sessions)")
	}
	// Same rendered content, different source order/keys must not restart.
	reordered, ok := AnytlsInstanceFromInbound(mk(`[{"enable":true,"email":"a@x"}]`), secret, cert, key)
	if !ok || reordered.Fingerprint() != one.Fingerprint() {
		t.Fatal("key-order-only differences must keep the fingerprint")
	}
}
