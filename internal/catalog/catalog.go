// Package catalog consume el catálogo curado propio (contrato catalog/v1,
// el mismo que usan NPU-Check y el repo NPUniverseDev/model-catalog) como
// fuente de descubrimiento de modelos GGUF, sin necesidad de token de HF
// para la búsqueda. El enriquecimiento posterior (headers GGUF) sigue
// usando Hugging Face, pero solo para un conjunto reducido de finalistas.
//
// Cadena de resolución (Fetch):
//  1. API propia: GET {BaseURL}/v1/catalog
//  2. Snapshot público versionado en GitHub Releases (verificado por .sha256)
//  3. Copia en caché local (CachePath), si existe
package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NPUniverseDev/npu-optimize/internal/constants"
	"github.com/NPUniverseDev/npu-optimize/internal/hfclient"
)

const (
	DefaultBaseURL       = "https://catalog.npuniverse.com"
	DefaultSnapshotRepo  = "NPUniverseDev/model-catalog"
	DefaultGitHubAPIBase = "https://api.github.com"
	contractVersion      = 1
	maxCatalogBytes      = 32 << 20
	apiTimeout           = 15 * time.Second
	snapshotTimeout      = 60 * time.Second
)

// Brand es una marca del catálogo (p. ej. "Qwen").
type Brand struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Model es un modelo del catálogo (sin formatos descargables).
type Model struct {
	ID           int     `json:"id"`
	BrandID      *int    `json:"brand_id"`
	Name         string  `json:"name"`
	ParamCount   string  `json:"param_count"`
	Architecture *string `json:"architecture"`
}

// Format es un fichero GGUF (u otro formato) de un modelo del catálogo.
type Format struct {
	ID               int     `json:"id"`
	ModelID          int     `json:"model_id"`
	Format           string  `json:"format"`
	Quantization     string  `json:"quantization"`
	RAMMinMB         int64   `json:"ram_min_mb"`
	FileSizeMB       int64   `json:"file_size_mb"`
	IsAvailable      *bool   `json:"is_available"`
	ModelDownloadURL *string `json:"model_download_url"`
	FileHashSHA256   *string `json:"file_hash_sha256"`
	Conversor        string  `json:"conversor"`
	AutoApproved     bool    `json:"auto_approved"`
	TrustReason      *string `json:"trust_reason"`
	BrandName        string  `json:"brand_name"`
	ModelName        string  `json:"model_name"`
}

// Catalog es el payload completo del contrato catalog/v1.
type Catalog struct {
	Version     int      `json:"version"`
	GeneratedAt string   `json:"generated_at"`
	Brands      []Brand  `json:"brands"`
	Models      []Model  `json:"models"`
	Formats     []Format `json:"formats"`
}

// Client consume el catálogo propio con fallback a snapshot y caché.
type Client struct {
	BaseURL          string
	GitHubAPIBaseURL string
	SnapshotRepo     string
	CachePath        string
	HTTPClient       *http.Client
}

// NewClient crea un cliente con los valores por defecto de producción.
func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL:          strings.TrimSuffix(baseURL, "/"),
		GitHubAPIBaseURL: DefaultGitHubAPIBase,
		SnapshotRepo:     DefaultSnapshotRepo,
		HTTPClient:       &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *Client) snapshotRepo() string {
	if c.SnapshotRepo != "" {
		return c.SnapshotRepo
	}
	return DefaultSnapshotRepo
}

func (c *Client) githubAPIBase() string {
	base := c.GitHubAPIBaseURL
	if base == "" {
		base = DefaultGitHubAPIBase
	}
	return strings.TrimSuffix(base, "/")
}

// Parse valida y decodifica un payload del contrato catalog/v1.
func Parse(data []byte) (*Catalog, error) {
	var cat Catalog
	if err := json.Unmarshal(data, &cat); err != nil {
		return nil, fmt.Errorf("catalog parse: %w", err)
	}
	if cat.Version != contractVersion {
		return nil, fmt.Errorf("catalog parse: unsupported version %d (want %d)", cat.Version, contractVersion)
	}
	if len(cat.Formats) == 0 {
		return nil, errors.New("catalog parse: empty formats")
	}
	return &cat, nil
}

