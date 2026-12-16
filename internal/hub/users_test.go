package hub

import (
	"context"
	"errors"
	"testing"
	"time"
)

var t0Users = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func mustUser(t *testing.T, st *Store, name string, role Role) User {
	t.Helper()
	u, err := st.CreateUser(context.Background(), name, role, []byte("hash-"+name), t0Users)
	if err != nil {
		t.Fatalf("CreateUser %s: %v", name, err)
	}
	return u
}

func TestCreateAndFindUser(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	u := mustUser(t, st, "alice", RoleAdmin)
	if u.ID == 0 || u.Name != "alice" || u.Role != RoleAdmin || !u.Created.Equal(t0Users) {
		t.Fatalf("created %+v", u)
	}
	got, hash, err := st.UserByName(ctx, "ALICE")
	if err != nil {
		t.Fatalf("UserByName: %v", err)
	}
	if got.ID != u.ID || got.Name != "alice" || string(hash) != "hash-alice" || !got.LastLogin.IsZero() {
		t.Fatalf("found %+v hash %q", got, hash)
	}
	if _, _, err := st.UserByName(ctx, "bob"); !errors.Is(err, ErrNoUser) {
		t.Fatalf("missing user: %v", err)
	}
	n, err := st.CountUsers(ctx)
	if err != nil || n != 1 {
		t.Fatalf("count %d, %v", n, err)
	}
}

// Review focus 2: names differing only in case are the same account.
func TestCreateUserCaseInsensitiveDuplicate(t *testing.T) {
	st, _ := openTest(t)
	mustUser(t, st, "alice", RoleMember)
	_, err := st.CreateUser(context.Background(), "Alice", RoleMember, []byte("x"), t0Users)
	if !errors.Is(err, ErrUserExists) {
		t.Fatalf("err = %v, want ErrUserExists", err)
	}
}

func TestUsersSortedAndLastLogin(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	b := mustUser(t, st, "bob", RoleMember)
	mustUser(t, st, "alice", RoleAdmin)
	if err := st.SetLastLogin(ctx, b.ID, t0Users.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	us, err := st.Users(ctx)
	if err != nil || len(us) != 2 || us[0].Name != "alice" || us[1].Name != "bob" {
		t.Fatalf("users %+v, %v", us, err)
	}
	if !us[1].LastLogin.Equal(t0Users.Add(time.Hour)) {
		t.Fatalf("last login %v", us[1].LastLogin)
	}
}

func TestDeleteLastAdminRefused(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	mustUser(t, st, "alice", RoleAdmin)
	mustUser(t, st, "bob", RoleMember)
	if err := st.DeleteUser(ctx, "alice"); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("deleting last admin: %v", err)
	}
	if err := st.DeleteUser(ctx, "bob"); err != nil {
		t.Fatalf("deleting member: %v", err)
	}
	mustUser(t, st, "carol", RoleAdmin)
	if err := st.DeleteUser(ctx, "ALICE"); err != nil {
		t.Fatalf("deleting one of two admins: %v", err)
	}
	if err := st.DeleteUser(ctx, "nobody"); !errors.Is(err, ErrNoUser) {
		t.Fatalf("deleting missing user: %v", err)
	}
}

func TestDeleteUserEndsSessions(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	mustUser(t, st, "alice", RoleAdmin)
	b := mustUser(t, st, "bob", RoleMember)
	if err := st.CreateSession(ctx, b.ID, []byte("tok"), t0Users, t0Users.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SessionUser(ctx, []byte("tok"), t0Users); err != nil {
		t.Fatalf("session before delete: %v", err)
	}
	if err := st.DeleteUser(ctx, "bob"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SessionUser(ctx, []byte("tok"), t0Users); !errors.Is(err, ErrNoSession) {
		t.Fatalf("session after delete: %v", err)
	}
}

// Review focus 5: a session is invalid at its expiry second.
func TestSessionExpiresAtExactSecond(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	u := mustUser(t, st, "alice", RoleAdmin)
	exp := t0Users.Add(time.Hour)
	if err := st.CreateSession(ctx, u.ID, []byte("tok"), t0Users, exp); err != nil {
		t.Fatal(err)
	}
	got, sess, err := st.SessionUser(ctx, []byte("tok"), exp.Add(-time.Second))
	if err != nil || got.Name != "alice" || !sess.Expires.Equal(exp) || !sess.LastUsed.Equal(t0Users) {
		t.Fatalf("before expiry: %+v %+v %v", got, sess, err)
	}
	if _, _, err := st.SessionUser(ctx, []byte("tok"), exp); !errors.Is(err, ErrNoSession) {
		t.Fatalf("at expiry: %v", err)
	}
	if err := st.TouchSession(ctx, []byte("tok"), exp.Add(-time.Second), exp.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SessionUser(ctx, []byte("tok"), exp); err != nil {
		t.Fatalf("after touch: %v", err)
	}
	if err := st.DeleteSession(ctx, []byte("tok")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SessionUser(ctx, []byte("tok"), t0Users); !errors.Is(err, ErrNoSession) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestDeleteUserSessionsKeepsOne(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	u := mustUser(t, st, "alice", RoleAdmin)
	exp := t0Users.Add(time.Hour)
	for _, tok := range []string{"a", "b", "c"} {
		if err := st.CreateSession(ctx, u.ID, []byte(tok), t0Users, exp); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.DeleteUserSessions(ctx, u.ID, []byte("b")); err != nil {
		t.Fatal(err)
	}
	for tok, want := range map[string]bool{"a": false, "b": true, "c": false} {
		_, _, err := st.SessionUser(ctx, []byte(tok), t0Users)
		if (err == nil) != want {
			t.Fatalf("session %s alive=%v, want %v", tok, err == nil, want)
		}
	}
	if err := st.DeleteUserSessions(ctx, u.ID, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.SessionUser(ctx, []byte("b"), t0Users); !errors.Is(err, ErrNoSession) {
		t.Fatalf("kept session after ending all: %v", err)
	}
}

func TestSetPassword(t *testing.T) {
	st, _ := openTest(t)
	ctx := context.Background()
	u := mustUser(t, st, "alice", RoleAdmin)
	if err := st.SetPassword(ctx, u.ID, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if _, h, _ := st.UserByName(ctx, "alice"); string(h) != "new" {
		t.Fatalf("hash %q", h)
	}
}
