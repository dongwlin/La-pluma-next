//go:build !linux || (linux && !amd64 && !arm64)

package native

func SaveSignalHandlers() {}

func RestoreSignalHandlers() {}
