package shell

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// scanGroup reads a proc filesystem and reports whether the process group
// holds a process that is still running. A zombie is not running: it has
// ended and waits for its parent to collect it. known is false when the
// directory or one of its processes cannot be read, and the caller then has
// to assume that something is running.
func scanGroup(procDir string, pgid int) (running, known bool) {
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return false, false
	}
	seen, unread := false, false
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		data, err := os.ReadFile(filepath.Join(procDir, entry.Name(), "stat"))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue // the process ended between the listing and the read
		}
		state, group, ok := parseProcStat(string(data))
		if err != nil || !ok {
			unread = true // a process that cannot be read may be in the group
			continue
		}
		seen = true
		if group == pgid && state != 'Z' && state != 'X' {
			return true, true
		}
	}
	return false, seen && !unread
}

// parseProcStat takes the state and the process group out of a stat line:
// "pid (comm) state ppid pgrp ...". The command name can hold spaces and
// parentheses, so the fields are counted from the last closing one.
func parseProcStat(line string) (state byte, pgrp int, ok bool) {
	end := strings.LastIndexByte(line, ')')
	if end < 0 {
		return 0, 0, false
	}
	fields := strings.Fields(line[end+1:])
	if len(fields) < 3 || len(fields[0]) != 1 {
		return 0, 0, false
	}
	pgrp, err := strconv.Atoi(fields[2])
	if err != nil {
		return 0, 0, false
	}
	return fields[0][0], pgrp, true
}
