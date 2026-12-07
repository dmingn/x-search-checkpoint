// Package version is the build version shown in the UI.
package version

import "runtime/debug"

// version is set with -X at build time. An empty value means a local build.
var version string

func String() string {
	if version != "" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "devel"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "devel"
}
