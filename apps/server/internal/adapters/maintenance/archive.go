package maintenance

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxArchiveEntryBytes int64 = 2 << 30
const maxArchiveTotalBytes int64 = 4 << 30

func archiveKind(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	header := make([]byte, 4)
	n, _ := file.Read(header)
	if n >= 2 && header[0] == 0x1f && header[1] == 0x8b {
		return "tar.gz"
	}
	if n >= 2 && header[0] == 'P' && header[1] == 'K' {
		return "zip"
	}
	return ""
}

func cleanArchiveName(name string) (string, bool) {
	if strings.Contains(name, "\\") {
		return "", false
	}
	trimmed := strings.TrimPrefix(name, "./")
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == "" || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	return cleaned, true
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(data []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(data)
}

func mapCoreArchivePath(name string) (string, string, bool) {
	clean, ok := cleanArchiveName(name)
	if !ok {
		return "", "", false
	}
	parts := strings.Split(clean, "/")
	for index, part := range parts {
		if part != "resource" {
			continue
		}
		rest := strings.Join(parts[index+1:], "/")
		if rest == "" {
			return "", "", false
		}
		return "resource", "resource/" + rest, true
	}
	base := filepath.Base(clean)
	if isCoreLibrary(base) {
		return "library", base, true
	}
	return "", "", false
}

func isCoreLibrary(name string) bool {
	if name == "MaaCore.dll" {
		return true
	}
	if strings.HasPrefix(name, "lib") && strings.Contains(name, ".so") {
		return true
	}
	if strings.Contains(name, ".dylib") {
		return true
	}
	return strings.HasSuffix(name, ".dll")
}

func safeWriteFile(ctx context.Context, destRoot, relative string, reader io.Reader, mode os.FileMode) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	candidate := filepath.Join(destRoot, filepath.FromSlash(relative))
	rootAbs, err := filepath.Abs(destRoot)
	if err != nil {
		return err
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootAbs, candidateAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return errors.New("archive path escapes destination")
	}
	if err := os.MkdirAll(filepath.Dir(candidateAbs), 0o755); err != nil {
		return err
	}
	if mode == 0 {
		mode = 0o644
	}
	if mode&0o111 != 0 {
		mode = 0o755
	} else {
		mode = 0o644
	}
	file, err := os.OpenFile(candidateAbs, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, io.LimitReader(contextReader{ctx: ctx, reader: reader}, maxArchiveEntryBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	info, err := os.Stat(candidateAbs)
	if err == nil && info.Size() > maxArchiveEntryBytes {
		return errors.New("archive entry too large")
	}
	return nil
}

func extractCoreTarGz(ctx context.Context, archivePath, destDir string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		header, nextErr := tarReader.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			return nextErr
		}
		total += header.Size
		if total > maxArchiveTotalBytes || header.Size > maxArchiveEntryBytes {
			return errors.New("archive too large")
		}
		kind, relative, include := mapCoreArchivePath(header.Name)
		if !include {
			continue
		}
		switch header.Typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeSymlink:
			if kind == "library" {
				target := header.Linkname
				if strings.Contains(target, "\\") || strings.HasPrefix(target, "/") || strings.Contains(target, "..") {
					continue
				}
				linkPath := filepath.Join(destDir, filepath.Base(relative))
				_ = os.MkdirAll(filepath.Dir(linkPath), 0o755)
				if _, statErr := os.Lstat(linkPath); statErr != nil {
					_ = os.Symlink(filepath.Base(target), linkPath)
				}
			}
			continue
		case tar.TypeReg, tar.TypeRegA:
			if err := safeWriteFile(ctx, destDir, relative, tarReader, os.FileMode(header.Mode)); err != nil {
				return err
			}
		default:
			continue
		}
	}
	return nil
}

func extractCoreZip(ctx context.Context, archivePath, destDir string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer reader.Close()
	var total int64
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		total += int64(entry.UncompressedSize64)
		if total > maxArchiveTotalBytes || int64(entry.UncompressedSize64) > maxArchiveEntryBytes {
			return errors.New("archive too large")
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			continue
		}
		kind, relative, include := mapCoreArchivePath(entry.Name)
		if !include || kind == "" || entry.FileInfo().IsDir() {
			continue
		}
		if strings.Contains(entry.Name, "\\") {
			return errors.New("archive contains unsafe path")
		}
		file, err := entry.Open()
		if err != nil {
			return err
		}
		writeErr := safeWriteFile(ctx, destDir, relative, contextReader{ctx: ctx, reader: file}, entry.Mode())
		_ = file.Close()
		if writeErr != nil {
			return writeErr
		}
	}
	return nil
}
