//go:build !windows

package stock

func isLocked(error) bool { return false }
