package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestServerBinaryBuilds(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "server")
	cmd := exec.Command("go", "build", "-o", binary, ".")
	cmd.Env = os.Environ()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, output)
	}

	info, err := os.Stat(binary)
	if err != nil {
		t.Fatalf("stat binary: %v", err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("binary mode = %v, want regular file", info.Mode())
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("binary mode = %v, want executable permissions", info.Mode())
	}
}
