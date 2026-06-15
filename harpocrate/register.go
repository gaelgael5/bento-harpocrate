// Package harpocrate fournit des composants Bento qui résolvent des secrets
// depuis un vault Harpocrate au runtime :
//
//   - une cache resource `harpocrate` (lecture seule, configurable en YAML) ;
//   - une fonction Bloblang `vault(conn, path)` (connexions par env).
//
// Importer le package (blank import) enregistre les deux globalement :
//
//	import _ "github.com/gaelgael5/bento-harpocrate/harpocrate"
package harpocrate

import (
	"github.com/warpstreamlabs/bento/public/bloblang"
	"github.com/warpstreamlabs/bento/public/service"
)

func init() {
	if err := service.RegisterCache("harpocrate", cacheConfigSpec(), newHarpoCache); err != nil {
		panic(err)
	}
	if err := bloblang.RegisterFunctionV2("vault", vaultFunctionSpec(), newVaultFunction); err != nil {
		panic(err)
	}
}
