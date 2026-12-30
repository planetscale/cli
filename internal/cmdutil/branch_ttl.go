package cmdutil

import (
	"fmt"
	"time"

	ps "github.com/planetscale/cli/internal/planetscale"
)

// ParseBranchTTL parses a branch TTL duration such as "7d", or "never".
func ParseBranchTTL(flag, value string) (*ps.BranchTTL, error) {
	if value == "never" {
		return &ps.BranchTTL{Never: true}, nil
	}
	var ttl TTLFlag
	if err := ttl.Set(value); err != nil || ttl.Value < time.Hour || ttl.Value > 90*24*time.Hour {
		return nil, fmt.Errorf(`--%s must be a duration between 1h and 90d (for example 7d), or "never"`, flag)
	}
	return &ps.BranchTTL{Seconds: int(ttl.Value / time.Second)}, nil
}

// FormatBranchTTL renders a branch TTL in its largest whole unit.
func FormatBranchTTL(seconds int) string {
	n, unit := seconds, "second"
	for _, u := range []struct {
		size int
		name string
	}{{86400, "day"}, {3600, "hour"}, {60, "minute"}} {
		if seconds%u.size == 0 {
			n, unit = seconds/u.size, u.name
			break
		}
	}
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
