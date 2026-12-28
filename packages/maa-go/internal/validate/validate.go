package validate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var ErrInvalidInput = errors.New("maa: invalid input")

func String(field, value string, allowEmpty bool, max int64) error {
	switch {
	case value == "" && !allowEmpty:
		return fmt.Errorf("maa: %s must not be empty: %w", field, ErrInvalidInput)
	case !utf8.ValidString(value):
		return fmt.Errorf("maa: %s is not valid UTF-8: %w", field, ErrInvalidInput)
	case strings.IndexByte(value, '\x00') >= 0:
		return fmt.Errorf("maa: %s contains an embedded NUL byte: %w", field, ErrInvalidInput)
	case int64(len(value)) > max:
		return fmt.Errorf("maa: %s length %d exceeds MaxInputBytes %d: %w", field, len(value), max, ErrInvalidInput)
	}
	return nil
}

func Path(field, value string, max int64) error {
	if err := String(field, value, false, max); err != nil {
		return err
	}
	if !filepath.IsAbs(value) {
		return fmt.Errorf("maa: %s %q is not an absolute path: %w", field, value, ErrInvalidInput)
	}
	return nil
}

func JSONObject(field string, raw json.RawMessage, max int64) error {
	switch {
	case bytes.IndexByte(raw, 0x00) >= 0:
		return fmt.Errorf("maa: %s contains a literal NUL byte: %w", field, ErrInvalidInput)
	case !utf8.Valid(raw):
		return fmt.Errorf("maa: %s is not valid UTF-8: %w", field, ErrInvalidInput)
	case int64(len(raw)) > max:
		return fmt.Errorf("maa: %s length %d exceeds MaxInputBytes %d: %w", field, len(raw), max, ErrInvalidInput)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("maa: %s is not valid JSON (%w): %w", field, err, ErrInvalidInput)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("maa: %s must be a JSON object, got %v: %w", field, tok, ErrInvalidInput)
	}
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("maa: %s is not a complete JSON object (%w): %w", field, err, ErrInvalidInput)
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
		}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("maa: %s has trailing content after the JSON object: %w", field, ErrInvalidInput)
	}
	return nil
}
