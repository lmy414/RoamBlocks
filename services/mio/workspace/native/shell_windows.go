package main

import (
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

var reserved = regexp.MustCompile("(?i)^(con|prn|aux|nul|clock[$]|com[0-9¹²³]|lpt[0-9¹²³]|conin[$]|conout[$]|credentials?|secrets?)([.]|$)|[.](pem|key|pfx|p12|kdbx)$")

func allowed(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ") &&
		!strings.ContainsAny(name, "<>:\"\\|?*~/") && !strings.ContainsFunc(name, unicode.IsControl) &&
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.Is(unicode.Cf, r) }) && !reserved.MatchString(name)
}

func inspect(root *os.Root, name string) (*os.File, bool) {
	if name != "." {
		current := "."
		for _, part := range strings.Split(name, "/") {
			if !allowed(part) {
				return nil, false
			}
			current = path.Join(current, part)
			info, err := root.Lstat(current)
			if err != nil || info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
				return nil, false
			}
		}
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, false
	}
	var info syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info) != nil ||
		info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 ||
		(info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 && info.NumberOfLinks != 1) {
		file.Close()
		return nil, false
	}
	return file, true
}

func size() {
	var info struct {
		buffer, cursor [2]int16
		attributes     uint16
		rect           [4]int16
		max            [2]int16
	}
	ok, _, _ := kernel.NewProc("GetConsoleScreenBufferInfo").Call(os.Stdout.Fd(), uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		fmt.Println("unavailable")
		return
	}
	fmt.Printf("%dx%d\n", info.rect[2]-info.rect[0]+1, info.rect[3]-info.rect[1]+1)
}

func show(file *os.File, list bool) {
	stat, err := file.Stat()
	if err != nil || stat.IsDir() != list {
		fmt.Println("unavailable")
		return
	}
	if list {
		entries, err := file.ReadDir(1025)
		if (err != nil && err != io.EOF) || len(entries) > 1024 {
			fmt.Println("limit")
			return
		}
		for _, e := range entries {
			if allowed(e.Name()) && e.Type()&os.ModeSymlink == 0 {
				fmt.Println(e.Name())
			}
		}
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, 65537))
	if err != nil || len(data) > 65536 || !utf8.Valid(data) {
		fmt.Println("unavailable")
		return
	}
	for _, r := range string(data) {
		if unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t' {
			fmt.Println("unavailable")
			return
		}
	}
	fmt.Println(string(data))
}

func work(root *os.Root, cwd, command, arg string) string {
	if command == "cd" && (arg == "/" || arg == "") {
		return "."
	}
	name := cwd
	if arg == ".." && command == "cd" {
		return path.Dir(cwd)
	}
	if arg != "" && arg != "." {
		for _, part := range strings.Split(arg, "/") {
			if !allowed(part) {
				fmt.Println("denied")
				return cwd
			}
		}
		name = path.Join(cwd, arg)
	}
	file, ok := inspect(root, name)
	if !ok {
		fmt.Println("denied")
		return cwd
	}
	defer file.Close()
	if command == "cd" {
		if stat, err := file.Stat(); err == nil && stat.IsDir() {
			return name
		}
		fmt.Println("unavailable")
	} else {
		show(file, command == "ls")
	}
	return cwd
}

func consoleFile(name string) (*os.File, error) {
	handle, err := syscall.CreateFile(syscall.StringToUTF16Ptr(name), syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(handle), name), nil
}

func shell() int {
	in, err := consoleFile("CONIN$")
	if err != nil {
		return 1
	}
	defer in.Close()
	out, err := consoleFile("CONOUT$")
	if err != nil {
		return 1
	}
	defer out.Close()
	os.Stdin, os.Stdout = in, out
	root, err := os.OpenRoot(".")
	if err != nil {
		fmt.Println("root unavailable")
		return 1
	}
	defer root.Close()
	// Preserve line editing and echo. Ctrl+C is input, never a signal to the host.
	if ok, _, _ := kernel.NewProc("SetConsoleMode").Call(os.Stdin.Fd(), 6); ok == 0 {
		fmt.Println("mode unavailable")
		return 1
	}
	var line [8192]uint16
	cwd := "."
	for {
		fmt.Print("mio> ")
		var count uint32
		if err := syscall.ReadConsole(syscall.Handle(in.Fd()), &line[0], uint32(len(line)), &count, nil); err != nil || count == 0 {
			return 0
		}
		command, arg, _ := strings.Cut(strings.TrimSpace(string(utf16.Decode(line[:count]))), " ")
		arg = strings.TrimSpace(arg)
		switch command {
		case "exit":
			return 0
		case "help":
			fmt.Println("pwd ls cd cat echo size clear help exit")
		case "size":
			size()
		case "clear":
			fmt.Print("\x1b[2J\x1b[H")
		case "echo":
			fmt.Println(strings.Map(func(r rune) rune {
				if unicode.IsControl(r) {
					return -1
				}
				return r
			}, arg))
		case "pwd":
			if cwd == "." {
				fmt.Println("/")
			} else {
				fmt.Println("/" + cwd)
			}
		case "ls", "cd", "cat":
			cwd = work(root, cwd, command, arg)
		case "":
		default:
			fmt.Println("unsupported")
		}
	}
}
