package tenant

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestImmutableDecisionAndScopes(t *testing.T) {
	tid, _ := NewID()
	pid, _ := NewID()
	kid, _ := NewID()
	other, _ := NewID()
	scopes := []string{ScopeRead, ScopeKeysWrite}
	a, err := NewAuthContext(tid, pid, kid, scopes, 4)
	if err != nil {
		t.Fatal(err)
	}
	scopes[0] = ScopeTenantWrite
	copy := a.Scopes()
	copy[1] = ScopeTenantWrite
	if !a.HasScope(ScopeRead) || !a.HasScope(ScopeKeysWrite) || a.HasScope(ScopeTenantWrite) {
		t.Fatal("mutable authorization")
	}
	if a.Require(ScopeRead, other, pid) == nil || a.Require(ScopeRead, tid, other) == nil || a.Require(ScopeRead, tid, "") == nil {
		t.Fatal("cross-scope access accepted")
	}
	got, err := FromContext(WithAuth(context.Background(), a))
	if err != nil || got.RevocationEpoch() != 4 {
		t.Fatal("lost decision")
	}
	if _, err := FromContext(context.Background()); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal("missing context accepted")
	}
	if _, err := NewAuthContext(tid, pid, kid, []string{"*"}, 0); err == nil {
		t.Fatal("wildcard accepted")
	}
	if _, err := NewAuthContext(tid, pid, kid, []string{ScopeRead, ScopeRead}, 0); err == nil {
		t.Fatal("duplicate scope accepted")
	}
}

func TestMissingContextHandlerDenial(t *testing.T) {
	h := &Handler{}
	mux := http.NewServeMux()
	h.Register(mux)
	request := httptest.NewRequest("GET", "/admin/v1/tenant", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatal("missing context accepted")
	}
}
