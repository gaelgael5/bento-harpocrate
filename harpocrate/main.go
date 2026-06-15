package main

import (
	"context"

	// Tous les composants standard de Bento.
	_ "github.com/warpstreamlabs/bento/public/components/all"
	"github.com/warpstreamlabs/bento/public/service"

	// L'addon Harpocrate (s'enregistre via son init()).
	_ "github.com/gaelgael5/bento-harpocrate/harpocrate"
)

func main() {
	service.RunCLI(context.Background())
}
