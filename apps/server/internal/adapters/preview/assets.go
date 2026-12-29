package preview

import _ "embed"

const (
	scrcpyVersion    = "5.2"
	scrcpyRemotePath = "/data/local/tmp/la-pluma-scrcpy-server-v5.2.jar"
)

//go:embed assets/scrcpy-server-v5.2
var scrcpyServerBinary []byte

//go:embed assets/LICENSE-scrcpy.txt
var scrcpyServerLicense []byte
