package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Open a damaged settings file to catch an application that does not start.
func TestLoadDamagedFile(t *testing.T) {
	for name, data := range map[string]string{
		"not JSON":      "not json",
		"another type":  "[1,2]",
		"unknown theme": `{"theme":"neon"}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, want := Load(path), (Settings{Theme: System}); !reflect.DeepEqual(got, want) {
				t.Errorf("Load() = %v, want %v", got, want)
			}
		})
	}
}
