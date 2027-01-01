//go:build !windows && !unix

package main

import "os"

// Without a link-count check, do not open the source for transfer.
func liveFilesSingleLink(*os.File) bool { return false }
