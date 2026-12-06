// Package envload provides a tiny, dependency-free loader for .env files so the
// API and migrate commands can be started without manually `source`-ing env
// files. Real environment variables always take precedence; later files
// override earlier ones (e.g. .env.dev overrides .env).
package envload

import (
	"bufio"
	"os"
	"strings"
)

// LoadDotEnv loads the given files (in order) into the process environment.
// Variables already present in the real environment are never overwritten.
// Missing files are ignored so the call is always safe.
func LoadDotEnv(files ...string) {
	realEnv := make(map[string]bool, len(os.Environ()))
	for _, kv := range os.Environ() {
		if i := strings.IndexByte(kv, '='); i >= 0 {
			realEnv[kv[:i]] = true
		}
	}
	for _, f := range files {
		loadFile(f, realEnv)
	}
}

func loadFile(path string, realEnv map[string]bool) {
	f, err := os.Open(path)
	if err != nil {
		return // optional file
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		i := strings.IndexByte(line, '=')
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		if key == "" {
			continue
		}
		val := strings.TrimSpace(line[i+1:])
		val = strings.Trim(val, `"'`)
		if realEnv[key] {
			continue // real env wins
		}
		_ = os.Setenv(key, val)
	}
}
