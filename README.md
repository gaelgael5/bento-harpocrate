# bento-harpocrate

Addon Bento indépendant qui résout des secrets depuis un vault
[Harpocrate](https://github.com/gaelgael5/harpocrate) **au runtime**, avec
déchiffrement côté client (zero-knowledge) via le SDK Go.

Deux composants enregistrés à l'import du package :

| Composant | Type | Config | Usage |
|-----------|------|--------|-------|
| `harpocrate` | cache resource | YAML (`cache_resources`) | via le processor `cache` |
| `vault(conn, path)` | fonction Bloblang | variables d'env | inline `${! ... }` |

## Construire une distribution

```go
import (
    _ "github.com/warpstreamlabs/bento/public/components/all"
    "github.com/warpstreamlabs/bento/public/service"
    _ "github.com/gaelgael5/bento-harpocrate/harpocrate"
)

func main() { service.RunCLI(context.Background()) }
```

```bash
go mod tidy
go build ./example      # ou : docker build -t bento-harpocrate .
```

## Fonction Bloblang `vault()` — ergonomique, inline

Connexions configurées par variables d'environnement :

```
HARPOCRATE__NOTIF_API__TOKEN=hrpv_1_...
HARPOCRATE__NOTIF_API__URL=https://vault.yoops.org
HARPOCRATE__NOTIF_API__TTL=5m          # optionnel (défaut 5m)
```

Le nom de connexion est normalisé : majuscules, `-` et `.` → `_`
(`notif-api` → `NOTIF_API`).

```yaml
output:
  http_client:
    url: "https://notif.interne/send"
    verb: POST
    headers:
      Authorization: 'Bearer ${! vault("notif-api", "/token") }'
```

> Une fonction Bloblang n'accède pas aux `cache_resources` (isolation), d'où
> la config par env. À utiliser dans les champs *interpolation-aware*
> (headers, urls, etc.).

## Cache resource `harpocrate` — config YAML pure

```yaml
cache_resources:
  - label: harpo
    harpocrate:
      base_url: "https://vault.yoops.org"
      token: "${HARPOCRATE_TOKEN}"   # injecté par env, champ marqué secret
      default_ttl: 5m

pipeline:
  processors:
    - branch:
        processors:
          - cache:
              resource: harpo
              operator: get
              key: "/colissimo-api/token"
        result_map: 'meta token = content().string()'
    - mapping: 'root = this'   # le token est désormais en meta("token")
```

## Notes de conception

- **Lecture seule.** Le cache ne fait que `get` ; `set`/`add`/`delete`
  renvoient une erreur (on n'écrit jamais dans le vault via une opération de
  cache).
- **TTL = rotation.** La valeur déchiffrée est cachée pour la durée du TTL ;
  à l'expiration elle est re-fetchée — c'est ce qui fait remonter une
  rotation côté Harpocrate sans redémarrage.
- **Fail-closed.** Si la résolution échoue (vault indisponible, secret
  absent), `vault()` renvoie une erreur → le message part en gestion
  d'erreur / dead-letter. Jamais de secret vide envoyé silencieusement.
- **Secret zéro.** Le token Harpocrate porte la clé de déchiffrement : il
  vient de l'env, est marqué `secret` (scrubbing à l'export), et ne doit
  jamais être loggé. Pour un pipeline longue-durée, utilise un token sans
  expiration.

## À confirmer dans ton environnement

- Le chemin/version exacts du module Bento dans `go.mod` (la doc montre
  `github.com/warpstreamlabs/bento/...`) — ajuste via `go mod tidy`.
- La présence de `service.NewStringField(...).Secret()` dans ta version.
- Le chemin `public/components/all` du fork warpstreamlabs.

## Licence

MIT
