//go:build darwin

package docker

import (
	"strconv"
	"strings"
	"time"
)

// Docker prints sizes for people: "72.9MB", "2.955GB (99%)",
// "12.3kB (virtual 45MB)", "1e+03kB", "N/A". The units are decimal.
var units = []struct {
	suffix string
	factor float64
}{
	{"kB", 1e3}, {"MB", 1e6}, {"GB", 1e9}, {"TB", 1e12}, {"PB", 1e15}, {"B", 1},
}

// parseSize reads the first size in s. What is not a size is zero.
func parseSize(s string) int64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	for _, u := range units {
		num, ok := strings.CutSuffix(f[0], u.suffix)
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(num, 64)
		if err != nil || v < 0 {
			return 0
		}
		return int64(v * u.factor)
	}
	return 0
}

// parseCount reads a number Docker printed as text. "N/A" is -1: not known.
func parseCount(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return -1
	}
	return n
}

// parseTime reads "2026-11-21 15:06:15 +0400 +04". The zone name at the end
// is dropped: the offset before it says the same.
func parseTime(s string) time.Time {
	f := strings.Fields(s)
	if len(f) < 3 {
		return time.Time{}
	}
	t, err := time.Parse("2006-01-02 15:04:05 -0700", strings.Join(f[:3], " "))
	if err != nil {
		return time.Time{}
	}
	return t
}
