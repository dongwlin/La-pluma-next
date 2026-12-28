package maacore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/dongwlin/La-pluma-next/packages/maa-go"
)

type resourceLoader struct {
	mu     sync.Mutex
	loaded map[string]bool
}

func (c *Core) ensurePlatformResource(nativeCore *maa.Core, platform string) error {
	key := strings.ToLower(strings.TrimSpace(platform))
	if key == "" {
		return nil
	}
	if c.resources == nil {
		c.resources = &resourceLoader{loaded: map[string]bool{}}
	}
	c.resources.mu.Lock()
	defer c.resources.mu.Unlock()
	if c.resources.loaded[key] {
		return nil
	}
	root := platformResourceRoot(c.opts.ResourceRoot, platform)
	if root == "" {
		return fmt.Errorf("maacore: platform_diff/%s resource not found under %s", platform, c.opts.ResourceRoot)
	}
	if err := nativeCore.LoadResource(root); err != nil {
		return err
	}
	c.resources.loaded[key] = true
	return nil
}

func platformResourceRoot(resourceRoot, platform string) string {
	candidates := []string{
		filepath.Join(resourceRoot, "resource", "platform_diff", platform),
		filepath.Join(resourceRoot, "platform_diff", platform),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(filepath.Join(candidate, "resource")); err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}
