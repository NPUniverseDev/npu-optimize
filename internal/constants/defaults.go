package constants

import (
	"runtime/debug"
	"strings"
)

// Version and UserAgent are injected by goreleaser via -ldflags -X.
// When empty (local builds), VersionString falls back to the module
// version reported by the Go toolchain, then to devVersion.
var (
	Version   string
	UserAgent string
)

const devVersion = "0.5.0-dev"

// VersionString returns the effective tool version.
func VersionString() string {
	if Version != "" {
		return Version
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := strings.TrimPrefix(bi.Main.Version, "v"); v != "" && v != "(devel)" {
			return v
		}
	}
	return devVersion
}

// UserAgentString returns the effective HTTP User-Agent.
func UserAgentString() string {
	if UserAgent != "" {
		return UserAgent
	}
	return "npu-optimize/" + VersionString()
}

const (
	AppName = "npu-optimize"
	License = "MIT"

	DefaultCtxSize    = 16384
	DefaultVRAMMargin = 0 // 0 = auto-calculate (5% of free VRAM, min 256, max 1024)
	DefaultMinTS      = 8.0

	HFAPIBaseURL = "https://huggingface.co"
	HFAPIHost    = "huggingface.co"

	LlamaBenchVersion = "b11177"
	LlamaBenchRepo    = "ggml-org/llama.cpp"

	CacheDir      = ".npu-optimize"
	CacheHardware = "cache/hardware"
)

var ProxyModels = []ProxyModel{
	{Repo: "unsloth/Qwen3-0.6B-GGUF", File: "Qwen3-0.6B-Q4_K_M.gguf", Size: 396_705_472, License: "Apache-2.0"},
	{Repo: "Qwen/Qwen2.5-0.5B-Instruct-GGUF", File: "qwen2.5-0.5b-instruct-q4_k_m.gguf", Size: 491_400_032, License: "Apache-2.0"},
	{Repo: "LiquidAI/LFM2-700M-GGUF", File: "LFM2-700M-Q4_K_M.gguf", Size: 468_624_320, License: "lfm1.0"},
}

type ProxyModel struct {
	Repo    string
	File    string
	Size    int64
	License string
}
