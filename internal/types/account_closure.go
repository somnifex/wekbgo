package types

import "errors"

var ErrReauthentication = errors.New("account reauthentication required")

type AccountClosure struct {
	UserID, SessionID, Proof string
}

type ClosureChallenge struct {
	Proof string               `json:"proof,omitempty"`
	OIDC  *OIDCAuthURLResponse `json:"-"`
}

type ClosureBlockers struct {
	LastAdmin      bool     `json:"last_admin"`
	KnowledgeBases []string `json:"knowledge_base_ids"`
	APIKeys        []uint64 `json:"api_key_ids"`
}

func (*ClosureBlockers) Error() string { return "transfer ownership before closing your account" }
