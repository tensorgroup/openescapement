//go:build !windows

package esc

import "syscall"

// noFollow makes an open fail on a symlink at the final path element.
const noFollow = syscall.O_NOFOLLOW
