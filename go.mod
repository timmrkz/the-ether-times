module ethertimes

go 1.27

require (
	github.com/gen2brain/malgo v0.11.28
	github.com/k2-fsa/sherpa-onnx-go/v2 v2.0.4
	github.com/klauspost/compress v1.21.0
	github.com/ledongthuc/pdf v0.0.0-20261209143936-5d80f2d4399e
	github.com/rs/zerolog v1.35.1
	github.com/spf13/afero v1.16.1
	github.com/wailsapp/wails/v3 v3.1.0
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0
	gopkg.in/natefinch/lumberjack.v2 v2.2.1
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/coder/websocket v1.8.16 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-ole/go-ole v1.3.0 // indirect
	github.com/godbus/dbus/v5 v5.2.4 // indirect
	github.com/k2-fsa/sherpa-onnx-go-linux/v2 v2.0.4 // indirect
	github.com/k2-fsa/sherpa-onnx-go-macos/v2 v2.0.4 // indirect
	github.com/k2-fsa/sherpa-onnx-go-windows/v2 v2.0.4 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
	golang.org/x/term v0.49.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	golang.org/x/vuln v1.11.0 // indirect
)

// The interface's packages are not ours, but one of them, flatted, ships
// a Go port, and ./... would build, vet and test it, #471.
ignore ./frontend/node_modules

tool golang.org/x/vuln/cmd/govulncheck
