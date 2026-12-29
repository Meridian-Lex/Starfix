//go:build !windows

package hook

import (
	"fmt"
	"os"
	"syscall"
)

// ralphEpochToken identifies the current RALPH-LOOP.lock file by inode and mtime, so that two lock files written within
// one mtime step still differ. Without an inode it is the mtime alone.
func ralphEpochToken(info os.FileInfo) string {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return fmt.Sprintf("%d:%d", st.Ino, info.ModTime().UnixNano())
	}
	return fmt.Sprintf("mtime:%d", info.ModTime().UnixNano())
}
