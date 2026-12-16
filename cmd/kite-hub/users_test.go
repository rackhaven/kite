package main

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/retransmit/kite/internal/hub"
)

func runIn(t *testing.T, db string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runUser(append([]string{args[0], "-db", db}, args[1:]...), &out, &errOut)
	return code, out.String(), errOut.String()
}

func passwordFrom(t *testing.T, out string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "password: "); ok {
			return p
		}
	}
	t.Fatalf("no password in %q", out)
	return ""
}

func openDB(t *testing.T, db string) *hub.Store {
	t.Helper()
	st, err := hub.OpenStore(db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestUserAddPrintsWorkingPassword(t *testing.T) {
	db := filepath.Join(t.TempDir(), "kite.db")
	code, out, errOut := runIn(t, db, "add", "-admin", "alice")
	if code != 0 || !strings.Contains(out, "created alice (admin)") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	pw := passwordFrom(t, out)
	u, hash, err := openDB(t, db).UserByName(context.Background(), "alice")
	if err != nil || u.Role != hub.RoleAdmin || !hub.CheckPassword(hash, pw) {
		t.Fatalf("user %+v err %v, printed password does not match", u, err)
	}
	if code, out, _ := runIn(t, db, "add", "bob"); code != 0 || !strings.Contains(out, "created bob (member)") {
		t.Fatalf("member add: %d %q", code, out)
	}
}

func TestUserAddDuplicate(t *testing.T) {
	db := filepath.Join(t.TempDir(), "kite.db")
	runIn(t, db, "add", "alice")
	if code, _, errOut := runIn(t, db, "add", "ALICE"); code != 1 || !strings.Contains(errOut, "already exists") {
		t.Fatalf("duplicate: %d %q", code, errOut)
	}
}

func TestUserListNever(t *testing.T) {
	db := filepath.Join(t.TempDir(), "kite.db")
	runIn(t, db, "add", "-admin", "alice")
	code, out, _ := runIn(t, db, "list")
	if code != 0 || !strings.Contains(out, "alice") || !strings.Contains(out, "admin") || !strings.Contains(out, "never") {
		t.Fatalf("list: %d %q", code, out)
	}
}

func TestUserRemoveLastAdmin(t *testing.T) {
	db := filepath.Join(t.TempDir(), "kite.db")
	runIn(t, db, "add", "-admin", "alice")
	runIn(t, db, "add", "bob")
	if code, _, errOut := runIn(t, db, "remove", "alice"); code != 1 || !strings.Contains(errOut, "cannot remove the last admin") {
		t.Fatalf("last admin: %d %q", code, errOut)
	}
	if code, out, _ := runIn(t, db, "remove", "bob"); code != 0 || !strings.Contains(out, "removed bob") {
		t.Fatalf("remove: %d %q", code, out)
	}
	if code, _, _ := runIn(t, db, "remove", "nobody"); code != 1 {
		t.Fatalf("missing user: %d", code)
	}
}

func TestUserResetPasswordEndsSessions(t *testing.T) {
	db := filepath.Join(t.TempDir(), "kite.db")
	runIn(t, db, "add", "-admin", "alice")
	st := openDB(t, db)
	ctx := context.Background()
	u, _, _ := st.UserByName(ctx, "alice")
	now := time.Now()
	if err := st.CreateSession(ctx, u.ID, []byte("tok"), now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	code, out, _ := runIn(t, db, "reset-password", "alice")
	if code != 0 {
		t.Fatalf("reset: %d %q", code, out)
	}
	_, hash, _ := st.UserByName(ctx, "alice")
	if !hub.CheckPassword(hash, passwordFrom(t, out)) {
		t.Fatal("printed password does not match")
	}
	if _, _, err := st.SessionUser(ctx, []byte("tok"), now); !errors.Is(err, hub.ErrNoSession) {
		t.Fatalf("session survived the reset: %v", err)
	}
}

func TestUserBadName(t *testing.T) {
	db := filepath.Join(t.TempDir(), "kite.db")
	if code, _, errOut := runIn(t, db, "add", "bad name"); code != 2 || errOut == "" {
		t.Fatalf("bad name: %d %q", code, errOut)
	}
	var out, errOut bytes.Buffer
	if code := runUser(nil, &out, &errOut); code != 2 {
		t.Fatalf("no subcommand: %d", code)
	}
	if code := runUser([]string{"frobnicate"}, &out, &errOut); code != 2 {
		t.Fatalf("unknown subcommand: %d", code)
	}
}

// The documented form puts -admin after the name.
func TestUserAddAdminAfterName(t *testing.T) {
	db := filepath.Join(t.TempDir(), "kite.db")
	if code, out, errOut := runIn(t, db, "add", "alice", "-admin"); code != 0 || !strings.Contains(out, "created alice (admin)") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
}
