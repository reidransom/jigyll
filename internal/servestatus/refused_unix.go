//go:build !windows

package servestatus

import "syscall"

const connectionRefused = syscall.ECONNREFUSED
