package agent

import (
	"context"
	"os/user"
)

// CreateUsers creates the system users that are missing.
func CreateUsers(ctx context.Context, names ...string) error {
	for _, name := range names {
		if _, err := user.Lookup(name); err == nil {
			continue
		}
		if _, err := run(ctx, "", "useradd", "--system", "--user-group", "--no-create-home", "--home-dir", "/nonexistent", "--shell", "/usr/sbin/nologin", name); err != nil {
			return err
		}
	}
	return nil
}
