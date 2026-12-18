package main

import (
	"bytes"
	"log/slog"
	"os"
	"runtime/debug"
	"strconv"
)

// memLimitShare is the part of the container memory that the Go heap may
// use before the garbage collector works harder. The rest is for the
// stacks, the image buffers and the runtime.
const memLimitShare = 0.8

// cgroupLimits are the files of the container memory limit: cgroup v2, then
// cgroup v1.
var cgroupLimits = []string{
	"/sys/fs/cgroup/memory.max",
	"/sys/fs/cgroup/memory/memory.limit_in_bytes",
}

// setMemoryLimit sets the soft memory limit of the Go runtime to
// memLimitShare of the container limit, so the heap stays under the limit
// of Cloud Run. A GOMEMLIMIT in the environment wins. Without a readable
// limit it changes nothing.
func setMemoryLimit(log *slog.Logger, read func(string) ([]byte, error)) {
	if os.Getenv("GOMEMLIMIT") != "" {
		log.Info("memory limit from GOMEMLIMIT", "bytes", debug.SetMemoryLimit(-1))

		return
	}

	for _, path := range cgroupLimits {
		b, err := read(path)
		if err != nil {
			continue
		}

		n, err := strconv.ParseInt(string(bytes.TrimSpace(b)), 10, 64)
		// "max" or a huge v1 value means no limit.
		if err != nil || n <= 0 || n >= 1<<50 {
			continue
		}

		limit := int64(float64(n) * memLimitShare)
		debug.SetMemoryLimit(limit)
		log.Info("memory limit set", "bytes", limit, "container_bytes", n, "source", path)

		return
	}

	log.Info("memory limit not set: no container limit found")
}
