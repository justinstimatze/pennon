package onboard

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// Principal is the human one or more agent identities act for — keyed by
// the human half of an identity's own "<agent>@<human>" name (see
// docs/ARCHITECTURE.md "Identity granularity"), not carried on the
// identity record itself. One human maps to many identities
// (venus@justin, mercury@justin, mayor@justin, ...); recording it once
// here instead of once per identity avoids a duplicated, driftable copy
// of the same Linear user id.
type Principal struct {
	// UserID is the human's own Linear user id — verified live at onboard
	// time (see LinearDelegator.VerifyPrincipal) before anything gets
	// wired to it, the same discipline VerifyToken already applies to a
	// freshly minted token.
	UserID string `json:"user_id"`
	// InboxToken is a read-scoped credential the human authorized for
	// themself (a normal user OAuth grant or PAT, never an app-actor
	// token — Linear's app-actor mode always reads as its own dedicated
	// app user, never as a different human; see docs/ARCHITECTURE.md
	// "Trust model"). Optional: most identities never need to read their
	// principal's personal inbox.
	InboxToken string `json:"inbox_token,omitempty"`
}

// HumanFromIdentityName splits an identity name on its last "@" and
// returns the human half. ok is false for a specialist name or any name
// with no "@" at all — those have no principal by construction, which is
// not the same situation as an "@human" identity with no matching
// principals.json entry (see LoadPrincipals's caller in cmd/pennon): the
// first prints nothing, the second warns.
func HumanFromIdentityName(name string) (human string, ok bool) {
	i := strings.LastIndex(name, "@")
	if i < 0 || i == len(name)-1 {
		return "", false
	}
	return name[i+1:], true
}

// LoadPrincipals reads a directory of humans and their principal data
// from a JSON file — same tolerate-missing-file shape as
// DeclaredIdentity, since most deployments won't have this file at all
// yet. A missing file returns an empty map and a nil error; a malformed
// one is a real error.
func LoadPrincipals(path string) (map[string]Principal, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]Principal{}, nil
		}
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	var principals map[string]Principal
	if err := json.Unmarshal(raw, &principals); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return principals, nil
}
