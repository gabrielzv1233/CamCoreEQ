//go:build linux

package main

import (
	"errors"
	"os"
	"syscall"
)

func preserveOwner(f *os.File, info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("profile ownership unavailable")
	}
	if int(st.Uid) != os.Geteuid() {
		return errors.New("profile not owned by EQ service account; use Advanced DSP")
	}
	return f.Chown(int(st.Uid), int(st.Gid))
}
