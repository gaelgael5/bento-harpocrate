// Package testvault est un faux serveur Harpocrate pour les tests : il forge
// un token hrpv_* valide et sert des fixtures chiffrées exactement comme le
// vrai serveur (AES-256-GCM, nonce(12)||ct||tag), de sorte que le SDK réel
// les déchiffre. Partagé entre tests unitaires et mock d'intégration.
package testvault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/google/uuid"
)

type secret struct {
	id  uuid.UUID
	val string
}

// Fake est un faux vault préchargé avec des secrets en clair.
type Fake struct {
	Token     string
	apiKeyID  uuid.UUID
	walletID  uuid.UUID
	dkey      []byte // 32, clé portée par le token
	walletKey []byte // 32
	secrets   map[string]secret

	// ValueHits compte les requêtes qui renvoient une valeur de secret
	// (by-id ou by-name) — sert à vérifier le cache TTL.
	ValueHits int64
}

// New construit un faux vault avec les secrets fournis (nom -> valeur).
func New(secrets map[string]string) *Fake {
	f := &Fake{
		apiKeyID:  uuid.New(),
		walletID:  uuid.New(),
		dkey:      randBytes(32),
		walletKey: randBytes(32),
		secrets:   map[string]secret{},
	}
	for name, val := range secrets {
		f.secrets[normalize(name)] = secret{id: uuid.New(), val: val}
	}
	f.Token = buildToken(f.apiKeyID, f.dkey)
	return f
}

// Handler renvoie le http.Handler du faux vault.
func (f *Fake) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasSuffix(p, "/wallet-id"):
			writeJSON(w, map[string]string{"wallet_id": f.walletID.String()})

		case strings.HasSuffix(p, "/my-api-key-grant"):
			writeJSON(w, map[string]string{
				"encrypted_wallet_key": b64(gcmEncrypt(f.walletKey, f.dkey)),
			})

		case strings.Contains(p, "/secrets/by-id/"):
			sid := p[strings.LastIndex(p, "/")+1:]
			for _, s := range f.secrets {
				if s.id.String() == sid {
					atomic.AddInt64(&f.ValueHits, 1)
					writeJSON(w, map[string]string{"encrypted_value": b64(gcmEncrypt([]byte(s.val), f.walletKey))})
					return
				}
			}
			http.NotFound(w, r)

		case strings.HasSuffix(p, "/secrets") && r.URL.Query().Get("path") != "":
			var out struct {
				Secrets []map[string]string `json:"secrets"`
			}
			for name, s := range f.secrets {
				out.Secrets = append(out.Secrets, map[string]string{"id": s.id.String(), "name": name})
			}
			writeJSON(w, out)

		case strings.Contains(p, "/secrets/"):
			name, _ := url.PathUnescape(p[strings.LastIndex(p, "/secrets/")+len("/secrets/"):])
			if s, ok := f.secrets[normalize(name)]; ok {
				atomic.AddInt64(&f.ValueHits, 1)
				writeJSON(w, map[string]string{"encrypted_value": b64(gcmEncrypt([]byte(s.val), f.walletKey))})
				return
			}
			http.NotFound(w, r)

		default:
			http.NotFound(w, r)
		}
	})
}

// ─── helpers ────────────────────────────────────────────────────────────

func normalize(name string) string {
	if strings.Contains(name, "/") && !strings.HasPrefix(name, "/") {
		return "/" + name
	}
	return name
}

// buildToken forge hrpv_<v>_<id_b32>_<exp_b36>_<perms_hex>_<auth>_<dkey>_<hmac>.
func buildToken(id uuid.UUID, dkey []byte) string {
	idB32 := strings.ToLower(base32.StdEncoding.EncodeToString(id[:])[:26])
	auth := base64.RawURLEncoding.EncodeToString(randBytes(32)) // 43
	dk := base64.RawURLEncoding.EncodeToString(dkey)            // 43
	hmac := base64.RawURLEncoding.EncodeToString(randBytes(16)) // 22
	return strings.Join([]string{"hrpv", "1", idB32, "0", "3f", auth, dk, hmac}, "_")
}

func gcmEncrypt(plain, key []byte) []byte {
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	nonce := randBytes(aead.NonceSize())
	return append(nonce, aead.Seal(nil, nonce, plain, nil)...)
}

func randBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
