package harpocrate

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gaelgael5/bento-harpocrate/internal/testvault"
)

// TestResolveAndCache : round-trip complet (parse token → wallet-id → grant
// déchiffré → secret déchiffré) puis vérifie que la 2e résolution est servie
// par le cache TTL (aucun fetch de valeur supplémentaire).
func TestResolveAndCache(t *testing.T) {
	fake := testvault.New(map[string]string{"/db/pw": "s3cret"})
	srv := httptest.NewServer(fake.Handler())
	defer srv.Close()

	t.Setenv("HARPOCRATE__TEST__TOKEN", fake.Token)
	t.Setenv("HARPOCRATE__TEST__URL", srv.URL)

	reg := &registry{conns: map[string]*connection{}}
	ctx := context.Background()

	got, err := reg.resolve(ctx, "test", "/db/pw")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if got != "s3cret" {
		t.Fatalf("got %q, want %q", got, "s3cret")
	}

	if _, err := reg.resolve(ctx, "test", "/db/pw"); err != nil {
		t.Fatalf("resolve (cached): %v", err)
	}
	if hits := fake.ValueHits; hits != 1 {
		t.Errorf("ValueHits = %d, want 1 (le cache TTL n'a pas fonctionné)", hits)
	}
}

// TestResolveMissingFailsClosed : un secret absent doit renvoyer une erreur,
// jamais une valeur vide.
func TestResolveMissingFailsClosed(t *testing.T) {
	fake := testvault.New(map[string]string{"/db/pw": "s3cret"})
	srv := httptest.NewServer(fake.Handler())
	defer srv.Close()

	t.Setenv("HARPOCRATE__TEST__TOKEN", fake.Token)
	t.Setenv("HARPOCRATE__TEST__URL", srv.URL)

	reg := &registry{conns: map[string]*connection{}}
	if _, err := reg.resolve(context.Background(), "test", "/db/missing"); err == nil {
		t.Fatal("attendu une erreur pour un secret absent, obtenu nil")
	}
}

// TestUnknownConnection : une connexion non configurée par env doit échouer.
func TestUnknownConnection(t *testing.T) {
	reg := &registry{conns: map[string]*connection{}}
	if _, err := reg.resolve(context.Background(), "inconnue", "/x"); err == nil {
		t.Fatal("attendu une erreur pour une connexion non configurée")
	}
}