// Fetch resuelve el catálogo siguiendo la cadena API -> snapshot -> caché.
func (c *Client) Fetch() (*Catalog, error) {
	var errs []error

	if cat, raw, err := c.fetchFromAPI(); err == nil {
		c.saveCache(raw)
		return cat, nil
	} else {
		errs = append(errs, fmt.Errorf("api: %w", err))
	}

	if cat, raw, err := c.fetchFromSnapshot(); err == nil {
		c.saveCache(raw)
		return cat, nil
	} else {
		errs = append(errs, fmt.Errorf("snapshot: %w", err))
	}

	if cat, err := c.loadCache(); err == nil {
		return cat, nil
	} else {
		errs = append(errs, fmt.Errorf("cache: %w", err))
	}

	return nil, fmt.Errorf("model catalog unavailable (%s)", errors.Join(errs...))
}

// FetchFromAPI descarga y valida /v1/catalog.
func (c *Client) FetchFromAPI() (*Catalog, error) {
	cat, _, err := c.fetchFromAPI()
	return cat, err
}

func (c *Client) fetchFromAPI() (*Catalog, []byte, error) {
	body, err := c.getBytes(c.BaseURL+"/v1/catalog", apiTimeout, "application/json")
	if err != nil {
		return nil, nil, fmt.Errorf("catalog fetch: %w", err)
	}
	cat, err := Parse(body)
	return cat, body, err
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type ghRelease struct {
	Assets []ghAsset `json:"assets"`
}

// FetchFromSnapshot descarga la última release de model-catalog y verifica
// el checksum .sha256 del asset JSON antes de parsearlo.
func (c *Client) FetchFromSnapshot() (*Catalog, error) {
	cat, _, err := c.fetchFromSnapshot()
	return cat, err
}

func (c *Client) fetchFromSnapshot() (*Catalog, []byte, error) {
	latestURL := c.githubAPIBase() + "/repos/" + c.snapshotRepo() + "/releases/latest"
	body, err := c.getBytes(latestURL, snapshotTimeout, "application/vnd.github+json")
	if err != nil {
		return nil, nil, fmt.Errorf("snapshot latest: %w", err)
	}
	var rel ghRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, nil, fmt.Errorf("snapshot latest parse: %w", err)
	}

	var jsonURL, shaURL string
	for _, a := range rel.Assets {
		switch {
		case strings.HasSuffix(a.Name, ".json.sha256"):
			shaURL = a.BrowserDownloadURL
		case strings.HasSuffix(a.Name, ".json"):
			jsonURL = a.BrowserDownloadURL
		}
	}
	if jsonURL == "" || shaURL == "" {
		return nil, nil, fmt.Errorf("snapshot latest: missing .json or .sha256 asset")
	}

	data, err := c.getBytes(jsonURL, snapshotTimeout, "application/octet-stream")
	if err != nil {
		return nil, nil, fmt.Errorf("snapshot download: %w", err)
	}
	shaBody, err := c.getBytes(shaURL, snapshotTimeout, "text/plain")
	if err != nil {
		return nil, nil, fmt.Errorf("snapshot sha256 download: %w", err)
	}
	if err := verifySHA256(data, string(shaBody)); err != nil {
		return nil, nil, err
	}

	cat, err := Parse(data)
	return cat, data, err
}

// verifySHA256 comprueba el contenido de un fichero .sha256
// ("<hex>  <nombre>") contra los bytes descargados.
func verifySHA256(data []byte, shaFile string) error {
	fields := strings.Fields(shaFile)
	if len(fields) == 0 {
		return errors.New("snapshot checksum: empty .sha256 file")
	}
	want := strings.ToLower(fields[0])
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != want {
		return fmt.Errorf("snapshot checksum mismatch: got %s want %s", got, want)
	}
	return nil
}

