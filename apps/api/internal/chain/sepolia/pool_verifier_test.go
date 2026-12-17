package sepolia

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestIsStartedReadsPoolStatusFromSepolia(t *testing.T) {
	presentationID := uuid.MustParse("9ca48b37-3429-47d1-92d4-48b0103a3b87")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Method string `json:"method"`
			Params []any  `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request.Method != "eth_call" || len(request.Params) != 2 {
			t.Fatalf("unexpected RPC request: %+v", request)
		}
		call := request.Params[0].(map[string]any)
		if !strings.HasPrefix(call["data"].(string), "0x") {
			t.Fatalf("invalid contract call data: %v", call["data"])
		}
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":"0x`+strings.Repeat("0", 63)+`3`+strings.Repeat("0", 256)+`"}`)
	}))
	defer server.Close()

	verifier := NewPoolVerifier(server.URL, "0x1234567890123456789012345678901234567890")
	started, err := verifier.IsStarted(context.Background(), presentationID)
	if err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Fatal("expected a started pool")
	}
}

func TestIsStartedRejectsMissingPoolConfiguration(t *testing.T) {
	verifier := NewPoolVerifier("", "")
	if _, err := verifier.IsStarted(context.Background(), uuid.New()); err == nil {
		t.Fatal("expected configuration error")
	}
}

// rpcStub answers every eth_call with result and records the call data.
func rpcStub(t *testing.T, result string, seen *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Params []map[string]string `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		if seen != nil && len(request.Params) > 0 {
			*seen = request.Params[0]["data"]
		}
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":"0x`+result+`"}`)
	}))
}

func TestHasJoinedSendsPoolIDAndWalletAndReadsBool(t *testing.T) {
	var data string
	yes := rpcStub(t, strings.Repeat("0", 63)+"1", &data)
	defer yes.Close()
	verifier := NewPoolVerifier(yes.URL, "0x1234567890123456789012345678901234567890")

	presentation := "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	joined, err := verifier.HasJoined(context.Background(), presentation, "0x70997970C51812dc3A010C7d01b50e0d17dc79C8")
	if err != nil || !joined {
		t.Fatalf("joined = %v, err = %v", joined, err)
	}
	// 4-byte selector + poolId word + address word.
	pool := PoolID(presentation)
	want := "0x" + hex.EncodeToString(Keccak256([]byte("hasJoined(bytes32,address)"))[:4]) +
		hex.EncodeToString(pool[:]) + strings.Repeat("0", 24) + "70997970c51812dc3a010c7d01b50e0d17dc79c8"
	if data != want {
		t.Fatalf("call data\n got %s\nwant %s", data, want)
	}

	no := rpcStub(t, strings.Repeat("0", 64), nil)
	defer no.Close()
	joined, err = NewPoolVerifier(no.URL, "0x1234567890123456789012345678901234567890").
		HasJoined(context.Background(), presentation, "0x70997970C51812dc3A010C7d01b50e0d17dc79C8")
	if err != nil || joined {
		t.Fatalf("joined = %v, err = %v", joined, err)
	}
}

func TestIsContributorNeedsALinkedWalletThatJoined(t *testing.T) {
	server := rpcStub(t, strings.Repeat("0", 63)+"1", nil)
	defer server.Close()
	pres, player := uuid.New(), uuid.New()
	base := NewPoolVerifier(server.URL, "0x1234567890123456789012345678901234567890")

	// No lookup configured: refuse loudly instead of letting anyone vote.
	if _, err := base.IsContributor(context.Background(), pres, player); err == nil {
		t.Fatal("expected an error without a wallet lookup")
	}
	// No wallet linked: not a contributor, and no RPC call is needed.
	unlinked := NewPoolVerifier("", "").WithWalletLookup(func(context.Context, uuid.UUID, uuid.UUID) (string, error) { return "", nil })
	if ok, err := unlinked.IsContributor(context.Background(), pres, player); ok || err != nil {
		t.Fatalf("unlinked: %v %v", ok, err)
	}
	// Linked wallet that joined on-chain.
	linked := base.WithWalletLookup(func(_ context.Context, p, pl uuid.UUID) (string, error) {
		if p != pres || pl != player {
			t.Fatal("lookup got the wrong ids")
		}
		return "0x70997970c51812dc3a010c7d01b50e0d17dc79c8", nil
	})
	if ok, err := linked.IsContributor(context.Background(), pres, player); !ok || err != nil {
		t.Fatalf("linked: %v %v", ok, err)
	}
}
