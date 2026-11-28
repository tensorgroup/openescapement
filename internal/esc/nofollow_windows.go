//go:build windows

package esc

// noFollow is zero on Windows, which has no O_NOFOLLOW. OpenAppend's Lstat
// check is the guard there.
const noFollow = 0
