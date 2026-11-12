package sqlite_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stpotter16/wishlist/internal/store"
)

func TestCreateAdmin(t *testing.T) {
	for _, tt := range []struct {
		explanation      string
		existingUsername string
		newUsername      string
		errExpected      error
	}{
		{
			"new username is created",
			"alice",
			"bob",
			nil,
		},
		{
			"duplicate username is rejected",
			"alice",
			"alice",
			store.ErrAdminExists,
		},
	} {
		t.Run(tt.explanation, func(t *testing.T) {
			s, _ := newTestStore(t)
			ctx := context.Background()

			if err := s.CreateAdmin(ctx, tt.existingUsername, "dummy-hash"); err != nil {
				t.Fatalf("CreateAdmin(%q): %v", tt.existingUsername, err)
			}

			err := s.CreateAdmin(ctx, tt.newUsername, "dummy-hash")
			if got, want := err, tt.errExpected; got != want {
				t.Fatalf("err=%v, want=%v", got, want)
			}
		})
	}
}

func TestGetAdminByUsername(t *testing.T) {
	s, _ := newTestStore(t)
	ctx := context.Background()

	if err := s.CreateAdmin(ctx, "alice", "alice-hash"); err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	admin, err := s.GetAdminByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetAdminByUsername: %v", err)
	}
	if got, want := admin.PasswordHash, "alice-hash"; got != want {
		t.Errorf("PasswordHash=%q, want=%q", got, want)
	}

	if _, err := s.GetAdminByUsername(ctx, "nobody"); err != store.ErrAdminNotFound {
		t.Errorf("err=%v, want=%v", err, store.ErrAdminNotFound)
	}
}

func TestSetAdminPassword(t *testing.T) {
	s, d := newTestStore(t)
	ctx := context.Background()

	for _, username := range []string{"alice", "bob"} {
		if err := s.CreateAdmin(ctx, username, username+"-hash"); err != nil {
			t.Fatalf("CreateAdmin(%q): %v", username, err)
		}
	}
	alice, err := s.GetAdminByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetAdminByUsername(alice): %v", err)
	}
	bob, err := s.GetAdminByUsername(ctx, "bob")
	if err != nil {
		t.Fatalf("GetAdminByUsername(bob): %v", err)
	}

	// Sessions hold the JSON that internal/handlers/sessions serializes.
	for _, session := range []struct {
		key    string
		userID int
	}{
		{"alice-laptop", alice.ID},
		{"alice-phone", alice.ID},
		{"bob-laptop", bob.ID},
	} {
		value := fmt.Sprintf(`{"id":%q,"userid":%d}`+"\n", session.key, session.userID)
		if _, err := d.Exec(ctx,
			`INSERT INTO session (session_key, value, expires_at) VALUES (?, ?, ?)`,
			session.key, []byte(value), "2999-01-01T00:00:00Z",
		); err != nil {
			t.Fatalf("insert session %q: %v", session.key, err)
		}
	}

	if err := s.SetAdminPassword(ctx, "alice", "new-hash"); err != nil {
		t.Fatalf("SetAdminPassword: %v", err)
	}

	alice, err = s.GetAdminByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("GetAdminByUsername(alice): %v", err)
	}
	if got, want := alice.PasswordHash, "new-hash"; got != want {
		t.Errorf("alice PasswordHash=%q, want=%q", got, want)
	}
	bob, err = s.GetAdminByUsername(ctx, "bob")
	if err != nil {
		t.Fatalf("GetAdminByUsername(bob): %v", err)
	}
	if got, want := bob.PasswordHash, "bob-hash"; got != want {
		t.Errorf("bob PasswordHash=%q, want=%q", got, want)
	}

	rows, err := d.Query(ctx, `SELECT session_key FROM session ORDER BY session_key`)
	if err != nil {
		t.Fatalf("query sessions: %v", err)
	}
	defer rows.Close()
	var remaining []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatalf("scan session: %v", err)
		}
		remaining = append(remaining, key)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if got, want := strings.Join(remaining, ","), "bob-laptop"; got != want {
		t.Errorf("remaining sessions=%q, want=%q", got, want)
	}
}

func TestSetAdminPasswordUnknownAdmin(t *testing.T) {
	s, _ := newTestStore(t)

	err := s.SetAdminPassword(context.Background(), "nobody", "new-hash")
	if got, want := err, store.ErrAdminNotFound; got != want {
		t.Fatalf("err=%v, want=%v", got, want)
	}
}
