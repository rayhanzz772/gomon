package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvFile(t *testing.T) {
	keys := []string{
		"GOMON_DOTENV_TEST_A",
		"GOMON_DOTENV_TEST_B",
		"GOMON_DOTENV_TEST_C",
		"GOMON_DOTENV_TEST_D",
		"GOMON_DOTENV_TEST_EMPTY",
		"GOMON_DOTENV_TEST_KEEP",
		"GOMON_DOTENV_TEST_BAD",
	}
	for _, k := range keys {
		os.Unsetenv(k)
		t.Cleanup(func() { os.Unsetenv(k) })
	}
	t.Setenv("GOMON_DOTENV_TEST_KEEP", "from-env")

	path := filepath.Join(t.TempDir(), ".env")
	content := "\ufeff# komentar\n" +
		"GOMON_DOTENV_TEST_A=postgres://local/db?sslmode=disable\n" +
		"export GOMON_DOTENV_TEST_B=\"hello world\" # inline\n" +
		"GOMON_DOTENV_TEST_C='single value'\n" +
		"GOMON_DOTENV_TEST_D=value # komentar\n" +
		"GOMON_DOTENV_TEST_EMPTY=\n" +
		"GOMON_DOTENV_TEST_KEEP=from-file\n" +
		"BARIS TANPA SAMA DENGAN\n" +
		"1BAD=x\n" +
		"GOMON_DOTENV_TEST_BAD=y\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := loadDotEnvFile(path); err != nil {
		t.Fatalf("loadDotEnvFile() error = %v", err)
	}

	want := map[string]string{
		"GOMON_DOTENV_TEST_A":     "postgres://local/db?sslmode=disable",
		"GOMON_DOTENV_TEST_B":     "hello world",
		"GOMON_DOTENV_TEST_C":     "single value",
		"GOMON_DOTENV_TEST_D":     "value",
		"GOMON_DOTENV_TEST_EMPTY": "",
		"GOMON_DOTENV_TEST_KEEP":  "from-env",
		"GOMON_DOTENV_TEST_BAD":   "y",
	}
	for k, v := range want {
		got, ok := os.LookupEnv(k)
		if !ok || got != v {
			t.Fatalf("%s = %q (set=%v), want %q", k, got, ok, v)
		}
	}
}

func TestLoadDotEnvFileMissing(t *testing.T) {
	err := loadDotEnvFile(filepath.Join(t.TempDir(), "tidak-ada.env"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("error = %v, want fs.ErrNotExist", err)
	}
}
