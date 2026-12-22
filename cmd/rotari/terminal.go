package main

import (
	"os"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// isTerminal reports whether file is a terminal. It asks the terminal driver
// for the file's termios settings, so character devices such as /dev/null are
// not mistaken for an interactive terminal.
func isTerminal(file *os.File) bool {
	conn, err := file.SyscallConn()
	if err != nil {
		return false
	}
	var termios syscall.Termios
	var errno syscall.Errno
	if err := conn.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, ioctlReadTermios, uintptr(unsafe.Pointer(&termios)))
	}); err != nil {
		return false
	}
	return errno == 0
}

// stdinIsTerminal decides whether confirmation prompts may read from stdin.
// Tests can replace this package-level hook to exercise the prompts with piped
// input.
var stdinIsTerminal = func() bool {
	return isTerminal(os.Stdin)
}

// stdoutTableWidth returns the width the list tables fit to: the columns of
// the terminal stdout is, or 0, for a full table, when stdout is not a
// terminal or its width is unknown. The terminal's own size comes first and
// COLUMNS second. Tests can replace this package-level hook to fit tables to a
// width.
var stdoutTableWidth = func() int {
	if machineCLI != nil || !isTerminal(os.Stdout) {
		return 0
	}
	return terminalWidth(os.Stdout, os.Getenv("COLUMNS"))
}

// terminalWidth asks the terminal driver for file's width, and falls back to
// columns, the COLUMNS value; it returns 0 when neither gives a width.
func terminalWidth(file *os.File, columns string) int {
	width := 0
	if conn, err := file.SyscallConn(); err == nil {
		_ = conn.Control(func(fd uintptr) {
			if size, err := unix.IoctlGetWinsize(int(fd), unix.TIOCGWINSZ); err == nil {
				width = int(size.Col)
			}
		})
	}
	if width > 0 {
		return width
	}
	if value, err := strconv.Atoi(columns); err == nil && value > 0 {
		return value
	}
	return 0
}
