//go:build linux

package platform

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"strings"
	"time"
)

// ListSystemFonts returns Office compatibility fonts plus all fontconfig families installed on Linux.
func ListSystemFonts() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "fc-list", ":", "family").Output()
	if err != nil {
		return MergeAndSortFonts(nil)
	}
	var sys []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		for _, part := range strings.Split(line, ",") {
			if name := strings.TrimSpace(part); name != "" {
				sys = append(sys, name)
			}
		}
	}
	return MergeAndSortFonts(sys)
}
