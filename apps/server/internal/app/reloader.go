package app

import (
	"context"
	"errors"
	"log/slog"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/files"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/maacore"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type maintenanceReloader struct {
	core         *maacore.Core
	runs         *usecase.RunService
	device       *usecase.DeviceService
	references   *files.ReferenceStore
	assets       *files.AssetStore
	assetService *usecase.AssetService
	userDir      string
	logger       *slog.Logger
}

func (r *maintenanceReloader) Reload(ctx context.Context, request usecase.MaintenanceReloadRequest) error {
	libraryPath := resolveCoreLibrary(request.CoreDir)
	resourceRoot := resolveResourceRoot(request.ResourceRoot, request.CoreDir)
	if libraryPath == "" || resourceRoot == "" {
		return errors.New("maintenance reload: core or resource path is empty")
	}

	r.device.BeginMaintenance()
	release, err := r.runs.BeginMaintenance(ctx)
	if err != nil {
		r.device.EndMaintenance(ctx)
		return err
	}
	defer r.device.EndMaintenance(ctx)
	defer release()

	if reloadErr := r.core.Reload(ctx, maacore.Options{
		LibraryPath: libraryPath, UserDir: r.userDir, ResourceRoot: resourceRoot,
	}); reloadErr != nil {
		return reloadErr
	}
	r.references.SetResourceRoot(resourceRoot)
	r.assets.SetResourceRoot(resourceRoot)
	if r.assetService != nil {
		r.assetService.Invalidate()
	}
	if r.logger != nil {
		r.logger.Info("maa core reloaded", "coreDir", request.CoreDir, "resourceRoot", resourceRoot)
	}
	return nil
}
