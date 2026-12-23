package files

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
)

type TaskResolver struct {
	configDir string
}

func NewTaskResolver(configDir string) *TaskResolver {
	return &TaskResolver{configDir: strings.TrimSpace(configDir)}
}

func (r *TaskResolver) Resolve(taskType string, params json.RawMessage) (json.RawMessage, error) {
	if taskType == "Copilot" {
		return promoteSingleCopilotFile(params)
	}
	if taskType != "Infrast" {
		return params, nil
	}
	trimmed := strings.TrimSpace(string(params))
	if trimmed == "" || trimmed == "null" {
		return params, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(params, &fields); err != nil {
		return nil, errors.New("task params must be a JSON object")
	}
	rawFilename, ok := fields["filename"]
	if !ok {
		return params, nil
	}
	var filename string
	if err := json.Unmarshal(rawFilename, &filename); err != nil {
		return nil, errors.New("filename must be a string")
	}
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return params, nil
	}
	root := r.infrastRoot()
	if root == "" {
		return nil, errors.New("MAA_CONFIG_DIR is not available")
	}
	resolved, err := resolveWithin(root, filename)
	if err != nil {
		return nil, err
	}
	encodedFilename, err := json.Marshal(resolved)
	if err != nil {
		return nil, err
	}
	fields["filename"] = encodedFilename
	return json.Marshal(fields)
}

func promoteSingleCopilotFile(params json.RawMessage) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(params))
	if trimmed == "" || trimmed == "null" {
		return params, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(params, &fields); err != nil {
		return nil, errors.New("task params must be a JSON object")
	}
	if rawList, ok := fields["copilot_list"]; ok && strings.TrimSpace(string(rawList)) != "" && strings.TrimSpace(string(rawList)) != "null" {
		return params, nil
	}
	rawFilename, ok := fields["filename"]
	if !ok {
		return params, nil
	}
	var filename string
	if err := json.Unmarshal(rawFilename, &filename); err != nil {
		return nil, errors.New("filename must be a string")
	}
	filename = strings.TrimSpace(filename)
	if filename == "" {
		return params, nil
	}
	list, err := json.Marshal([]map[string]any{{"id": 0, "filename": filename}})
	if err != nil {
		return nil, err
	}
	delete(fields, "filename")
	fields["copilot_list"] = list
	return json.Marshal(fields)
}

func (r *TaskResolver) infrastRoot() string {
	if r.configDir == "" {
		return ""
	}
	return filepath.Join(r.configDir, "infrast")
}

func resolveWithin(root, filename string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	var candidate string
	if filepath.IsAbs(filename) {
		candidate = filepath.Clean(filename)
	} else {
		clean := filepath.Clean(filename)
		if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return "", errors.New("filename escapes the infrast directory")
		}
		candidate = filepath.Join(rootAbs, clean)
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, candidateAbs)
	if err != nil {
		return "", err
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("filename escapes the infrast directory")
	}
	return candidateAbs, nil
}
