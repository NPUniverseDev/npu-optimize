package recommend

import "testing"

// FuzzParseHeader asegura que el parser GGUF nunca panica con entradas
// arbitrarias (cabeceras truncadas de la red). En `go test` normal se
// ejecutan las semillas; en fuzzing real: go test -fuzz=FuzzParseHeader
func FuzzParseHeader(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("GGUF"))
	f.Add([]byte{0x47, 0x47, 0x55, 0x46, 0x03, 0x00, 0x00, 0x00})
	f.Add(buildGGUF(map[string]any{
		"general.architecture":          "llama",
		"llama.block_count":             uint32(32),
		"llama.attention.head_count_kv": uint32(8),
	}))

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseHeader(data) // nunca debe hacer panic
	})
}
