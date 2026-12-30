package main

import (
	"cmp"
	"runtime/debug"
)

// version is set by build.sh.
var version string

func appVersion() string {
	if version == "" {
		// Go records one by itself when it builds from a Git checkout.
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "(devel)" {
			version = info.Main.Version
		}
	}
	return cmp.Or(version, "dev")
}
