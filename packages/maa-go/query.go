package maa

import (
	"fmt"
	"runtime"

	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/native"
	"github.com/dongwlin/La-pluma-next/packages/maa-go/internal/validate"
)

// Log writes a message through the process-global AsstLog. The call has no
// success code; nil only means it was issued. It returns ErrClosed after Close.
func (c *Core) Log(level, message string) error {
	if c == nil || c.done == nil {
		return ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != coreOpen {
		return ErrClosed
	}
	if err := validate.String("level", level, true, c.limits.MaxInputBytes); err != nil {
		return err
	}
	if err := validate.String("message", message, true, c.limits.MaxInputBytes); err != nil {
		return err
	}
	lv, lvBuf := native.CString(level)
	msg, msgBuf := native.CString(message)
	c.table.Functions().Log(lv, msg)
	runtime.KeepAlive(lvBuf)
	runtime.KeepAlive(msgBuf)
	return nil
}

// MapLevelKey looks up a map level. found is false when every native field is
// NULL. Partial NULL, missing NUL or invalid UTF-8 return ErrOutputInvalid.
func (c *Core) MapLevelKey(key string) (MapLevelKey, bool, error) {
	if c == nil || c.done == nil {
		return MapLevelKey{}, false, ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != coreOpen {
		return MapLevelKey{}, false, ErrClosed
	}
	if !c.caps.MapLevelKey {
		return MapLevelKey{}, false, fmt.Errorf("maa: AsstGetMapLevelKey is not available: %w", ErrUnsupported)
	}
	if err := validate.String("key", key, true, c.limits.MaxInputBytes); err != nil {
		return MapLevelKey{}, false, err
	}

	k, kBuf := native.CString(key)
	raw := c.table.Functions().GetMapLevelKey(k)
	runtime.KeepAlive(kBuf)

	pointers := [4]*byte{raw.StageID, raw.Code, raw.LevelID, raw.Name}
	nulls := 0
	for _, p := range pointers {
		if p == nil {
			nulls++
		}
	}
	switch nulls {
	case 4:
		return MapLevelKey{}, false, nil
	case 0:
	default:
		return MapLevelKey{}, false, fmt.Errorf("maa: MapLevelKey returned %d of 4 null fields: %w", nulls, ErrOutputInvalid)
	}

	fields := [4]struct {
		name string
		p    *byte
	}{
		{"MapLevelKey.StageID", raw.StageID},
		{"MapLevelKey.Code", raw.Code},
		{"MapLevelKey.LevelID", raw.LevelID},
		{"MapLevelKey.Name", raw.Name},
	}
	texts := [4]string{}
	for i, field := range fields {
		s, err := borrowedStringField(field.name, field.p, borrowedStringLimit)
		if err != nil {
			return MapLevelKey{}, false, err
		}
		texts[i] = s
	}
	return MapLevelKey{StageID: texts[0], Code: texts[1], LevelID: texts[2], Name: texts[3]}, true, nil
}

// ItemName looks up an item name. An empty name is a normal result; a NULL
// native pointer or invalid UTF-8 returns ErrOutputInvalid.
func (c *Core) ItemName(id string) (string, error) {
	if c == nil || c.done == nil {
		return "", ErrClosed
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.state != coreOpen {
		return "", ErrClosed
	}
	if !c.caps.ItemName {
		return "", fmt.Errorf("maa: AsstGetItemName is not available: %w", ErrUnsupported)
	}
	if err := validate.String("id", id, true, c.limits.MaxInputBytes); err != nil {
		return "", err
	}

	p, pBuf := native.CString(id)
	raw := c.table.Functions().GetItemName(p)
	runtime.KeepAlive(pBuf)
	if raw == nil {
		return "", fmt.Errorf("maa: AsstGetItemName returned a null pointer: %w", ErrOutputInvalid)
	}
	return borrowedStringField("ItemName", raw, borrowedStringLimit)
}

func borrowedStringField(field string, p *byte, limit int) (string, error) {
	s, ok := native.CopyBoundedString(p, int64(limit))
	if !ok {
		return "", fmt.Errorf("maa: %s must be valid UTF-8 terminated by NUL within %d bytes: %w", field, limit, ErrOutputInvalid)
	}
	return s, nil
}
