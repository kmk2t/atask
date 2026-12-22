module github.com/kmk2t/atask

go 1.26.0

toolchain go1.26.12

// Keep these lines in every later version: the Go proxy reads retractions from the highest
// version it knows. These versions are never made again (skip them if a minor bump ever reaches v0.1.x).
retract (
	v0.1.4 // Contains retractions only.
	v0.1.3 // Published before the version history was restarted at v0.0.1.
)

require (
	github.com/BurntSushi/toml v1.6.0
	modernc.org/sqlite v1.64.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	golang.org/x/sys v0.49.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)
