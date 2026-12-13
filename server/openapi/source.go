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
	source, err := verifySource()
	if err != nil {
		return nil, Provenance{}, err
	}
	return append([]byte(nil), contract...), source, nil
}

func verifySource() (Provenance, error) {
	var source Provenance
	if err := json.Unmarshal(provenance, &source); err != nil {
		return Provenance{}, fmt.Errorf("decode OpenAPI provenance: %w", err)
	}
	commit, err := hex.DecodeString(source.Commit)
	if err != nil || len(commit) != 20 || source.Repository != "Life-USTC/server" {
		return Provenance{}, fmt.Errorf("invalid Server OpenAPI provenance")
	}
	digest := sha256.Sum256(contract)
	if source.SHA256 != hex.EncodeToString(digest[:]) {
		return Provenance{}, fmt.Errorf("Server OpenAPI SHA-256 mismatch")
	}
	return source, nil
}

// VisitOperations visits the named operations of the verified Server contract
// in unspecified order. It stops at the first visitor error.
func VisitOperations(visit func(id, method, path string) error) error {
	if _, err := verifySource(); err != nil {
		return err
	}
	return visitOperations(contract, visit)
}

func visitOperations(data []byte, visit func(id, method, path string) error) error {
	// Decode only routing fields. In particular, path-level parameters and
	// extensions can have different shapes from the operations beside them.
	type operationID struct {
		ID string `json:"operationId"`
	}
	var doc struct {
		Paths map[string]struct {
			Get, Post, Put, Patch, Delete, Head, Options, Trace operationID
		} `json:"paths"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("decode Server operations: %w", err)
	}
	for path, item := range doc.Paths {
		for _, op := range [...]struct{ method, id string }{
			{"GET", item.Get.ID}, {"POST", item.Post.ID}, {"PUT", item.Put.ID},
			{"PATCH", item.Patch.ID}, {"DELETE", item.Delete.ID}, {"HEAD", item.Head.ID},
			{"OPTIONS", item.Options.ID}, {"TRACE", item.Trace.ID},
		} {
			if op.id == "" {
				continue
			}
			if err := visit(op.id, op.method, path); err != nil {
				return err
			}
		}
	}
	return nil
}
