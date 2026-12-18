package main

import (
	"errors"
	"io"
	"log/slog"
	"runtime/debug"
	"testing"
)

// TestSetMemoryLimit checks the soft memory limit from the cgroup files:
// 80% of a v2 limit, a v1 limit when v2 has none, and no change for "max".
func TestSetMemoryLimit(t *testing.T) {
	t.Setenv("GOMEMLIMIT", "")

	before := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(before) })

	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	for name, tc := range map[string]struct {
		files map[string]string
		want  int64
	}{
		"v2":      {map[string]string{cgroupLimits[0]: "2147483648\n"}, 1717986918},
		"v1":      {map[string]string{cgroupLimits[1]: "536870912\n"}, 429496729},
		"no max":  {map[string]string{cgroupLimits[0]: "max\n"}, before},
		"nothing": {map[string]string{}, before},
	} {
		debug.SetMemoryLimit(before)

		setMemoryLimit(log, func(path string) ([]byte, error) {
			if s, ok := tc.files[path]; ok {
				return []byte(s), nil
			}

			return nil, errors.New("no file")
		})

		if got := debug.SetMemoryLimit(-1); got != tc.want {
			t.Errorf("%s: limit %d, want %d", name, got, tc.want)
		}
	}
}
