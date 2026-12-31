//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !windows

package mavenexec

import (
	"context"
	"fmt"
)

func acquireLease(context.Context, string) (func() error, error) {
	return nil, fmt.Errorf("Maven resource leases are unsupported on this platform")
}
