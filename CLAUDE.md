# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Contexte du projet

`bento-harpocrate` est un addon Go pour [Bento](https://github.com/warpstreamlabs/bento) (fork MIT de Benthos) qui résout des secrets à l'exécution depuis un coffre-fort Harpocrate en **zéro-connaissance** (déchiffrement côté client, le serveur ne voit jamais le plaintext).

L'addon ne modifie pas le core de Bento : il s'enregistre via l'API plugin publique (blank import `_ "...harpocrate"`).

---

## Commandes

Toutes les commandes Go s'exécutent depuis `harpocrate/` (module principal) ou la racine selon le contexte.

```bash
# Tests
go test ./...                                     # tous les tests (addon + SDK)
go test ./harpocrate/...                          # tests addon uniquement
go test -run TestResolveAndCache ./harpocrate/... # test unique
go test -cover ./...                              # avec couverture

# Build
go build ./harpocrate/...                         # build du module addon
docker build -t bento-harpocrate ./harpocrate/   # image distroless

# Qualité
go vet ./...
go fmt ./...
go mod tidy
```

Les tests ne dépendent d'aucun service externe — `testvault.Fake` (dans `internals/vault.go`) simule tout le serveur Harpocrate en mémoire via `net/http/httptest`.

---

## Architecture

### Structure des modules

Le dépôt contient **deux modules Go distincts** :

| Répertoire | Module | Rôle |
|---|---|---|
| `harpocrate/` | `github.com/gaelgael5/bento-harpocrate` | Addon Bento (à déployer) |
| `harpocrate-go-sdk-0.1.0/` | `github.com/gaelgael5/harpocrate-sdk-go` | SDK Harpocrate (embarqué localement) |

Le SDK est hébergé localement mais référencé comme dépendance externe (`go get` ou `replace` directive si besoin).

### Fichiers de l'addon (`harpocrate/`)

| Fichier | Rôle |
|---|---|
| `register.go` | `init()` unique : enregistre le cache resource + la fonction Bloblang |
| `connections.go` | `connection` (VaultClient + cache TTL) et `registry` (singleton par nom de connexion) |
| `cache.go` | Cache resource `harpocrate` (lecture seule, implémente `service.Cache`) |
| `function.go` | Fonction Bloblang `vault(conn, path)` avec timeout 10 s |
| `main.go` | Distribution exemple (blank import + `service.RunCLI`) |

**Contrainte active : aucun fichier ne doit dépasser 300 lignes** (NFR-04 du PRD).

### Deux mécanismes d'intégration

```
┌─────────────────────────┐   ┌──────────────────────────────────────────┐
│  Cache resource YAML    │   │  Fonction Bloblang                        │
│                         │   │                                           │
│  cache_resources:       │   │  ${! vault("notif-api", "/token") }       │
│    - label: vault       │   │                                           │
│      harpocrate:        │   │  Config via env vars :                    │
│        base_url: ...    │   │  HARPOCRATE__NOTIF_API__TOKEN             │
│        token: ...       │   │  HARPOCRATE__NOTIF_API__URL               │
│        default_ttl: 5m  │   │  HARPOCRATE__NOTIF_API__TTL               │
└─────────────────────────┘   └──────────────────────────────────────────┘
         │                                      │
         └──────────────┬───────────────────────┘
                        ▼
              connection.get(path, ctx)
                        │
              VaultClient.GetSecret()
                        │
              AES-256-GCM decrypt (local)
```

Les deux mécanismes coexistent car Bloblang est isolé des ressources Bento : la fonction `vault()` accède au coffre via variables d'environnement, sans pouvoir référencer un cache resource déclaré en YAML.

### Flux de résolution d'un secret

1. Parse token `hrpv_*` → extrait `dkey` (clé de déchiffrement)
2. `GET /wallet-id` → identifiant du wallet
3. `GET /my-api-key-grant` → wallet key chiffrée → déchiffre avec `dkey`
4. Si path contient `/` : liste les secrets du parent → trouve l'UUID → `GET /secrets/by-id/<uuid>`
5. Sinon : `GET /secrets/<name>` direct
6. Déchiffre la valeur avec la wallet key (AES-256-GCM : `nonce(12) || ciphertext || tag(16)`)
7. Met en cache avec expiry = `now + TTL`

### Cache TTL et rotation

Le cache TTL sert de mécanisme de **rotation** : à l'expiry, le prochain appel re-fetch la valeur depuis le coffre, qui peut avoir changé. Il n'y a pas de rotation sub-TTL. Le TTL par défaut est 5 minutes.

### Invariants de sécurité

- **Fail-closed** : toute erreur de résolution propage l'erreur en amont (dead-letter), jamais de valeur vide silencieuse.
- **Token depuis env** : le champ `token` du cache resource est marqué `Secret()` (Bento le scrub des exports de config). Pour la fonction, le token vient exclusivement de l'env.
- **Zéro-connaissance** : le serveur Harpocrate ne voit que du ciphertext. Le déchiffrement se fait entièrement dans le SDK, côté client.

### Normalisation des noms de connexion (registry)

Le nom de connexion `notif-api` devient `NOTIF_API` avant d'interroger l'environnement : passage en majuscules, remplacement de `-` et `.` par `_`. Variable construite : `HARPOCRATE__NOTIF_API__TOKEN`.

---

## SDK embarqué (`harpocrate-go-sdk-0.1.0/`)

Ne pas modifier ce répertoire directement sauf évolution planifiée du SDK. Il sera publié séparément. Les fichiers clés sont :

- `client.go` — `VaultClient` : flux d'authentification et résolution de secrets
- `crypto.go` — AES-256-GCM (nonce prepend)
- `token.go` — parsing et validation du format `hrpv_*`
- `errors.go` — types d'erreurs typés (`SecretNotFoundError`, `InvalidTokenError`, etc.)

---

## Test Harness (`internals/vault.go`)

`testvault.Fake` forge des tokens `hrpv_*` valides et sert des fixtures chiffrées en mémoire. Il expose un `ValueHits` counter pour vérifier qu'un secret n'est fetchés qu'une seule fois (validation du cache). Utiliser `httptest.NewServer(fake)` pour l'instancier dans les tests.

---

## État du projet (epics PRD)

| Epic | Statut |
|---|---|
| Epic 1 — Fondation + test harness | ✅ Complet |
| Epic 2 — Résolution runtime (cache + function + Docker) | ✅ Complet |
| Epic 3 — Validation intégration (docker compose + CI) | ⚠️ Non implémenté |
| Epic 4 — Docs, observabilité, LESSONS.md | ⚠️ Partiel |

Hors scope MVP : résolution au niveau config, rotation sub-TTL, opérations d'écriture sur le coffre.
