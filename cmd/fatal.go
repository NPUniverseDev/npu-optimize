package cmd

import (
	"log/slog"
	"os"
	"sort"

	"github.com/NPUniverseDev/npu-optimize/internal/output"
)

// fatalWithDetail emite el error incluyendo el detalle estructurado
// (p. ej. ram_free_mb/ram_required) en el campo "details".
func fatalWithDetail(exitCode int, errType string, msg string, detail map[string]any) {
	args := make([]any, 0, len(detail)*2)
	keys := make([]string, 0, len(detail))
	for k := range detail {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, k, detail[k])
	}
	fatal(exitCode, errType, msg, args...)
}

func fatal(exitCode int, errType string, msg string, args ...any) {
	slog.Error(msg, args...)
	_ = output.EncodeError(os.Stderr, exitCode, errType, msg, argsToMap(args))
	os.Exit(exitCode)
}

func argsToMap(args []any) map[string]any {
	if len(args) == 0 {
		return nil
	}
	m := make(map[string]any, len(args)/2)
	for i := 0; i < len(args)-1; i += 2 {
		key, ok := args[i].(string)
		if !ok {
			continue
		}
		if err, isErr := args[i+1].(error); isErr {
			m[key] = err.Error()
		} else {
			m[key] = args[i+1]
		}
	}
	return m
}
