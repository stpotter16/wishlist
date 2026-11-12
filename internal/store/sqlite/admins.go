package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/mattn/go-sqlite3"
	"github.com/stpotter16/wishlist/internal/store"
	"github.com/stpotter16/wishlist/internal/types"
)

func (s Store) GetAdminByUsername(ctx context.Context, username string) (types.Admin, error) {
	row := s.db.QueryRow(ctx,
		`SELECT id, username, password_hash, created_time, last_modified_time FROM admin WHERE username = ?`,
		username,
	)

	var a types.Admin
	var createdTime, lastModifiedTime string

	err := row.Scan(&a.ID, &a.Username, &a.PasswordHash, &createdTime, &lastModifiedTime)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return types.Admin{}, store.ErrAdminNotFound
		}
		return types.Admin{}, err
	}

	a.CreatedTime, err = parseTime(createdTime)
	if err != nil {
		return types.Admin{}, err
	}

	a.LastModifiedTime, err = parseTime(lastModifiedTime)
	if err != nil {
		return types.Admin{}, err
	}

	return a, nil
}

func (s Store) CreateAdmin(ctx context.Context, username, passwordHash string) error {
	now := formatTime(time.Now().UTC())

	_, err := s.db.Exec(ctx,
		`INSERT INTO admin (username, password_hash, created_time, last_modified_time) VALUES (?, ?, ?, ?)`,
		username, passwordHash, now, now,
	)
	var sqliteErr sqlite3.Error
	if errors.As(err, &sqliteErr) && sqliteErr.ExtendedCode == sqlite3.ErrConstraintUnique {
		return store.ErrAdminExists
	}
	return err
}

// SetAdminPassword replaces an admin's password hash and deletes the admin's
// sessions, so a password change logs the admin out everywhere. It returns
// store.ErrAdminNotFound if no admin has the username.
//
// Sessions store their value as the JSON that internal/handlers/sessions
// serializes, so this matches the admin by its "userid" field.
func (s Store) SetAdminPassword(ctx context.Context, username, passwordHash string) error {
	now := formatTime(time.Now().UTC())

	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var id int
		err := tx.QueryRowContext(ctx,
			`UPDATE admin SET password_hash = ?, last_modified_time = ? WHERE username = ? RETURNING id`,
			passwordHash, now, username,
		).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrAdminNotFound
		}
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx,
			`DELETE FROM session WHERE json_extract(CAST(value AS TEXT), '$.userid') = ?`,
			id,
		)
		return err
	})
}
