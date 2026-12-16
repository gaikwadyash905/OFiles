package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func createMonorepoFixture(b *testing.B, root string, modules int, filesPerModule int) {
	b.Helper()
	for i := 0; i < modules; i++ {
		modDir := filepath.Join(root, fmt.Sprintf("services/svc-%04d", i))
		if err := os.MkdirAll(filepath.Join(modDir, "pkg"), 0o755); err != nil {
			b.Fatalf("mkdir %s: %v", modDir, err)
		}
		for j := 0; j < filesPerModule; j++ {
			file := filepath.Join(modDir, "pkg", fmt.Sprintf("file-%03d.go", j))
			if err := os.WriteFile(file, []byte("package pkg\n"), 0o644); err != nil {
				b.Fatalf("write %s: %v", file, err)
			}
		}
	}
}

func BenchmarkListDirMonorepoFixture(b *testing.B) {
	root := b.TempDir()
	createMonorepoFixture(b, root, 250, 20)
	services := filepath.Join(root, "services")
	deep := filepath.Join(root, "services", "svc-0000", "pkg")

	b.Run("root-services", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InvalidateDirCache(services)
			if _, err := ListDir(services); err != nil {
				b.Fatalf("list services: %v", err)
			}
		}
	})

	b.Run("deep-module", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InvalidateDirCache(deep)
			if _, err := ListDir(deep); err != nil {
				b.Fatalf("list deep: %v", err)
			}
		}
	})
}

func BenchmarkListDirLargeDirectory(b *testing.B) {
	root := b.TempDir()
	for i := 0; i < 10_000; i++ {
		name := filepath.Join(root, fmt.Sprintf("file-%05d.txt", i))
		if err := os.WriteFile(name, []byte("content"), 0o644); err != nil {
			b.Fatalf("write %s: %v", name, err)
		}
	}
	b.Run("cold", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			InvalidateDirCache(root)
			if _, err := ListDir(root); err != nil {
				b.Fatalf("list directory: %v", err)
			}
		}
	})
	b.Run("warm-cache", func(b *testing.B) {
		if _, err := ListDir(root); err != nil {
			b.Fatalf("prime cache: %v", err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := ListDir(root); err != nil {
				b.Fatalf("list cached directory: %v", err)
			}
		}
	})
}
