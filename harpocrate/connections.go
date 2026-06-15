package harpocrate

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	sdk "github.com/gaelgael5/harpocrate-sdk-go/harpocrate"
)

const defaultConnTTL = 5 * time.Minute

type entry struct {
	val string
	exp time.Time
}

// connection wraps un seul VaultClient Harpocrate avec un cache TTL des
// valeurs résolues. Le wallet key est déjà caché par le SDK ; ici on cache
// la valeur déchiffrée pour éviter un aller-retour HTTP par message, et le
// TTL est ce qui fait remonter une rotation (re-fetch après expiration).
type connection struct {
	client *sdk.VaultClient
	ttl    time.Duration
	mu     sync.RWMutex
	values map[string]entry
}

func newConnection(client *sdk.VaultClient, ttl time.Duration) *connection {
	if ttl <= 0 {
		ttl = defaultConnTTL
	}
	return &connection{client: client, ttl: ttl, values: map[string]entry{}}
}

// get sert depuis le cache TTL quand la valeur est fraîche, sinon résout
// via le SDK. Fail-closed : toute erreur remonte (jamais de valeur vide).
func (c *connection) get(ctx context.Context, name string) (string, error) {
	now := time.Now()
	c.mu.RLock()
	e, ok := c.values[name]
	c.mu.RUnlock()
	if ok && now.Before(e.exp) {
		return e.val, nil
	}

	val, err := c.client.GetSecret(ctx, name)
	if err != nil {
		return "", err
	}

	c.mu.Lock()
	c.values[name] = entry{val: val, exp: time.Now().Add(c.ttl)}
	c.mu.Unlock()
	return val, nil
}

// registry construit paresseusement des connexions à partir de variables
// d'environnement. Utilisé par la fonction Bloblang `vault()`, qui ne peut
// pas atteindre les cache_resources du YAML (isolation Bloblang).
//
// Convention : HARPOCRATE__<CONN>__TOKEN, __URL, et __TTL (optionnel).
// Le nom de connexion est normalisé en majuscules, '-' et '.' -> '_'.
type registry struct {
	mu    sync.Mutex
	conns map[string]*connection
}

var defaultRegistry = &registry{conns: map[string]*connection{}}

func (r *registry) resolve(ctx context.Context, connName, path string) (string, error) {
	conn, err := r.connection(ctx, connName)
	if err != nil {
		return "", err
	}
	return conn.get(ctx, path)
}

func (r *registry) connection(ctx context.Context, name string) (*connection, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c, ok := r.conns[name]; ok {
		return c, nil
	}

	env := strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(name))
	token := os.Getenv("HARPOCRATE__" + env + "__TOKEN")
	url := os.Getenv("HARPOCRATE__" + env + "__URL")
	if token == "" || url == "" {
		return nil, fmt.Errorf("harpocrate: connexion %q non configurée (définis HARPOCRATE__%s__TOKEN et __URL)", name, env)
	}

	ttl := defaultConnTTL
	if v := os.Getenv("HARPOCRATE__" + env + "__TTL"); v != "" {
		if d, perr := time.ParseDuration(v); perr == nil {
			ttl = d
		}
	}

	client, err := sdk.NewVaultClient(ctx, token, url)
	if err != nil {
		return nil, fmt.Errorf("harpocrate: connexion %q: %w", name, err)
	}
	c := newConnection(client, ttl)
	r.conns[name] = c
	return c, nil
}
