// Package version reports which build of kartographer is running.
package version

import "runtime/debug"

// String is the module version that go install recorded, such as "v0.3.0", or
// "devel" for a build that has none.
func String() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "devel"
	}
	return info.Main.Version
}
