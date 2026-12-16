package hub

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Role decides what a signed-in person may do.
type Role string

const (
	// RoleAdmin can do everything, including deleting machines.
	RoleAdmin Role = "admin"
	// RoleMember can see every machine and add machines, but not delete them.
	RoleMember Role = "member"
)

// User is one account. A zero LastLogin means the person never signed in.
type User struct {
	ID        int64
	Name      string
	Role      Role
	Created   time.Time
	LastLogin time.Time
}

// Session is the stored state of one sign-in.
type Session struct {
	LastUsed time.Time
	Expires  time.Time
}

var (
	ErrUserExists = errors.New("a user with that name already exists")
	ErrNoUser     = errors.New("no such user")
	ErrLastAdmin  = errors.New("cannot remove the last admin")
	ErrNoSession  = errors.New("no such session")
)

func unixOrZero(sec int64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

// CreateUser adds an account. Names are unique ignoring case.
func (s *Store) CreateUser(ctx context.Context, name string, role Role, hash []byte, now time.Time) (User, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO users(name, role, hash, created) VALUES(?, ?, ?, ?)`, name, string(role), hash, now.Unix())
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return User{}, ErrUserExists
		}
		return User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	return User{ID: id, Name: name, Role: role, Created: time.Unix(now.Unix(), 0).UTC()}, nil
}

const userCols = `id, name, role, created, last_login`

func scanUser(sc interface{ Scan(...any) error }, extra ...any) (User, error) {
	var u User
	var role string
	var created, last int64
	dest := append([]any{&u.ID, &u.Name, &role, &created, &last}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return User{}, err
	}
	u.Role, u.Created, u.LastLogin = Role(role), unixOrZero(created), unixOrZero(last)
	return u, nil
}

// UserByName finds an account ignoring case and returns its password hash.
func (s *Store) UserByName(ctx context.Context, name string) (User, []byte, error) {
	var hash []byte
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userCols+`, hash FROM users WHERE name = ?`, name), &hash)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, nil, ErrNoUser
	}
	return u, hash, err
}

// Users lists every account, sorted by name.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userCols+` FROM users ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CountUsers reports how many accounts exist.
func (s *Store) CountUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

// DeleteUser removes an account and all its sessions. The last admin cannot
// be removed, so the hub always has someone who can manage it.
func (s *Store) DeleteUser(ctx context.Context, name string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	var role string
	err = tx.QueryRowContext(ctx, `SELECT id, role FROM users WHERE name = ?`, name).Scan(&id, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoUser
	}
	if err != nil {
		return err
	}
	if Role(role) == RoleAdmin {
		var admins int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE role = 'admin'`).Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			return ErrLastAdmin
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// SetPassword replaces an account's password hash.
func (s *Store) SetPassword(ctx context.Context, userID int64, hash []byte) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET hash = ? WHERE id = ?`, hash, userID)
	return err
}

// SetLastLogin records a successful sign-in.
func (s *Store) SetLastLogin(ctx context.Context, userID int64, t time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE users SET last_login = ? WHERE id = ?`, t.Unix(), userID)
	return err
}

// CreateSession stores a new sign-in by the hash of its token.
func (s *Store) CreateSession(ctx context.Context, userID int64, tokenHash []byte, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, created, last_used, expires) VALUES(?, ?, ?, ?, ?)`,
		tokenHash, userID, now.Unix(), now.Unix(), expires.Unix())
	return err
}

// SessionUser returns the account behind a session that is still valid at
// now. A session is no longer valid from its expiry second on.
func (s *Store) SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (User, Session, error) {
	var used, exp int64
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT u.id, u.name, u.role, u.created, u.last_login, s.last_used, s.expires
		 FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ?`, tokenHash), &used, &exp)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, Session{}, ErrNoSession
	}
	if err != nil {
		return User{}, Session{}, err
	}
	if now.Unix() >= exp {
		return User{}, Session{}, ErrNoSession
	}
	return u, Session{LastUsed: unixOrZero(used), Expires: unixOrZero(exp)}, nil
}

// TouchSession moves a session's last use and expiry forward.
func (s *Store) TouchSession(ctx context.Context, tokenHash []byte, now, expires time.Time) error {
	_, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_used = ?, expires = ? WHERE token_hash = ?`, now.Unix(), expires.Unix(), tokenHash)
	return err
}

// DeleteSession ends one sign-in.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

// DeleteUserSessions ends every sign-in of a user except keep (nil ends all).
func (s *Store) DeleteUserSessions(ctx context.Context, userID int64, keep []byte) error {
	if keep == nil {
		keep = []byte{}
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, keep)
	return err
}
