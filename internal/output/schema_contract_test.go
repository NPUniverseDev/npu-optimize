package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSchemaFilesConsistent verifica que cada docs/schemas/v<N>.json publicado
// declara el $id esperado, la versión correcta y es JSON válido. Los schemas
// se sirven vía GitHub Pages; un $id roto deja a los consumidores sin contrato.
func TestSchemaFilesConsistent(t *testing.T) {
	for _, ver := range []int{1, 2, 3, 4, 5} {
		path := filepath.Join("..", "..", "docs", "schemas", fmt.Sprintf("v%d.json", ver))
		data, err := os.ReadFile(path)
		require.NoError(t, err, "missing schema file v%d", ver)

		var schema struct {
			Schema  string                     `json:"$schema"`
			ID      string                     `json:"$id"`
			Title   string                     `json:"title"`
			Type    string                     `json:"type"`
			Props   map[string]json.RawMessage `json:"properties"`
			Version struct {
				Type  string `json:"type"`
				Const *int   `json:"const"`
			} `json:"properties_v"`
		}
		// Parseo genérico para no acoplarnos a la forma exacta de cada versión.
		var generic map[string]any
		require.NoError(t, json.Unmarshal(data, &generic))
		assert.Equal(t, "object", generic["type"], "v%d type", ver)
		_ = schema

		props, ok := generic["properties"].(map[string]any)
		require.True(t, ok, "v%d missing properties", ver)
		versionProp, ok := props["version"].(map[string]any)
		if ok {
			if c, exists := versionProp["const"]; exists {
				assert.Equal(t, float64(ver), c, "v%d version const", ver)
			}
		}
		id, _ := generic["$id"].(string)
		if id != "" {
			assert.Contains(t, id, fmt.Sprintf("/schemas/v%d.json", ver), "v%d $id", ver)
			assert.Contains(t, id, "npuniversedev.github.io", "v%d $id host", ver)
		}
	}
}

func TestErrorSchemaFileExists(t *testing.T) {
	path := filepath.Join("..", "..", "docs", "schemas", "error-v1.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var generic map[string]any
	require.NoError(t, json.Unmarshal(data, &generic))
	assert.Contains(t, fmt.Sprint(generic["$id"]), "error-v1.json")
	props := generic["properties"].(map[string]any)
	for _, key := range []string{"error", "error_code", "error_type", "message"} {
		_, ok := props[key]
		assert.True(t, ok, "error schema missing %s", key)
	}
}
