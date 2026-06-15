# bento-harpocrate — Product Requirements Document (PRD)

> Document de planification au format **BMAD** (agent Product Manager).
> Emplacement : `docs/prd.md`. Étape BMAD suivante : *shard* du PRD en fichiers
> d'epic, puis le Scrum Master rédige les stories détaillées une par une.

## Change Log

| Date       | Version | Description              | Auteur |
|------------|---------|--------------------------|--------|
| 2026-06-14 | 0.1     | PRD initial (greenfield) | PM     |

---

## 1. Objectifs et contexte

### Objectifs
- Fournir un **addon Bento indépendant** qui résout des secrets depuis Harpocrate **au runtime**, avec déchiffrement zero-knowledge via le SDK Go existant.
- Offrir **deux mécanismes** d'usage : une *cache resource* `harpocrate` (config YAML) et une fonction Bloblang `vault()` (config par environnement, usage inline).
- Garantir la qualité par une **pyramide de tests** (unitaires sans réseau, intégration end-to-end via docker compose) avant toute communication.
- Être réutilisable et versionnable à part, candidat à une future collection d'addons.

### Contexte
Les intégrations de données récurrentes (lecture fichier, web service, pull externe) sont prises en charge par Bento (fork OSS de Benthos, MIT). Les secrets d'authentification doivent être résolus au plus près de l'usage sans transiter en clair dans les configs poussées. Harpocrate (vault self-hosted, zero-knowledge) dispose déjà d'un SDK Go (`github.com/gaelgael5/harpocrate-sdk-go`). Cet addon connecte les deux au niveau du moteur de données, sans toucher au cœur de Bento (modèle de distribution custom, sans fork).

---

## 2. Exigences

