package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Secret is a stored secret. Value is sealed by the vault.
type Secret struct {
	Name      string
	Value     []byte
	UpdatedAt time.Time
}

// ErrSecretNotFound is returned for a secret name with no secret.
var ErrSecretNotFound = errors.New("secret not found")

// SetSecret stores sec, replacing a secret by the same name.
func (s *Store) SetSecret(ctx context.Context, sec Secret) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO secrets (name, value, updated_at) VALUES (?, ?, ?)`,
		sec.Name, sec.Value, sec.UpdatedAt.UTC().Format(timeFormat))
	return err
}

// GetSecret returns the secret called name.
func (s *Store) GetSecret(ctx context.Context, name string) (Secret, error) {
	return scanSecret(s.db.QueryRowContext(ctx, `SELECT name, value, updated_at FROM secrets WHERE name = ?`, name))
}

// ListSecrets returns all secrets by name.
func (s *Store) ListSecrets(ctx context.Context) ([]Secret, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, value, updated_at FROM secrets ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Secret
	for rows.Next() {
		sec, err := scanSecret(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, sec)
	}
	return list, rows.Err()
}

// DeleteSecret deletes the secret called name.
func (s *Store) DeleteSecret(ctx context.Context, name string) error {
	err := expectOne(s.db.ExecContext(ctx, `DELETE FROM secrets WHERE name = ?`, name))
	if errors.Is(err, ErrNotFound) {
		return ErrSecretNotFound
	}
	return err
}

func scanSecret(row interface{ Scan(...any) error }) (Secret, error) {
	var sec Secret
	var updated string
	err := row.Scan(&sec.Name, &sec.Value, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Secret{}, ErrSecretNotFound
	}
	if err != nil {
		return Secret{}, err
	}
	sec.UpdatedAt, err = time.Parse(timeFormat, updated)
	return sec, err
}
