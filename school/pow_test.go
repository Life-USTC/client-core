package school

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Life-USTC/client-core/ustc"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/crypto/scrypt"
)

func TestKnownKDFVectors(t *testing.T) {
	if got := hex.EncodeToString(pbkdf2.Key([]byte("password"), []byte("salt"), 1, 32, sha256.New)); got != "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b" {
		t.Fatalf("PBKDF2 vector = %s", got)
	}
	key, err := scrypt.Key([]byte(""), []byte(""), 16, 1, 1, 32)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(key); got != "77d6576238657b203b19ca42c18a0497f16b4844e3074ae8dfdffa3fede21442" {
		t.Fatalf("scrypt vector = %s", got)
	}
}

func TestSolveAntiBotPowAlgorithms(t *testing.T) {
	for _, tc := range []struct {
		name      string
		algorithm string
		cost      int
		memory    int
	}{
		{"SHA-256", "sha256", 2, 0},
		{"PBKDF2", "PBKDF2-SHA256", 2, 0},
		{"scrypt", "scrypt", 16, 1},
		{"Argon2id", "argon2id", 1, 32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			params := antiBotPowParams{
				Algorithm: tc.algorithm, Cost: tc.cost, MemoryCost: tc.memory, Parallelism: 1,
				KeyLength: 32, Nonce: "00010203", Salt: "0405060708090a0b0c0d0e0f",
			}
			proof, err := solveAntiBotPow(t.Context(), params)
			if err != nil || proof.Counter != 0 || !hasLeadingZeroBits(mustHex(proof.Hash), 0) {
				t.Fatalf("proof = %#v, %v", proof, err)
			}
			password := powPassword(mustHex(params.Nonce), 0)
			var want []byte
			switch tc.name {
			case "SHA-256":
				data := append(mustHex(params.Salt), password...)
				for range params.Cost {
					sum := sha256.Sum256(data)
					want = sum[:]
					data, _ = hex.DecodeString(hex.EncodeToString(want))
				}
			case "PBKDF2":
				want = pbkdf2.Key(password, mustHex(params.Salt), params.Cost, 32, sha256.New)
			case "scrypt":
				want, err = scrypt.Key(password, mustHex(params.Salt), params.Cost, 1, 1, 32)
			case "Argon2id":
				want = argon2.IDKey(password, mustHex(params.Salt), 1, 32, 1, 32)
			}
			if err != nil || proof.Hash != hex.EncodeToString(want) {
				t.Fatalf("proof hash = %s, want %s (%v)", proof.Hash, hex.EncodeToString(want), err)
			}
		})
	}
}

func TestAntiBotDefenseSolvesAndVerifiesChallenge(t *testing.T) {
	var verified atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/bot/collect/config":
			_, _ = io.WriteString(w, `{"data":{"collect":true,"challengeEligible":true}}`)
		case "/bot/collect":
			_, _ = io.WriteString(w, `{"data":{"received":true,"botTraceId":"trace"}}`)
		case "/bot/auto/evaluate":
			_, _ = io.WriteString(w, `{"data":{"action":"challenge","botTraceId":"trace","challenge":{"challengeId":"challenge","type":"pow","challengeMode":"pow-auto","displayMode":"invisible","params":{"algorithm":"SHA256","cost":1,"difficulty":4,"keyLength":32,"nonce":"00010203","salt":"0405060708090a0b0c0d0e0f"}}}}`)
		case "/bot/auto/challenge/verify":
			var input struct {
				BotTraceID      string `json:"botTraceId"`
				ChallengeID     string `json:"challengeId"`
				ChallengeResult struct {
					Result string          `json:"result"`
					Proof  antiBotPowProof `json:"proof"`
				} `json:"challengeResult"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Fatal(err)
			}
			if input.BotTraceID != "trace" || input.ChallengeID != "challenge" || input.ChallengeResult.Result != "success" || !hasLeadingZeroBits(mustHex(input.ChallengeResult.Proof.Hash), 4) {
				t.Fatalf("invalid verification payload: %#v", input)
			}
			verified.Store(true)
			_, _ = io.WriteString(w, `{"data":{"verified":true}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	target, _ := url.Parse(server.URL)
	client := &http.Client{Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
		clone := r.Clone(r.Context())
		clone.URL.Scheme = target.Scheme
		clone.URL.Host = target.Host
		return http.DefaultTransport.RoundTrip(clone)
	})}
	antiBotDefense(t.Context(), client, ustc.CASLoginPage{URL: "https://id.ustc.edu.cn/cas/login", RiskSystemSwitch: "USTC"})
	if !verified.Load() {
		t.Fatal("proof-of-work was not verified")
	}
}

func TestAntiBotDefenseSkipsDomesticCollection(t *testing.T) {
	client := &http.Client{Transport: courseTableTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/bot/collect/config" {
			t.Fatalf("unexpected anti-bot request: %s", r.URL)
		}
		return importParserResponse(r, http.StatusOK, `{"data":{"collect":false,"reason":"domestic_ip"}}`), nil
	})}
	antiBotDefense(t.Context(), client, ustc.CASLoginPage{URL: "https://id.ustc.edu.cn/cas/login", RiskSystemSwitch: "USTC"})
}

func TestPowRejectsInvalidParameters(t *testing.T) {
	if hasLeadingZeroBits([]byte{0}, 32) {
		t.Fatal("short hash unexpectedly satisfied a 32-bit challenge")
	}
	_, err := solveAntiBotPow(t.Context(), antiBotPowParams{
		Algorithm: "argon2id", Cost: 1, MemoryCost: 8, Parallelism: 2,
		Nonce: "00", Salt: "01",
	})
	if err == nil {
		t.Fatal("Argon2id accepted insufficient memory")
	}
	_, err = solveAntiBotPow(t.Context(), antiBotPowParams{Algorithm: "unknown", Nonce: "00", Salt: "01"})
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("unsupported algorithm error = %v", err)
	}
}
