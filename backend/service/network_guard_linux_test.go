package service

import (
	"os"
	"testing"
)

// nft -c validates the complete transaction without committing any host rules.
func TestNFTGuardDryRun(t *testing.T) {
	if !nftAvailable() || os.Getenv("SUI_TEST_NFT") != "1" {
		t.Skip("set SUI_TEST_NFT=1 on Linux with nft and CAP_NET_ADMIN")
	}
	for _, p := range []GuardPolicy{{UDPPorts: []uint16{443, 8443}, PerSource: 1000, Total: 10000}, {}} {
		if err := runGuardRules(guardRules(p), true); err != nil {
			t.Fatal(err)
		}
	}
}
