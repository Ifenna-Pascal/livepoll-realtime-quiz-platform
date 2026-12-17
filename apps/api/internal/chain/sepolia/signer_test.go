package sepolia

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"
)

const (
	vecKey      = "0x59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d"
	vecAddress  = "0x70997970C51812dc3A010C7d01b50e0d17dc79C8"
	vecDigest   = "0xbbd139ecee14b1e65e964d18205e79eaa923afe5d5545bbf6ff3526cadbcfb21"
	vecSig      = "0x51499d3d3d0fdbe47a6d530e3d0f11966ecfa6eda54d6001ee577e854ca969525900659dd6f3a75689dca4144f5266f438716a4733d0b6a33f40f5c5d5bfff201c"
	vecPersHash = "0x17dab164f72fea24d3d6fa12b2d3a9b5ca00febb5ca3ca1b4663bce00263f988"
	vecPersSig  = "0x9fb01ac04c72ac0363266bd69878084e8485adeac7a335b4e664bf263de4b5757e3b1695be025f5aa7c7acea021cf3bc2a9a0afbe42873b511055feb11f21f471c"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.TrimPrefix(s, "0x"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSignerMatchesEthers(t *testing.T) {
	s, err := NewSigner(vecKey)
	if err != nil {
		t.Fatal(err)
	}
	if s.Address() != strings.ToLower(vecAddress) {
		t.Fatalf("address %s", s.Address())
	}
	sig, err := s.SignDigest(unhex(t, vecDigest))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sig, unhex(t, vecSig)) {
		t.Fatalf("signature differs from ethers:\n got %x\nwant %x", sig, unhex(t, vecSig))
	}
	got, err := RecoverSigner(unhex(t, vecDigest), sig)
	if err != nil || got != s.Address() {
		t.Fatalf("recover = %s, %v", got, err)
	}
}

func TestRecoverPersonalSignFromWallet(t *testing.T) {
	got, err := RecoverSigner(unhex(t, vecPersHash), unhex(t, vecPersSig))
	if err != nil || got != strings.ToLower(vecAddress) {
		t.Fatalf("recover = %s, %v", got, err)
	}
}

func TestNewSignerRejectsBadKeys(t *testing.T) {
	for _, k := range []string{"", "0x12", "zz", strings.Repeat("00", 32)} {
		if _, err := NewSigner(k); err == nil {
			t.Fatalf("key %q should be rejected", k)
		}
	}
}

func TestRecoverSignerRejectsMalformedInput(t *testing.T) {
	if _, err := RecoverSigner(make([]byte, 31), make([]byte, 65)); err == nil {
		t.Fatal("short hash")
	}
	bad := make([]byte, 65)
	bad[64] = 5
	if _, err := RecoverSigner(make([]byte, 32), bad); err == nil {
		t.Fatal("bad v")
	}
}
