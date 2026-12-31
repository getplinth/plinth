package store

import (
	"context"
	"time"
)

// APIKey is a key another system signs requests with. The key itself is shown
// once when it is made; only its hash is stored.
type APIKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
}

// AuthSourceAPIKey marks the account behind an API key.
const AuthSourceAPIKey = "api_key"

const apiKeyCols = `id::text, name, created_at, expires_at, last_used_at, revoked_at`

// CreateAPIKey stores a new key and the account it acts as. A name already
// used, even by a revoked key, is ErrConflict.
func (s *Store) CreateAPIKey(ctx context.Context, actor, name string, hash []byte, expires time.Time) (APIKey, error) {
	var k APIKey
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return k, err
	}
	defer tx.Rollback(ctx)
	// The account's address has no "@", so a key is never e-mailed and never
	// matches a developer. Its role lets it request for others; which routes it
	// may call is limited by the API.
	var userID string
	if err := tx.QueryRow(ctx, `WITH n AS (SELECT gen_random_uuid() AS id)
		INSERT INTO users (id, oidc_sub, email, email_verified, role, auth_source)
		SELECT id, 'apikey:' || id, 'API key ' || $1, false, 'engineer', 'api_key' FROM n RETURNING id::text`, name).Scan(&userID); err != nil {
		return k, mapErr(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO api_keys (user_id, name, key_hash, expires_at) VALUES ($1, $2, $3, $4) RETURNING `+apiKeyCols,
		userID, name, hash, expires).Scan(&k.ID, &k.Name, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt, &k.RevokedAt); err != nil {
		return k, mapErr(err)
	}
	if err := audit(ctx, tx, actor, "api_key.create", name, map[string]any{"expires": k.ExpiresAt.UTC().Format(time.DateOnly)}); err != nil {
		return k, err
	}
	return k, tx.Commit(ctx)
}

// ListAPIKeys returns every key, revoked ones included, newest first.
func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+apiKeyCols+` FROM api_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []APIKey{}
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt, &k.RevokedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// RevokeAPIKey stops a key for good. The row stays, because requests refer to
// its account.
func (s *Store) RevokeAPIKey(ctx context.Context, actor, id string) error {
	if !isUUID(id) {
		return ErrNotFound
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var name string
	if err := tx.QueryRow(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL RETURNING name`, id).Scan(&name); err != nil {
		return mapErr(err)
	}
	if err := audit(ctx, tx, actor, "api_key.revoke", name, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// APIKeyUser returns the account a live key acts as, and notes (at most once a
// minute) that it was used. Unknown, expired and revoked keys are ErrNotFound.
func (s *Store) APIKeyUser(ctx context.Context, hash []byte) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx, `WITH hit AS (
		  UPDATE api_keys SET last_used_at = CASE WHEN last_used_at IS NULL OR last_used_at < now() - interval '1 minute' THEN now() ELSE last_used_at END
		  WHERE key_hash = $1 AND revoked_at IS NULL AND expires_at > now()
		  RETURNING user_id)
		SELECT u.id::text, u.oidc_sub, u.email, u.role, u.auth_source FROM hit JOIN users u ON u.id = hit.user_id`, hash).
		Scan(&u.ID, &u.Sub, &u.Email, &u.Role, &u.AuthSource)
	return u, mapErr(err)
}
