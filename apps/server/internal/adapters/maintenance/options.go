package maintenance

import "time"

const (
	defaultCoreVersionAPIBase = "https://api.maa.plus/MaaAssistantArknights/api/version"
	defaultMirrorChyanAPIBase = "https://mirrorchyan.com/api/resources/MaaResource/latest"
	defaultGitHubReleaseBase  = "https://github.com/MaaAssistantArknights/MaaAssistantArknights/releases/download"
)

type Options struct {
	CoreVersionAPIBase string
	MirrorChyanAPIBase string
	GitHubReleaseBase  string
	HTTPTimeout        time.Duration
}

type Port struct {
	coreVersionAPIBase string
	mirrorChyanAPIBase string
	gitHubReleaseBase  string
	client             *httpClient
	apiClient          *httpClient
}
