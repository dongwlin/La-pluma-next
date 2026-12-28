package native

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var errNullHandle = errors.New("native loader returned a null handle without an error")

var errSymbolNullAddress = errors.New("symbol resolved to a null address")

type loaderPrimitives interface {
	open(path string) (uintptr, error)
	lookup(handle uintptr, name string) (uintptr, error)
	close(handle uintptr) error
	preload(dir string) []uintptr
}

type Loader struct {
	prims loaderPrimitives
}

func newLoader(prims loaderPrimitives) *Loader {
	return &Loader{prims: prims}
}

func (l *Loader) open(path string) (uintptr, error) {
	return l.prims.open(path)
}

func (l *Loader) lookup(handle uintptr, name string) (uintptr, error) {
	addr, err := l.prims.lookup(handle, name)
	if err != nil {
		return 0, err
	}
	if addr == 0 {
		return 0, errSymbolNullAddress
	}
	return addr, nil
}

func (l *Loader) close(handle uintptr) error {
	return l.prims.close(handle)
}

func (l *Loader) preload(dir string) []uintptr {
	return l.prims.preload(dir)
}

func normalizeLibraryPath(path string) (string, error) {
	normalized := ""
	if path != "" {
		normalized = filepath.Clean(path)
	}
	switch {
	case path == "":
		return normalized, fmt.Errorf("library path is empty")
	case !utf8.ValidString(path):
		return normalized, fmt.Errorf("library path is not valid UTF-8")
	case strings.IndexByte(path, '\x00') >= 0:
		return normalized, fmt.Errorf("library path contains an embedded NUL byte")
	case !filepath.IsAbs(normalized):
		return normalized, fmt.Errorf("library path %q is not absolute", normalized)
	}
	return normalized, nil
}