func (c *Client) saveCache(raw []byte) {
	if c.CachePath == "" || len(raw) == 0 {
		return
	}
	dir := filepath.Dir(c.CachePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp := c.CachePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, c.CachePath)
}

func (c *Client) loadCache() (*Catalog, error) {
	if c.CachePath == "" {
		return nil, errors.New("cache disabled")
	}
	data, err := os.ReadFile(c.CachePath)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func (c *Client) getBytes(url string, timeout time.Duration, accept string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", constants.UserAgentString())
	req.Header.Set("Accept", accept)

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxCatalogBytes))
}

// splitRepo extrae (owner/repo, fichero) de una URL .../resolve/main/... .
func splitRepo(url string) (repo, file string, ok bool) {
	const marker = "/resolve/main/"
	i := strings.Index(url, marker)
	if i < 0 {
		return "", "", false
	}
	repo = strings.TrimPrefix(url[:i], "https://huggingface.co/")
	repo = strings.TrimPrefix(repo, "http://huggingface.co/")
	file = url[i+len(marker):]
	if !strings.Contains(repo, "/") || file == "" || strings.Contains(file, "..") {
		return "", "", false
	}
	return repo, file, true
}

// ToModelInfos convierte el catálogo a ModelInfo para el pipeline existente
// (búsqueda -> enrich -> score). Solo GGUF disponibles, sin mmproj.
// Los formatos con ram_min_mb superior a memoryMB (0 = sin filtro) se
// descartan: es un prefiltro barato antes de tocar la red de HF.
// Tamaño (file_size_mb) y sha256 viajan en cada Sibling para que el
// enriquecimiento solo necesite HF en los finalistas sin datos.
func ToModelInfos(cat *Catalog, memoryMB int64) []hfclient.ModelInfo {
	if cat == nil {
		return nil
	}
	modelsByID := make(map[int]Model, len(cat.Models))
	for _, m := range cat.Models {
		modelsByID[m.ID] = m
	}

	byRepo := map[string]*hfclient.ModelInfo{}
	seenFile := map[string]bool{}
	order := []string{}

	for _, f := range cat.Formats {
		if f.Format != "GGUF" || f.ModelDownloadURL == nil {
			continue
		}
		if f.IsAvailable != nil && !*f.IsAvailable {
			continue
		}
		if memoryMB > 0 && f.RAMMinMB > 0 && f.RAMMinMB > memoryMB {
			continue
		}
		url := *f.ModelDownloadURL
		if strings.Contains(strings.ToLower(url), ".mmproj") {
			continue
		}
		repo, file, ok := splitRepo(url)
		if !ok {
			continue
		}
		if strings.HasPrefix(strings.ToLower(file), "mmproj") {
			continue
		}
		key := repo + "|" + file
		if seenFile[key] {
			continue
		}
		seenFile[key] = true

		m, seen := byRepo[repo]
		if !seen {
			m = &hfclient.ModelInfo{
				ID:          repo,
				ModelID:     repo,
				PipelineTag: "text-generation",
				Tags:        []string{"gguf"},
			}
			if cm, ok := modelsByID[f.ModelID]; ok {
				m.ParamCount = cm.ParamCount
			}
			byRepo[repo] = m
			order = append(order, repo)
		}

		sib := hfclient.Sibling{RFilename: file, Type: "file"}
		if f.FileSizeMB > 0 {
			size := f.FileSizeMB * 1024 * 1024
			sib.Size = &size
		}
		if f.FileHashSHA256 != nil {
			sib.SHA256 = *f.FileHashSHA256
		}
		m.Siblings = append(m.Siblings, sib)
	}

	out := make([]hfclient.ModelInfo, 0, len(order))
	for _, r := range order {
		out = append(out, *byRepo[r])
	}
	return out
}
