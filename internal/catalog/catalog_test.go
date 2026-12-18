package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func strp(s string) *string { return &s }
func boolp(b bool) *bool    { return &b }

const testCatalogJSON = `{
  "version": 1,
  "generated_at": "2026-11-12T13:06:23Z",
  "brands": [{"id": 2, "name": "Qwen"}],
  "models": [{"id": 326, "brand_id": 2, "name": "Qwen3.5-4B", "param_count": "4.0B"}],
  "formats": [
    {"id": 8867, "model_id": 326, "format": "GGUF", "quantization": "Q4_K_M",
     "ram_min_mb": 3714, "file_size_mb": 2614, "is_available": true,
     "model_download_url": "https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q4_K_M.gguf",
     "file_hash_sha256": "abc123", "brand_name": "Qwen", "model_name": "Qwen3.5-4B"},
    {"id": 8868, "model_id": 326, "format": "GGUF", "quantization": "Q8_0",
     "ram_min_mb": 3714, "file_size_mb": 3000, "is_available": true,
     "model_download_url": "https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q8_0.gguf",
     "file_hash_sha256": "def456", "brand_name": "Qwen", "model_name": "Qwen3.5-4B"}
  ]
}`

func TestToModelInfos_GroupsAndFilters(t *testing.T) {
	cat, err := Parse([]byte(testCatalogJSON))
	require.NoError(t, err)

	models := ToModelInfos(cat, 0)
	require.Len(t, models, 1)
	m := models[0]
	assert.Equal(t, "unsloth/Qwen3-0.6B-GGUF", m.ModelID)
	assert.Equal(t, "text-generation", m.PipelineTag)
	assert.Equal(t, "4.0B", m.ParamCount)
	require.Len(t, m.Siblings, 2)
	assert.Equal(t, "Qwen3-0.6B-Q4_K_M.gguf", m.Siblings[0].RFilename)
	require.NotNil(t, m.Siblings[0].Size)
	assert.Equal(t, int64(2614*1024*1024), *m.Siblings[0].Size)
	assert.Equal(t, "abc123", m.Siblings[0].SHA256)
}

func TestToModelInfos_FiltersUnavailableAndOversize(t *testing.T) {
	cat := &Catalog{Version: 1, Formats: []Format{
		{ModelID: 1, Format: "GGUF", IsAvailable: boolp(false), RAMMinMB: 100,
			ModelDownloadURL: strp("https://huggingface.co/a/b/resolve/main/unavailable.gguf")},
		{ModelID: 1, Format: "GGUF", IsAvailable: boolp(true), RAMMinMB: 99999,
			ModelDownloadURL: strp("https://huggingface.co/a/b/resolve/main/huge.gguf")},
		{ModelID: 1, Format: "GGUF", IsAvailable: boolp(true), RAMMinMB: 100,
			ModelDownloadURL: strp("https://huggingface.co/a/b/resolve/main/mmproj-f16.gguf")},
		{ModelID: 1, Format: "ONNX", IsAvailable: boolp(true), RAMMinMB: 100,
			ModelDownloadURL: strp("https://huggingface.co/a/b/resolve/main/model.onnx")},
	}}
	assert.Empty(t, ToModelInfos(cat, 8192))
	// Sin filtro de memoria, el formato enorme sí entra.
	assert.Len(t, ToModelInfos(cat, 0), 1)
}

func TestSplitRepo(t *testing.T) {
	repo, file, ok := splitRepo("https://huggingface.co/bartowski/Qwen3-8B-GGUF/resolve/main/Qwen3-8B-Q4_K_M.gguf")
	assert.True(t, ok)
	assert.Equal(t, "bartowski/Qwen3-8B-GGUF", repo)
	assert.Equal(t, "Qwen3-8B-Q4_K_M.gguf", file)
	_, _, ok = splitRepo("https://example.com/other")
	assert.False(t, ok)
}

func TestParse_RejectsWrongVersionAndEmpty(t *testing.T) {
	_, err := Parse([]byte(`{"version":2,"formats":[{"id":1}]}`))
	assert.ErrorContains(t, err, "unsupported version")

	_, err = Parse([]byte(`{"version":1,"formats":[]}`))
	assert.ErrorContains(t, err, "empty formats")

	_, err = Parse([]byte(`not json`))
	assert.Error(t, err)
}

func TestFetch_APIChain(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/catalog", r.URL.Path)
		w.Write([]byte(testCatalogJSON))
	}))
	defer srv.Close()

	c := NewClient(srv.URL)
	cat, err := c.FetchFromAPI()
	require.NoError(t, err)
	assert.Equal(t, 1, cat.Version)
	assert.Len(t, cat.Formats, 2)
}

func TestFetch_SnapshotChainVerifiesSHA256(t *testing.T) {
	sum := sha256.Sum256([]byte(testCatalogJSON))
	shaHex := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/NPUniverseDev/model-catalog/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"assets":[
			{"name":"catalog-test.json","browser_download_url":"%s/catalog.json"},
			{"name":"catalog-test.json.sha256","browser_download_url":"%s/catalog.json.sha256"}]}`,
			srv.URL, srv.URL)
	})
	mux.HandleFunc("/catalog.json", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(testCatalogJSON))
	})
	mux.HandleFunc("/catalog.json.sha256", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  catalog.json\n", shaHex)
	})
	srv = httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient("http://127.0.0.1:1")
	c.GitHubAPIBaseURL = srv.URL
	cat, err := c.FetchFromSnapshot()
	require.NoError(t, err)
	assert.Len(t, cat.Formats, 2)
}

func TestFetch_FallbackToCacheWhenNetworkDown(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "sub", "model-catalog.json")
	require.NoError(t, os.MkdirAll(filepath.Dir(cachePath), 0o755))
	require.NoError(t, os.WriteFile(cachePath, []byte(testCatalogJSON), 0o644))

	c := NewClient("http://127.0.0.1:1")
	c.GitHubAPIBaseURL = "http://127.0.0.1:1"
	c.CachePath = cachePath

	cat, err := c.Fetch()
	require.NoError(t, err)
	assert.Len(t, cat.Formats, 2)
}

func TestFetch_WritesCacheOnAPISuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(testCatalogJSON))
	}))
	defer srv.Close()

	cachePath := filepath.Join(t.TempDir(), "model-catalog.json")
	c := NewClient(srv.URL)
	c.CachePath = cachePath

	_, err := c.Fetch()
	require.NoError(t, err)
	data, err := os.ReadFile(cachePath)
	require.NoError(t, err)
	assert.JSONEq(t, testCatalogJSON, string(data))
}
