package main

import (
	"os"
	"syscall"
)

// A hard link can otherwise alias a file in a project even when its local
// transfer path resolves outside every project root.
func liveFilesSingleLink(file *os.File) bool {
	var info syscall.ByHandleFileInformation
	return syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info) == nil && info.NumberOfLinks == 1
}
