package legacy

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
)

type legacyProfileRef struct {
	ID   string
	Name string
}

type discovery struct {
	Profiles       []legacyProfileRef
	ActiveID       string
	Synthetic      bool
	MarkerPath     string
	MarkerUsed     bool
	MarkerPlanID   string
	SourceRevision *int64
}

func legacySyntheticID(label string) string {
	sum := sha256.Sum256([]byte("la-pluma:legacy:" + label))
	bytes := sum[:16]
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	hexed := hex.EncodeToString(bytes)
	return hexed[0:8] + "-" + hexed[8:12] + "-" + hexed[12:16] + "-" + hexed[16:20] + "-" + hexed[20:32]
}

func (im *Importer) discoverProfiles() discovery {
	result := discovery{MarkerPath: filepath.Join(im.userConfigsDir(), ".execution-profiles-migration.json")}
	docPath := filepath.Join(im.userConfigsDir(), "execution-profiles.json")
	if obj, err := readJSONObject(docPath); err == nil {
		if version, ok := finiteInt(obj["version"]); ok && version == 2 {
			if profilesRaw, ok := obj["profiles"].([]any); ok {
				seen := map[string]struct{}{}
				profiles := make([]legacyProfileRef, 0, len(profilesRaw))
				for _, item := range profilesRaw {
					record, ok := item.(map[string]any)
					if !ok {
						continue
					}
					id, _ := record["id"].(string)
					if !isUUIDv4(id) {
						continue
					}
					if _, dup := seen[id]; dup {
						continue
					}
					seen[id] = struct{}{}
					name, _ := record["name"].(string)
					profiles = append(profiles, legacyProfileRef{ID: id, Name: name})
				}
				if len(profiles) > 0 {
					result.Profiles = profiles
					active, _ := obj["activeProfileId"].(string)
					if _, ok := seen[active]; ok {
						result.ActiveID = active
					} else {
						result.ActiveID = profiles[0].ID
					}
					if revision, ok := finiteInt(obj["revision"]); ok {
						result.SourceRevision = &revision
					}
					return result
				}
			}
		}
	}
	markerPath := result.MarkerPath
	if obj, err := readJSONObject(markerPath); err == nil {
		if version, ok := finiteInt(obj["version"]); ok && version == 1 {
			profileID, _ := obj["profileId"].(string)
			planID, _ := obj["planId"].(string)
			if isUUIDv4(profileID) && isUUIDv4(planID) {
				result.Profiles = []legacyProfileRef{{ID: profileID, Name: "默认配置"}}
				result.ActiveID = profileID
				result.Synthetic = true
				result.MarkerUsed = true
				result.MarkerPlanID = planID
				return result
			}
		}
	}
	automationPath := filepath.Join(im.userConfigsDir(), "automation-tasks.json")
	if fileExists(automationPath) {
		profileID := legacySyntheticID("profile")
		result.Profiles = []legacyProfileRef{{ID: profileID, Name: "默认配置"}}
		result.ActiveID = profileID
		result.Synthetic = true
		result.MarkerPlanID = legacySyntheticID("plan")
		return result
	}
	return result
}