### Fonctionnelles (FR)
- **FR-01** : L'addon enregistre une cache resource de type `harpocrate`, en **lecture seule**.
- **FR-02** : La cache résout un secret par nom path-style et renvoie la valeur déchiffrée côté client.
- **FR-03** : L'addon enregistre une fonction Bloblang `vault(conn, path)`.
- **FR-04** : Les connexions de la fonction sont configurées par variables d'environnement `HARPOCRATE__<CONN>__TOKEN`, `__URL`, `__TTL` (optionnel).
- **FR-05** : Les valeurs résolues sont mises en cache par connexion avec un TTL ; l'expiration déclenche un re-fetch (prise en charge de la rotation).
- **FR-06** : En cas d'échec de résolution (vault indisponible, secret absent), la résolution renvoie une **erreur** (fail-closed), jamais une valeur vide.
- **FR-07** : Le champ de config `token` est marqué **secret** (scrubbing à l'export).
- **FR-08** : Une distribution d'exemple bundle l'addon + tous les composants standard, et produit une image Docker.
- **FR-09** : Un harnais d'intégration (docker compose) lance une vraie distribution Bento avec l'addon contre un mock Harpocrate et vérifie la résolution bout-en-bout.

### Non-fonctionnelles (NFR)
- **NFR-01** : Zero-knowledge — le serveur Harpocrate ne voit jamais les valeurs en clair (délégué au SDK).
- **NFR-02** : Les tests unitaires tournent sans réseau ni dépendance externe (faux serveur en process), adaptés à la CI.
- **NFR-03** : Concurrency-safe (Bento traite les messages sur plusieurs goroutines).
- **NFR-04** : Fichiers < 300 lignes ; Go 1.22+ ; licence MIT.
- **NFR-05** : Aucune valeur de secret ni token dans les logs.
- **NFR-06** : Chaque appel `vault()` se résout dans un timeout borné (10 s).

---

## 3. Périmètre MVP

**Dans le périmètre :** Epics 1 à 3 (résolution runtime + tests + intégration) et Epic 4 (doc/durcissement interne).

**Hors périmètre :**
- Hook de résolution *config-level* `${vault://}` au chargement (assuré par le control plane qui pré-résout avant le POST).
- Rotation à chaud au-delà du TTL (manque amont #230).
- Opérations d'écriture vers le vault depuis Bento.
- Contribution upstream / publication publique.

---

## 4. Liste des epics

1. **Epic 1 — Fondation du module et socle de test.** Module qui compile + wrapper client (connexion + cache TTL) + faux Harpocrate, prouvés par des tests unitaires verts.
2. **Epic 2 — Résolution runtime (deux mécanismes).** Cache resource `harpocrate` + fonction Bloblang `vault()` + enregistrement + distribution d'exemple.
3. **Epic 3 — Validation d'intégration bout-en-bout.** docker compose (vraie distribution Bento + mock Harpocrate) + assertion smoke + CI.
4. **Epic 4 — Documentation et durcissement (interne).** README d'usage, observabilité, LESSONS.md — toujours sans communication publique.

> Séquencement : chaque epic livre un incrément testable. Les tests d'un epic passent avant d'attaquer le suivant.

---

## 5. Détail des epics

### Epic 1 — Fondation du module et socle de test
*Objectif : un module Go structuré, le wrapper de résolution, et un faux Harpocrate, le tout validé par des tests unitaires.*

#### Story 1.1 — Initialiser le module et le dépôt
**En tant que** mainteneur, **je veux** un module Go structuré avec sa CI, **afin de** bâtir l'addon sur des bases propres.

Critères d'acceptation
1. **Étant donné** un dépôt vide, **quand** j'initialise le module, **alors** `go.mod` déclare `github.com/gaelgael5/bento-harpocrate` (Go 1.22+) avec les dépendances `warpstreamlabs/bento` et `gaelgael5/harpocrate-sdk-go`.
2. **Étant donné** la structure cible, **alors** les dossiers `harpocrate/`, `internal/testvault/`, `example/` existent et `go build ./...` passe.
3. **Étant donné** le dépôt, **alors** la branche de travail est `dev` et un workflow CI exécute `go test ./...` au push.

Dépendances : —

#### Story 1.2 — Faux Harpocrate partagé (`internal/testvault`)
**En tant que** testeur, **je veux** un faux serveur Harpocrate qui forge un token valide et sert des fixtures chiffrées, **afin de** tester sans dépendance externe.

Critères d'acceptation
1. **Étant donné** une map de secrets en clair, **quand** je crée un `Fake`, **alors** il expose un token `hrpv_*` parsable par le SDK.
2. **Étant donné** une requête de grant, **alors** la wallet key est chiffrée AES-256-GCM (`nonce||ct||tag`) avec la dkey du token.
3. **Étant donné** une requête de secret (nom plat ou path-style), **alors** la valeur est chiffrée avec la wallet key et déchiffrable par le SDK.
4. **Étant donné** des lectures de valeur, **alors** un compteur `ValueHits` les comptabilise.

Dépendances : 1.1

#### Story 1.3 — Connexion + cache TTL + tests unitaires
**En tant que** mainteneur, **je veux** une connexion qui résout et cache les secrets avec un TTL, **afin de** garantir le round-trip crypto et le cache.

Critères d'acceptation
1. **Étant donné** un faux vault, **quand** je résous un secret, **alors** la valeur déchiffrée correspond au clair (round-trip complet : token → wallet-id → grant → valeur).
2. **Étant donné** une 2ᵉ résolution avant expiration du TTL, **alors** aucun fetch de valeur supplémentaire (`ValueHits == 1`).
3. **Étant donné** un secret absent, **quand** je résous, **alors** une erreur est renvoyée (fail-closed).
4. **Étant donné** une connexion non configurée, **alors** la résolution renvoie une erreur explicite.
5. **Alors** `go test ./...` est vert.

Dépendances : 1.2

---

### Epic 2 — Résolution runtime (deux mécanismes)
*Objectif : l'import du package enregistre une cache resource et une fonction Bloblang, configurables et utilisables dans une distribution.*

#### Story 2.1 — Cache resource `harpocrate` (lecture seule)
**En tant que** intégrateur, **je veux** configurer Harpocrate en YAML via une cache resource, **afin de** résoudre des secrets de manière idiomatique.

Critères d'acceptation
1. **Étant donné** la config (`base_url`, `token`, `default_ttl`), **quand** la resource est instanciée, **alors** un client Harpocrate est créé.
2. **Étant donné** un `get` sur une clé existante, **alors** la valeur déchiffrée est renvoyée.
3. **Étant donné** une clé absente, **alors** `service.ErrKeyNotFound` est renvoyée.
4. **Étant donné** un `set` / `add` / `delete`, **alors** une erreur « read-only » est renvoyée.
5. **Étant donné** l'export de config, **alors** `token` est marqué secret et scrubbé.

Dépendances : Epic 1

#### Story 2.2 — Fonction Bloblang `vault(conn, path)`
**En tant que** intégrateur, **je veux** résoudre un secret inline dans un champ interpolé, **afin d'**injecter une auth sans étape intermédiaire.

Critères d'acceptation
1. **Étant donné** `HARPOCRATE__<CONN>__TOKEN/URL`, **quand** `vault("conn","/p")` est évalué, **alors** la valeur déchiffrée est renvoyée.
2. **Étant donné** `__TTL`, **alors** il est respecté ; sinon le TTL par défaut s'applique.
3. **Étant donné** une résolution échouée, **alors** la fonction renvoie une erreur (le mapping échoue → message en gestion d'erreur).
4. **Étant donné** un champ interpolation-aware (header HTTP), **alors** `${! vault(...) }` y fonctionne.

Dépendances : Epic 1

#### Story 2.3 — Enregistrement, distribution d'exemple, image
**En tant que** mainteneur, **je veux** que l'import enregistre les composants et qu'une distribution buildable existe, **afin de** consommer l'addon dans un vrai Bento.

Critères d'acceptation
1. **Étant donné** l'import `_ ".../harpocrate"`, **alors** l'`init()` enregistre la cache et la fonction (panique en cas de conflit de nom).
2. **Étant donné** `example/main.go`, **alors** `go build ./example` produit un binaire Bento incluant l'addon + composants standard.
3. **Étant donné** le Dockerfile, **alors** `docker build` produit une image distroless qui démarre.

Dépendances : 2.1, 2.2

---

### Epic 3 — Validation d'intégration bout-en-bout
*Objectif : prouver, hors tests unitaires, que `vault()` résout dans un vrai processus Bento.*

#### Story 3.1 — Mock Harpocrate conteneurisé
**En tant que** testeur, **je veux** un mock Harpocrate en conteneur réutilisant `internal/testvault`, **afin de** ne pas dépendre d'un vrai vault en CI.

Critères d'acceptation
1. **Étant donné** le service `mockharpocrate`, **quand** il démarre, **alors** il écrit le token forgé dans un volume partagé puis sert le faux vault sur `:8200`.

Dépendances : 1.2

#### Story 3.2 — Compose + config Bento + assertion smoke
**En tant que** mainteneur, **je veux** un compose qui lance Bento+addon contre le mock, **afin de** vérifier la résolution end-to-end.

Critères d'acceptation
1. **Étant donné** `compose up`, **alors** le service Bento lit le token du volume partagé et démarre.
2. **Étant donné** `bento.yaml` utilisant `vault("notif-api","/notif-api/token")`, **alors** la valeur attendue apparaît sur la sortie du conteneur Bento.
3. **Étant donné** le vault indisponible, **alors** Bento journalise une erreur (fail-closed), sans valeur vide.

Dépendances : Epic 2, 3.1

#### Story 3.3 — CI d'intégration
**En tant que** mainteneur, **je veux** que la CI exécute le smoke d'intégration, **afin de** bloquer toute régression avant communication.

Critères d'acceptation
1. **Étant donné** un push sur `dev`, **alors** la CI exécute les unitaires puis `compose up`, attend, et vérifie la présence de la valeur attendue dans les logs ; échoue si absente.

Dépendances : 3.2

---

### Epic 4 — Documentation et durcissement (interne)
*Objectif : prêt à l'usage interne. Toujours pas de communication publique ni de PR upstream.*

#### Story 4.1 — README d'usage
Critères d'acceptation
1. **Alors** le README documente les deux mécanismes (cache resource via processor `cache` ; fonction `vault()` via env), la convention de nommage des connexions, et des exemples YAML.

#### Story 4.2 — Observabilité et hygiène des secrets
Critères d'acceptation
1. **Alors** des métriques exposent hits/miss du cache et erreurs de résolution.
2. **Étant donné** une exécution, **alors** aucun secret ni token n'apparaît dans les logs (vérifié).

#### Story 4.3 — LESSONS.md et erreurs typées
Critères d'acceptation
1. **Alors** un `LESSONS.md` initial existe et les erreurs typées (token invalide/expiré, secret absent, déchiffrement) sont propagées sans fuite d'information sensible.

---

## 6. Questions ouvertes
- Confirmer le chemin/version exacts du module `warpstreamlabs/bento` et la présence de `service.NewStringField(...).Secret()`.
- `conn` est-il bien une **connexion nommée** (token+wallet) et non un préfixe de path dans un wallet unique ?
- Politique de TTL : valeur par défaut globale, et override par secret sensible ?
- Stratégie de rotation du **token bootstrap** lui-même (le secret zéro).
