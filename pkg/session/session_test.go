package session

import (
	"net/http"
	"testing"
)

func TestNewStoreSetsSecureCookieOptions(t *testing.T) {
	store := NewStore(testSessionConfig{}, nil, nil)
	if !store.sessionStore.Options.HttpOnly {
		t.Fatal("expected session store cookie Options.HttpOnly to be true")
	}
	if store.sessionStore.Options.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected SameSiteLaxMode, got %v", store.sessionStore.Options.SameSite)
	}
}
