package harpocrate

import (
	"context"
	"time"

	"github.com/warpstreamlabs/bento/public/bloblang"
)

const functionCallTimeout = 10 * time.Second

func vaultFunctionSpec() *bloblang.PluginSpec {
	return bloblang.NewPluginSpec().
		Description("Résout un secret depuis une connexion Harpocrate (configurée par variables d'environnement) et le cache avec un TTL. Échoue (erreur de mapping) si la résolution échoue.").
		Param(bloblang.NewStringParam("conn").
			Description("Nom de connexion. Lit HARPOCRATE__<CONN>__TOKEN, __URL et __TTL (optionnel).")).
		Param(bloblang.NewStringParam("path").
			Description("Nom path-style du secret, ex. \"/db/prod/password\"."))
}

func newVaultFunction(args *bloblang.ParsedParams) (bloblang.Function, error) {
	conn, err := args.GetString("conn")
	if err != nil {
		return nil, err
	}
	path, err := args.GetString("path")
	if err != nil {
		return nil, err
	}
	return func() (any, error) {
		ctx, cancel := context.WithTimeout(context.Background(), functionCallTimeout)
		defer cancel()
		return defaultRegistry.resolve(ctx, conn, path)
	}, nil
}
