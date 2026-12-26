package source

import (
	"fmt"
	"strconv"
	"time"
)

// CheckUnixSkew verifies a unix-seconds timestamp header against now.
// Negative skewSeconds disables the check.
func CheckUnixSkew(headerName, raw string, skewSeconds int, now time.Time) error {
	if skewSeconds < 0 {
		return nil
	}
	if raw == "" {
		return fmt.Errorf("missing %s", headerName)
	}
	sec, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", headerName, err)
	}

	ts := time.Unix(sec, 0).UTC()
	diff := now.UTC().Sub(ts)
	if diff < 0 {
		diff = -diff
	}
	if diff > time.Duration(skewSeconds)*time.Second {
		return fmt.Errorf("timestamp outside allowed skew (%ds)", skewSeconds)
	}
	return nil
}
