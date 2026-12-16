package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
	"time"

	"github.com/retransmit/kite/internal/hub"
	"github.com/retransmit/kite/internal/protocol"
)

const userUsage = `usage: kite-hub user <command> [-db path] ...
  add [-admin] <name>       create an account and print its password
  list                      list accounts
  remove <name>             delete an account and sign it out everywhere
  reset-password <name>     print a new password and sign the account out`

// runUser manages accounts in the hub's database. It works while the hub
// runs; changes apply on the hub's next request.
func runUser(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, userUsage)
		return 2
	}
	cmd := args[0]
	fs := flag.NewFlagSet("user "+cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	db := fs.String("db", envOr("DB_PATH", "kite.db"), "SQLite database path")
	admin := fs.Bool("admin", false, "make the account an admin (add only)")
	// Flags may come before or after the name (Go's flag package stops at
	// the first plain argument, so keep parsing what follows it).
	var pos []string
	rest := args[1:]
	for {
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		rest = fs.Args()[1:]
	}
	wantName := cmd != "list"
	switch cmd {
	case "add", "list", "remove", "reset-password":
	default:
		fmt.Fprintln(stderr, userUsage)
		return 2
	}
	if (wantName && len(pos) != 1) || (!wantName && len(pos) != 0) || (*admin && cmd != "add") {
		fmt.Fprintln(stderr, userUsage)
		return 2
	}
	var name string
	if wantName {
		name = pos[0]
	}
	if wantName && !protocol.ValidMachineName(name) {
		fmt.Fprintf(stderr, "invalid name %q (letters, digits, '.', '_', '-', starting with a letter or digit; max 64)\n", name)
		return 2
	}

	st, err := hub.OpenStore(*db)
	if err != nil {
		fmt.Fprintln(stderr, "kite-hub:", err)
		return 1
	}
	defer st.Close()
	ctx := context.Background()
	fail := func(err error) int {
		fmt.Fprintln(stderr, "kite-hub:", err)
		return 1
	}

	switch cmd {
	case "add":
		role := hub.RoleMember
		if *admin {
			role = hub.RoleAdmin
		}
		pw := hub.GeneratePassword()
		hash, err := hub.HashPassword(pw)
		if err != nil {
			return fail(err)
		}
		if _, err := st.CreateUser(ctx, name, role, hash, time.Now()); err != nil {
			return fail(err)
		}
		fmt.Fprintf(stdout, "created %s (%s)\npassword: %s\n", name, role, pw)
	case "list":
		users, err := st.Users(ctx)
		if err != nil {
			return fail(err)
		}
		tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tROLE\tCREATED\tLAST SIGN-IN")
		for _, u := range users {
			last := "never"
			if !u.LastLogin.IsZero() {
				last = u.LastLogin.Local().Format("2006-01-02 15:04")
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", u.Name, u.Role, u.Created.Local().Format("2006-01-02"), last)
		}
		tw.Flush()
	case "remove":
		if err := st.DeleteUser(ctx, name); err != nil {
			if errors.Is(err, hub.ErrNoUser) {
				return fail(fmt.Errorf("no user named %s", name))
			}
			return fail(err)
		}
		fmt.Fprintf(stdout, "removed %s\n", name)
	case "reset-password":
		u, _, err := st.UserByName(ctx, name)
		if err != nil {
			if errors.Is(err, hub.ErrNoUser) {
				return fail(fmt.Errorf("no user named %s", name))
			}
			return fail(err)
		}
		pw := hub.GeneratePassword()
		hash, err := hub.HashPassword(pw)
		if err != nil {
			return fail(err)
		}
		if err := st.SetPassword(ctx, u.ID, hash); err != nil {
			return fail(err)
		}
		if err := st.DeleteUserSessions(ctx, u.ID, nil); err != nil {
			return fail(err)
		}
		fmt.Fprintf(stdout, "password: %s\n", pw)
	}
	return 0
}
