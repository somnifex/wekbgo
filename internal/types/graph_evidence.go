package types

import (
	"crypto/sha256"
	"fmt"
)

func GraphEvidenceStamp(id string, revision int, content string) string {
	return fmt.Sprintf("%s:%d:%x", id, revision, sha256.Sum256([]byte(content)))
}

type GraphStep struct {
	From, To       *GraphNode
	Relation       string
	Reverse        bool
	Chunks, Proofs []string
}
