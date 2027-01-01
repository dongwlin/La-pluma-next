package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
)

type stubSettingsRepository struct{}

func (stubSettingsRepository) GetSetting(context.Context, string) (SettingRecord, bool, error) {
	return SettingRecord{}, false, nil
}

func (stubSettingsRepository) PutSetting(context.Context, string, json.RawMessage, *int64, int64) (SettingRecord, error) {
	return SettingRecord{}, nil
}

type stubMaintenancePort struct {
	resourceVersion string
	resourceErr     error
	readRoot        string
}

func (p *stubMaintenancePort) ResolveCoreRelease(context.Context, string, string) (CoreRelease, error) {
	return CoreRelease{}, nil
}

func (p *stubMaintenancePort) DownloadCoreArchive(context.Context, CoreRelease, string, string, MaintenanceProgressFunc) (string, error) {
	return "", nil
}

func (p *stubMaintenancePort) ExtractCoreArchive(context.Context, string, string) error {
	return nil
}

func (p *stubMaintenancePort) VerifyCore(context.Context, string, string) (string, error) {
	return "", nil
}

func (p *stubMaintenancePort) PrepareResource(context.Context, map[string]any, string, string, MaintenanceProgressFunc) (ResourcePrepared, error) {
	return ResourcePrepared{}, nil
}

func (p *stubMaintenancePort) CheckResourceVersion(context.Context, map[string]any, string) (string, error) {
	return "", nil
}

func (p *stubMaintenancePort) ReadResourceVersion(root string) (string, error) {
	p.readRoot = root
	return p.resourceVersion, p.resourceErr
}

func TestMaintenanceDiagnosticsResourceReadiness(t *testing.T) {
	t.Run("online install pointer", func(t *testing.T) {
		dataDir := t.TempDir()
		resourceDir := filepath.Join(dataDir, "resource-versions", "1.2.3")
		if err := os.MkdirAll(resourceDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writeActivePointer(dataDir, resourceActivePointerFile, MaintenanceActivePointer{
			Version: "v1.2.3", Path: "resource-versions/1.2.3", ActivatedAt: "2026-01-01T00:00:00Z",
		}); err != nil {
			t.Fatal(err)
		}
		port := &stubMaintenancePort{resourceErr: errors.New("unexpected resource dir read")}
		service := NewMaintenanceService(stubSettingsRepository{}, port, clock.System{}, nil, MaintenanceOptions{
			DataDir: dataDir, ResourceDir: t.TempDir(),
		})

		diagnostics, faultErr := service.Diagnostics(context.Background())
		if faultErr != nil {
			t.Fatalf("Diagnostics returned fault: %v", faultErr)
		}
		if !diagnostics.ResourceReady {
			t.Fatal("expected resource ready from active pointer")
		}
		if diagnostics.ResourceVersion != "1.2.3" {
			t.Fatalf("expected normalized resource version 1.2.3, got %q", diagnostics.ResourceVersion)
		}
		if diagnostics.ResourceActive == nil || diagnostics.ResourceActive.Version != "v1.2.3" {
			t.Fatalf("expected active pointer version v1.2.3, got %#v", diagnostics.ResourceActive)
		}
		if port.readRoot != "" {
			t.Fatalf("expected pointer to bypass resource dir read, got root %q", port.readRoot)
		}
	})

	t.Run("explicit resource directory", func(t *testing.T) {
		dataDir := t.TempDir()
		resourceDir := t.TempDir()
		port := &stubMaintenancePort{resourceVersion: "v2.0.0"}
		service := NewMaintenanceService(stubSettingsRepository{}, port, clock.System{}, nil, MaintenanceOptions{
			DataDir: dataDir, ResourceDir: resourceDir, ResourceExplicit: true,
		})

		diagnostics, faultErr := service.Diagnostics(context.Background())
		if faultErr != nil {
			t.Fatalf("Diagnostics returned fault: %v", faultErr)
		}
		if diagnostics.ResourceActive != nil {
			t.Fatalf("expected no active pointer, got %#v", diagnostics.ResourceActive)
		}
		if !diagnostics.ResourceReady {
			t.Fatal("expected resource ready from explicit resource directory")
		}
		if diagnostics.ResourceVersion != "2.0.0" {
			t.Fatalf("expected normalized resource version 2.0.0, got %q", diagnostics.ResourceVersion)
		}
		if port.readRoot != resourceDir {
			t.Fatalf("expected resource dir read %q, got %q", resourceDir, port.readRoot)
		}
	})

	t.Run("missing resource", func(t *testing.T) {
		dataDir := t.TempDir()
		resourceDir := t.TempDir()
		port := &stubMaintenancePort{resourceErr: errors.New("resource version file missing")}
		service := NewMaintenanceService(stubSettingsRepository{}, port, clock.System{}, nil, MaintenanceOptions{
			DataDir: dataDir, ResourceDir: resourceDir, ResourceExplicit: true,
		})

		diagnostics, faultErr := service.Diagnostics(context.Background())
		if faultErr != nil {
			t.Fatalf("Diagnostics returned fault: %v", faultErr)
		}
		if diagnostics.ResourceReady {
			t.Fatal("expected resource not ready when directory has no version")
		}
		if diagnostics.ResourceVersion != "" {
			t.Fatalf("expected empty resource version, got %q", diagnostics.ResourceVersion)
		}
		if diagnostics.ResourceActive != nil {
			t.Fatalf("expected no active pointer, got %#v", diagnostics.ResourceActive)
		}
	})
}
