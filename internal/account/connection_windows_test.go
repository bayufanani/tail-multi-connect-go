package account

import (
	"github.com/tailscale/wireguard-go/tun"
	"testing"
)

func TestAdapterGUID(t *testing.T) {
	const id = "00112233445566778899aabbccddeeff"
	first, err := adapterGUID(id)
	if err != nil {
		t.Fatal(err)
	}
	second, err := adapterGUID("ffeeddccbbaa99887766554433221100")
	if err != nil {
		t.Fatal(err)
	}
	again, err := adapterGUID(id)
	if err != nil || first != again || first == second {
		t.Fatal("expected a stable, distinct GUID per account")
	}
	if reserved := tun.WintunStaticRequestedGUID; reserved != nil && (first == *reserved || second == *reserved) {
		t.Fatal("adapter conflicts with the official Tailscale client")
	}
}
