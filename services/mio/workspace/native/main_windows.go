package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")
var createConsole = kernel.NewProc("CreatePseudoConsole")
var resizeConsole = kernel.NewProc("ResizePseudoConsole")
var closeConsole = kernel.NewProc("ClosePseudoConsole")
var initAttrs = kernel.NewProc("InitializeProcThreadAttributeList")
var updateAttrs = kernel.NewProc("UpdateProcThreadAttribute")
var deleteAttrs = kernel.NewProc("DeleteProcThreadAttributeList")

type command struct {
	Type       string
	Cols, Rows int
	Text       string
}

func (c command) size() uintptr {
	if c.Cols < 10 || c.Cols > 400 || c.Rows < 2 || c.Rows > 200 {
		return 0
	}
	return uintptr(c.Cols | c.Rows<<16)
}

func start(console uintptr) (syscall.Handle, error) {
	var bytes uintptr
	initAttrs.Call(0, 1, 0, uintptr(unsafe.Pointer(&bytes)))
	if bytes == 0 || bytes > 65536 {
		return 0, syscall.EINVAL
	}
	storage := make([]byte, bytes)
	attrs := unsafe.Pointer(&storage[0])
	if ok, _, err := initAttrs.Call(uintptr(attrs), 1, 0, uintptr(unsafe.Pointer(&bytes))); ok == 0 {
		return 0, err
	}
	defer deleteAttrs.Call(uintptr(attrs))
	const pseudoConsole = 0x20016
	if ok, _, err := updateAttrs.Call(uintptr(attrs), 0, pseudoConsole, console, unsafe.Sizeof(console), 0, 0); ok == 0 {
		return 0, err
	}
	startup := struct {
		syscall.StartupInfo
		attributes unsafe.Pointer
	}{attributes: attrs}
	startup.Cb = uint32(unsafe.Sizeof(startup))
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	app, err := syscall.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	line, err := syscall.UTF16PtrFromString(syscall.EscapeArg(exe) + " --console")
	if err != nil {
		return 0, err
	}
	var process syscall.ProcessInformation
	const extendedStartup = 0x80000
	err = syscall.CreateProcess(app, line, nil, nil, false, extendedStartup, nil, nil, &startup.StartupInfo, &process)
	if err != nil {
		return 0, err
	}
	syscall.CloseHandle(process.Thread)
	return process.Process, nil
}

func control(reader *bufio.Scanner, input *os.File, console uintptr) {
	defer input.Close()
	for reader.Scan() {
		var c command
		if json.Unmarshal(reader.Bytes(), &c) != nil {
			return
		}
		switch c.Type {
		case "input":
			if _, err := io.WriteString(input, c.Text); err != nil {
				return
			}
		case "resize":
			if c.size() == 0 {
				return
			}
			if hr, _, _ := resizeConsole.Call(console, c.size()); hr != 0 {
				return
			}
		default:
			return
		}
		fmt.Fprintln(os.Stderr, "ok")
	}
}

func host() int {
	reader := bufio.NewScanner(os.Stdin)
	var initial command
	if !reader.Scan() || json.Unmarshal(reader.Bytes(), &initial) != nil || initial.Type != "open" || initial.size() == 0 {
		return 1
	}
	in, write, err := os.Pipe()
	if err != nil {
		return 1
	}
	defer write.Close()
	defer in.Close()
	read, out, err := os.Pipe()
	if err != nil {
		return 1
	}
	defer read.Close()
	defer out.Close()
	var console uintptr
	hr, _, _ := createConsole.Call(initial.size(), in.Fd(), out.Fd(), 0, uintptr(unsafe.Pointer(&console)))
	if hr != 0 {
		return 1
	}
	in.Close()
	out.Close()
	drained := make(chan struct{})
	go func() {
		io.Copy(os.Stdout, read)
		close(drained)
	}()
	child, err := start(console)
	if err != nil {
		closeConsole.Call(console)
		return 1
	}
	defer syscall.CloseHandle(child)
	exited := make(chan struct{})
	go func() {
		syscall.WaitForSingleObject(child, syscall.INFINITE)
		close(exited)
	}()
	fmt.Fprintln(os.Stderr, "ok")
	stopped := make(chan struct{})
	go func() {
		control(reader, write, console)
		close(stopped)
	}()
	select {
	case <-exited:
	case <-stopped:
		syscall.TerminateProcess(child, 1)
		<-exited
	}
	closeConsole.Call(console)
	<-drained
	var code uint32
	if syscall.GetExitCodeProcess(child, &code) != nil {
		return 1
	}
	return int(code)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--pick-root" {
		os.Exit(pickRoot())
	}
	if len(os.Args) == 2 && os.Args[1] == "--console" {
		os.Exit(shell())
	}
	os.Exit(host())
}
