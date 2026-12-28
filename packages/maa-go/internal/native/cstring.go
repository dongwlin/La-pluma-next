package native

import "unicode/utf8"

func CString(s string) (*byte, []byte) {
	buf := make([]byte, len(s)+1)
	copy(buf, s)
	return &buf[0], buf
}

func CopyBoundedString(p *byte, maxBytes int64) (string, bool) {
	raw, ok := CopyBounded(p, maxBytes)
	if !ok || !utf8.Valid(raw) {
		return "", false
	}
	return string(raw), true
}
