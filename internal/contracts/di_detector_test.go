package contracts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetectProjectDI_Wire(t *testing.T) {
	answerDir := "../../testdata/repos/answer"
	if _, err := os.Stat(answerDir); os.IsNotExist(err) {
		t.Skip("answer repo not found, skipping")
	}

	di := DetectProjectDI(answerDir)
	if di == nil {
		t.Fatal("expected DI detection for answer repo, got nil")
	}

	if di.Framework != "wire" {
		t.Errorf("expected framework 'wire', got '%s'", di.Framework)
	}

	// Verify that key repositories, services, and controllers were discovered
	foundRepo := false
	foundService := false
	foundController := false

	for _, pkg := range di.Packages {
		if pkg == "github.com/apache/answer/internal/repo/answer" ||
			pkg == "github.com/apache/answer/internal/repo/site_info" ||
			pkg == "github.com/apache/answer/internal/repo/user" {
			foundRepo = true
		}
		if pkg == "github.com/apache/answer/internal/service/auth" ||
			pkg == "github.com/apache/answer/internal/service/config" ||
			pkg == "github.com/apache/answer/internal/service/siteinfo_common" {
			foundService = true
		}
		if pkg == "github.com/apache/answer/internal/controller" {
			foundController = true
		}
	}

	if !foundRepo {
		t.Errorf("expected to find answer repositories in discovered packages, got: %v", di.Packages)
	}
	if !foundService {
		t.Errorf("expected to find answer services in discovered packages, got: %v", di.Packages)
	}
	if !foundController {
		t.Errorf("expected to find answer controllers in discovered packages, got: %v", di.Packages)
	}

	t.Logf("Successfully detected %d injected packages from Wire in Apache Answer", len(di.Packages))
}

func TestDetectProjectDI_Fx(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "fx-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	src := `package main

import (
	"go.uber.org/fx"
	"example.com/myapp/service"
	"example.com/myapp/repo"
)

func main() {
	fx.New(
		fx.Provide(
			service.NewService,
			repo.NewRepo,
		),
	).Run()
}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(src), 0644); err != nil {
		t.Fatalf("failed to write main.go: %v", err)
	}

	di := DetectProjectDI(tmpDir)
	if di == nil {
		t.Fatal("expected DI detection for fx project, got nil")
	}

	pkgMap := make(map[string]bool)
	for _, p := range di.Packages {
		pkgMap[p] = true
	}

	if !pkgMap["example.com/myapp/service"] {
		t.Errorf("expected example.com/myapp/service to be detected")
	}
	if !pkgMap["example.com/myapp/repo"] {
		t.Errorf("expected example.com/myapp/repo to be detected")
	}
}

func TestDetectProjectDI_None(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "nodi-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	src := `package main
func main() {}
`
	if err := os.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(src), 0644); err != nil {
		t.Fatalf("failed to write main.go: %v", err)
	}

	di := DetectProjectDI(tmpDir)
	if di != nil {
		t.Errorf("expected nil for project with no DI, got %+v", di)
	}
}
