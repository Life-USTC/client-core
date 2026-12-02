package openapi

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

//go:generate go tool -modfile=tools/go.mod oapi-codegen -config oapi-codegen.yaml openapi.json

//go:embed openapi.json
var contract []byte

//go:embed provenance.json
var provenance []byte

// Provenance records the Server revision behind the generated client.
type Provenance struct {
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
	SHA256     string `json:"sha256"`
}

// Source returns the OpenAPI document used to generate this package and its
// verified Server provenance. The returned bytes may be modified by the caller.
func Source() ([]byte, Provenance, error) {
	var source Provenance
	if err := json.Unmarshal(provenance, &source); err != nil {
		return nil, Provenance{}, fmt.Errorf("decode OpenAPI provenance: %w", err)
	}
	commit, err := hex.DecodeString(source.Commit)
	if err != nil || len(commit) != 20 || source.Repository != "Life-USTC/server" {
		return nil, Provenance{}, fmt.Errorf("invalid Server OpenAPI provenance")
	}
	digest := sha256.Sum256(contract)
	if source.SHA256 != hex.EncodeToString(digest[:]) {
		return nil, Provenance{}, fmt.Errorf("Server OpenAPI SHA-256 mismatch")
	}
	return append([]byte(nil), contract...), source, nil
}
