# bento-harpocrate — Architecture

> Document de planification au format **BMAD** (agent Architecte).
> Emplacement : `docs/architecture.md`. Référencé par les stories du PRD.

## 1. Vue d'ensemble
Addon Bento (fork OSS warpstreamlabs/bento) packagé comme **module Go indépendant**, distribué par le modèle de distribution custom (blank-import → `init()` → `service.RunCLI`), **sans fork du cœur**. Il résout des secrets Harpocrate **au runtime** via le SDK Go zero-knowledge, derrière un cache TTL.

## 2. Tech stack

| Élément | Choix | Note |
|---------|-------|------|
| Langage | Go 1.22+ | imposé par l'API plugin Bento |
| Moteur | `github.com/warpstreamlabs/bento` | fork MIT de Benthos |
| Vault SDK | `github.com/gaelgael5/harpocrate-sdk-go` | déchiffrement côté client |
| UUID | `github.com/google/uuid` | transitif via le SDK |
| Tests | `testing` + `net/http/httptest` | faux vault en process |
| Conteneur | distroless (prod), alpine (intégration) | image minimale |
| Licence | MIT | |

## 3. Composants

| Composant | Fichier | Rôle |
|-----------|---------|------|
| `connection` | `harpocrate/connections.go` | wrappe un `VaultClient`, cache TTL des valeurs déchiffrées |
| `registry` | `harpocrate/connections.go` | construit paresseusement les connexions depuis l'env (pour `vault()`) |
| `harpoCache` | `harpocrate/cache.go` | cache resource lecture seule, config YAML |
| fonction `vault()` | `harpocrate/function.go` | fonction Bloblang, usage inline |
| enregistrement | `harpocrate/register.go` | `init()` enregistre cache + fonction |
| `testvault.Fake` | `internal/testvault/vault.go` | faux Harpocrate (token forgé + fixtures chiffrées) |

## 4. Flux de résolution (runtime)
1. La fonction `vault("conn","/path")` (ou la cache resource) demande une valeur à une `connection`.
2. Cache TTL frais → retour immédiat. Sinon :
3. `VaultClient.GetSecret` : (path-style) liste le parent → résout l'UUID → `GET by-id` ; récupère `encrypted_value`.
4. La wallet key (déchiffrée une fois avec la dkey du token, cachée par le SDK) déchiffre la valeur (AES-256-GCM).
5. La valeur est mise en cache (TTL) puis renvoyée. Toute erreur remonte (**fail-closed**).

## 5. Sécurité
- **Zero-knowledge** : le serveur ne voit jamais le clair ; déchiffrement local (SDK).
- **Secret zéro** : le token Harpocrate (porteur de la dkey) vient de l'environnement, champ marqué secret, jamais loggé. Token sans expiration pour les pipelines longue-durée.
- **Fail-closed** : échec de résolution → erreur → message en gestion d'erreur, jamais de secret vide.
- **TTL = rotation** : ré-évaluation par message + cache TTL → reprise d'une rotation à l'expiration.
- **Hors scope** : résolution config-level (control plane), rotation < TTL, écriture vault.

## 6. Arborescence source
```
bento-harpocrate/
├── go.mod
├── harpocrate/        connections.go · cache.go · function.go · register.go · harpocrate_test.go
├── internal/testvault/vault.go
├── example/main.go
├── integration/       compose.yaml · bento.yaml · mockharpocrate/ · Dockerfile.bento · Dockerfile.mock
├── Dockerfile
└── docs/              prd.md · architecture.md
```

## 7. Décisions clés
- **Deux mécanismes** car une fonction Bloblang n'accède pas aux `cache_resources` (isolation) : cache resource = config YAML idiomatique (via processor `cache`) ; fonction `vault()` = ergonomie inline (config par env).
- **Cache en lecture seule** : on n'écrit jamais dans le vault via une opération de cache.
- **Distribution custom, pas de fork** : suit l'amont via `go get …@latest && go mod tidy`.
- **Faux vault partagé** entre unitaires et mock d'intégration : une seule source de fixtures crypto.
