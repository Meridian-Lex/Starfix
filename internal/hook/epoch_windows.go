package hook

import (
	"fmt"
	"os"
)

// ralphEpochToken identifies the current RALPH-LOOP.lock file by its mtime; Windows gives no inode through FileInfo.
func ralphEpochToken(info os.FileInfo) string {
	return fmt.Sprintf("mtime:%d", info.ModTime().UnixNano())
}
