package sepolia

import (
	"encoding/hex"
	"math/big"
	"testing"
)

// The expected values below were produced by ethers' TypedDataEncoder and
// hashMessage, an independent implementation of the same standards, with the
// contract at 0x5FbDB2315678afecb367f032d93F642f64180aa3 on Sepolia (11155111).
const (
	vecContract = "0x5FbDB2315678afecb367f032d93F642f64180aa3"
	vecPresID   = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	vecPoolID   = "fee02bae110cf0942cb681f0d45830d017337bffec8454a2eb7fb0ce539c4671"
)

func TestPoolIDMatchesWebApp(t *testing.T) {
	id := PoolID(vecPresID)
	if got := hex.EncodeToString(id[:]); got != vecPoolID {
		t.Fatalf("PoolID = %s, want %s", got, vecPoolID)
	}
}

func TestSettlementDigest(t *testing.T) {
	tests := []struct {
		name    string
		winners []string
		scores  []int64
		want    string
	}{
		{
			name: "two winners",
			winners: []string{
				"0x70997970C51812dc3A010C7d01b50e0d17dc79C8",
				"0x3C44CdDdB6a900fa2b585dd299e03d12FA4293BC",
			},
			scores: []int64{3, 1},
			want:   "bbd139ecee14b1e65e964d18205e79eaa923afe5d5545bbf6ff3526cadbcfb21",
		},
		{
			name:    "nobody scored",
			winners: []string{},
			scores:  []int64{},
			want:    "5e44738459285bab7bd6e331902f055e01073fcf9ff281bb407ff1cf34a361c3",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scores := make([]*big.Int, len(tt.scores))
			for i, s := range tt.scores {
				scores[i] = big.NewInt(s)
			}
			digest, err := SettlementDigest(11155111, vecContract, SettlementRequest{
				PoolID:   PoolID(vecPresID),
				Winners:  tt.winners,
				Scores:   scores,
				Deadline: 1800000000,
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := hex.EncodeToString(digest); got != tt.want {
				t.Fatalf("digest = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSettlementDigestRejectsBadInput(t *testing.T) {
	base := SettlementRequest{PoolID: PoolID(vecPresID), Deadline: 1}
	if _, err := SettlementDigest(1, vecContract, SettlementRequest{
		PoolID: base.PoolID, Winners: []string{"0x70997970C51812dc3A010C7d01b50e0d17dc79C8"}, Deadline: 1,
	}); err == nil {
		t.Fatal("winners without scores must be rejected")
	}
	if _, err := SettlementDigest(1, "not-an-address", base); err == nil {
		t.Fatal("a bad contract address must be rejected")
	}
	if _, err := SettlementDigest(1, vecContract, SettlementRequest{
		PoolID: base.PoolID, Winners: []string{"0x1234"}, Scores: []*big.Int{big.NewInt(1)}, Deadline: 1,
	}); err == nil {
		t.Fatal("a bad winner address must be rejected")
	}
	if _, err := SettlementDigest(1, vecContract, SettlementRequest{
		PoolID:  base.PoolID,
		Winners: []string{"0x70997970C51812dc3A010C7d01b50e0d17dc79C8"},
		Scores:  []*big.Int{big.NewInt(-1)}, Deadline: 1,
	}); err == nil {
		t.Fatal("a negative score must be rejected")
	}
}

func TestPersonalMessageHash(t *testing.T) {
	got := hex.EncodeToString(PersonalMessageHash("LivePoll wallet link\nPresentation: p\nPlayer: q"))
	want := "17dab164f72fea24d3d6fa12b2d3a9b5ca00febb5ca3ca1b4663bce00263f988"
	if got != want {
		t.Fatalf("hash = %s, want %s", got, want)
	}
}

func TestNormalizeAddress(t *testing.T) {
	got, err := NormalizeAddress("0x70997970C51812dc3A010C7d01b50e0d17dc79C8")
	if err != nil || got != "0x70997970c51812dc3a010c7d01b50e0d17dc79c8" {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{"", "0x", "70997970C51812dc3A010C7d01b50e0d17dc79C8", "0xZZ997970C51812dc3A010C7d01b50e0d17dc79C8"} {
		if _, err := NormalizeAddress(bad); err == nil {
			t.Fatalf("%q should be rejected", bad)
		}
	}
}
