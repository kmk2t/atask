package cli

import "runtime/debug"

// buildVersion is the version atask prints. A build with -ldflags (make build,
// make install) sets Version and that is used as it is. A build without it
// (go install github.com/kmk2t/atask/cmd/atask@v0.1.2) falls back to the
// module version the Go toolchain recorded in the binary.
func buildVersion() string {
	if Version != "dev" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		return moduleVersion(info.Main.Version, Version)
	}
	return Version
}

// moduleVersion is the main module's version from the build info, or fallback
// when there is none (an empty string or "(devel)", as in go run and go test).
func moduleVersion(v, fallback string) string {
	if v == "" || v == "(devel)" {
		return fallback
	}
	return v
}
