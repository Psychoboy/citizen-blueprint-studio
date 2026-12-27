//go:build !windows

package gamelog

import "os"

func open(path string) (*os.File, error) { return os.Open(path) }
