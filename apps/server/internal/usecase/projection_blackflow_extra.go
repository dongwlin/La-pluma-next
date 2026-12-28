package usecase

import "strings"

func (s *blackFlowState) applyWarning(details map[string]any, atMs int64) bool {
	code, ok := stringField(details, "code")
	if !ok {
		return false
	}
	if !s.applyRunRevision(intPtrFromField(details, "run_revision")) {
		return false
	}
	message := stringPtrFromField(details, "message")
	for index := range s.warnings {
		item := s.warnings[index]
		if item.code == code && equalPtrString(item.message, message) {
			return false
		}
	}
	s.warnings = append(s.warnings, blackFlowWarningState{atMs: atMs, code: code, message: message})
	if len(s.warnings) > 20 {
		s.warnings = s.warnings[len(s.warnings)-20:]
	}
	at := atMs
	s.updatedAtMs = &at
	return true
}

func stringArrayFromField(fields map[string]any, key string) []string {
	raw, exists := fields[key]
	if !exists || raw == nil {
		return nil
	}
	switch typed := raw.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				continue
			}
			text = strings.TrimSpace(text)
			if text != "" {
				out = append(out, text)
			}
		}
		return out
	case []string:
		return append([]string{}, typed...)
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return nil
		}
		return []string{trimmed}
	}
	return nil
}

func cloneStringSlice(values []string) []string {
	if values == nil {
		return nil
	}
	return append([]string{}, values...)
}
