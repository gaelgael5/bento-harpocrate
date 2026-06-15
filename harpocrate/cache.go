package harpocrate

import (
	"context"
	"errors"
	"time"

	sdk "github.com/gaelgael5/harpocrate-sdk-go/harpocrate"
	"github.com/warpstreamlabs/bento/public/service"
)

var errReadOnly = errors.New("harpocrate cache is read-only")

func cacheConfigSpec() *service.ConfigSpec {
	return service.NewConfigSpec().
		Summary("Résout des secrets depuis un vault Harpocrate (lecture seule, déchiffrement côté client).").
		Field(service.NewStringField("base_url").
			Description("URL de base du serveur Harpocrate.")).
		Field(service.NewStringField("token").
			Description("Token API Harpocrate (hrpv_*). À injecter par env, ex. ${HARPOCRATE_TOKEN}.").
			Secret()).
		Field(service.NewDurationField("default_ttl").
			Description("Durée de mise en cache d'un secret résolu avant re-fetch.").
			Default("5m"))
}

type harpoCache struct {
	conn *connection
}

func newHarpoCache(conf *service.ParsedConfig, _ *service.Resources) (service.Cache, error) {
	baseURL, err := conf.FieldString("base_url")
	if err != nil {
		return nil, err
	}
	token, err := conf.FieldString("token")
	if err != nil {
		return nil, err
	}
	ttl, err := conf.FieldDuration("default_ttl")
	if err != nil {
		return nil, err
	}
	client, err := sdk.NewVaultClient(context.Background(), token, baseURL)
	if err != nil {
		return nil, err
	}
	return &harpoCache{conn: newConnection(client, ttl)}, nil
}

func (h *harpoCache) Get(ctx context.Context, key string) ([]byte, error) {
	val, err := h.conn.get(ctx, key)
	if err != nil {
		var nf *sdk.SecretNotFoundError
		if errors.As(err, &nf) {
			return nil, service.ErrKeyNotFound
		}
		return nil, err
	}
	return []byte(val), nil
}

// Lecture seule : on n'écrit jamais dans le vault via une opération de cache.
func (h *harpoCache) Set(context.Context, string, []byte, *time.Duration) error { return errReadOnly }
func (h *harpoCache) Add(context.Context, string, []byte, *time.Duration) error { return errReadOnly }
func (h *harpoCache) Delete(context.Context, string) error                      { return errReadOnly }
func (h *harpoCache) Close(context.Context) error                               { return nil }
