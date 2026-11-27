package container_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeImageIncludesOperationalCommands(t *testing.T) {
	t.Parallel()

	contents, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatalf("read Dockerfile: %v", err)
	}
	dockerfile := string(contents)
	for _, expected := range []string{
		"-o /out/bootstrap ./cmd/bootstrap",
		"/out/bootstrap /app/bootstrap",
	} {
		if !strings.Contains(dockerfile, expected) {
			t.Errorf("Dockerfile is missing %q", expected)
		}
	}
}

// InfraStack (infra new … cms-api-go) รัน healthcheck / drain ของ rolling deploy ด้วย sh + wget
// และ deploy-db รัน migrate ผ่าน `--entrypoint sh` — runtime image ต้องมี shell (ไม่ใช่ scratch/distroless)
func TestRuntimeImageSupportsInfraStackRollingDeploy(t *testing.T) {
	t.Parallel()

	contents, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatalf("read Dockerfile: %v", err)
	}
	var runtimeFrom string
	for _, line := range strings.Split(string(contents), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "FROM ") {
			runtimeFrom = strings.TrimSpace(line)
		}
	}
	if !strings.Contains(runtimeFrom, "/alpine:") || !strings.Contains(runtimeFrom, "@sha256:") {
		t.Errorf("runtime stage must be a digest-pinned alpine image, got %q", runtimeFrom)
	}
	dockerfile := string(contents)
	for _, expected := range []string{"USER 65532:65532", "WORKDIR /app", "install -d -o 65532 -g 65532 /app/var"} {
		if !strings.Contains(dockerfile, expected) {
			t.Errorf("Dockerfile is missing %q", expected)
		}
	}
}
