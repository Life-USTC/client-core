package school

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/crypto/scrypt"
)

type antiBotPowParams struct {
	Algorithm     string `json:"algorithm"`
	Cost          int    `json:"cost"`
	Difficulty    int    `json:"difficulty"`
	KeyLength     int    `json:"keyLength"`
	MaxIterations int    `json:"maxIterations"`
	MemoryCost    int    `json:"memoryCost"`
	Nonce         string `json:"nonce"`
	Parallelism   int    `json:"parallelism"`
	Salt          string `json:"salt"`
}

type antiBotPowProof struct {
	Algorithm   string `json:"algorithm"`
	Cost        int    `json:"cost"`
	Counter     int    `json:"counter"`
	Difficulty  int    `json:"difficulty"`
	DurationMS  int64  `json:"durationMs"`
	Hash        string `json:"hash"`
	KeyLength   int    `json:"keyLength"`
	MemoryCost  int    `json:"memoryCost,omitempty"`
	Nonce       string `json:"nonce"`
	Parallelism int    `json:"parallelism,omitempty"`
	Salt        string `json:"salt"`
	SDKVersion  string `json:"sdkVersion"`
}

func solveAntiBotPow(ctx context.Context, params antiBotPowParams) (antiBotPowProof, error) {
	started := time.Now()
	proof := antiBotPowProof{
		Difficulty: params.Difficulty, Nonce: params.Nonce, Salt: params.Salt, SDKVersion: "1.1.1",
	}
	if params.Difficulty < 0 || params.Difficulty > 32 || params.Nonce == "" || params.Salt == "" {
		return proof, fmt.Errorf("invalid school proof-of-work parameters")
	}
	nonce, err := hex.DecodeString(params.Nonce)
	if err != nil {
		return proof, fmt.Errorf("invalid school proof-of-work nonce: %w", err)
	}
	_, err = hex.DecodeString(params.Salt)
	if err != nil {
		return proof, fmt.Errorf("invalid school proof-of-work salt: %w", err)
	}
	algorithm := strings.ToLower(strings.ReplaceAll(params.Algorithm, "_", "-"))
	derive, err := powDerivation(algorithm, &params, &proof)
	if err != nil {
		return proof, err
	}
	iterations := params.MaxIterations
	if iterations == 0 {
		iterations = 1_000_000
		switch algorithm {
		case "sha256", "sha-256":
			iterations = 10_000_000
		case "scrypt":
			iterations = 100_000
		}
	}
	if iterations < 0 {
		iterations = 1
	}
	for counter := 0; counter < iterations; counter++ {
		if err := ctx.Err(); err != nil {
			return proof, err
		}
		hash, err := derive(powPassword(nonce, counter))
		if err != nil {
			return proof, err
		}
		if hasLeadingZeroBits(hash, params.Difficulty) {
			proof.Counter = counter
			proof.Hash = hex.EncodeToString(hash)
			proof.DurationMS = time.Since(started).Milliseconds()
			return proof, nil
		}
	}
	return proof, fmt.Errorf("school proof-of-work exceeded its iteration limit")
}

func powDerivation(algorithm string, params *antiBotPowParams, proof *antiBotPowProof) (func([]byte) ([]byte, error), error) {
	keyLength := params.KeyLength
	if keyLength == 0 {
		keyLength = 32
	}
	if keyLength < 1 || keyLength > 64 {
		return nil, fmt.Errorf("invalid school proof-of-work key length")
	}
	proof.KeyLength = keyLength
	cost := params.Cost
	switch algorithm {
	case "sha256", "sha-256":
		if cost == 0 {
			cost = 1
		}
		if cost < 1 || cost > 100_000 {
			return nil, fmt.Errorf("invalid SHA-256 proof-of-work cost")
		}
		proof.Algorithm, proof.Cost = "SHA256", cost
		return func(password []byte) ([]byte, error) {
			data := append([]byte{}, mustHex(params.Salt)...)
			data = append(data, password...)
			var digest []byte
			for range cost {
				sum := sha256.Sum256(data)
				digest = sum[:min(keyLength, sha256.Size)]
				data, _ = hex.DecodeString(hex.EncodeToString(digest))
			}
			return digest, nil
		}, nil
	case "pbkdf2-sha256", "pbkdf2/sha-256":
		if cost == 0 {
			cost = 100
		}
		if cost < 1 || cost > 100_000 {
			return nil, fmt.Errorf("invalid PBKDF2 proof-of-work cost")
		}
		proof.Algorithm, proof.Cost = "PBKDF2-SHA256", cost
		return func(password []byte) ([]byte, error) {
			return pbkdf2.Key(password, mustHex(params.Salt), cost, keyLength, sha256.New), nil
		}, nil
	case "scrypt":
		if cost == 0 {
			cost = 256
		}
		if cost < 2 || cost > 16_384 || cost&(cost-1) != 0 {
			return nil, fmt.Errorf("invalid scrypt proof-of-work cost")
		}
		memory := params.MemoryCost
		if memory == 0 {
			memory = 8
		}
		parallelism := params.Parallelism
		if parallelism == 0 {
			parallelism = 1
		}
		if memory < 1 || memory > 32 || parallelism < 1 || parallelism > 16 {
			return nil, fmt.Errorf("invalid scrypt proof-of-work memory parameters")
		}
		proof.Algorithm, proof.Cost, proof.MemoryCost, proof.Parallelism = "SCRYPT", cost, memory, parallelism
		return func(password []byte) ([]byte, error) {
			return scrypt.Key(password, mustHex(params.Salt), cost, memory, parallelism, keyLength)
		}, nil
	case "argon2id", "argon2-id":
		if cost == 0 {
			cost = 1
		}
		memory := params.MemoryCost
		if memory == 0 {
			memory = 16_384
		}
		parallelism := params.Parallelism
		if parallelism == 0 {
			parallelism = 1
		}
		if cost < 1 || cost > 32 || memory < 8*parallelism || memory > 131_072 || parallelism < 1 || parallelism > 16 {
			return nil, fmt.Errorf("invalid Argon2id proof-of-work parameters")
		}
		proof.Algorithm, proof.Cost, proof.MemoryCost, proof.Parallelism = "ARGON2ID", cost, memory, parallelism
		return func(password []byte) ([]byte, error) {
			return argon2.IDKey(password, mustHex(params.Salt), uint32(cost), uint32(memory), uint8(parallelism), uint32(keyLength)), nil
		}, nil
	default:
		return nil, fmt.Errorf("unsupported school proof-of-work algorithm %q", params.Algorithm)
	}
}

func powPassword(nonce []byte, counter int) []byte {
	password := make([]byte, len(nonce)+4)
	copy(password, nonce)
	binary.BigEndian.PutUint32(password[len(nonce):], uint32(counter))
	return password
}

func hasLeadingZeroBits(hash []byte, difficulty int) bool {
	for bit := 0; bit < difficulty; bit++ {
		if bit/8 >= len(hash) {
			return false
		}
		if hash[bit/8]&(1<<(7-bit%8)) != 0 {
			return false
		}
	}
	return true
}

func mustHex(value string) []byte {
	decoded, _ := hex.DecodeString(value)
	return decoded
}
