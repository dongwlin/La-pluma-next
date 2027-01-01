package files

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

type penguinStageRecord struct {
	StageID string `json:"stageId"`
	ZoneID  string `json:"zoneId"`
	Code    string `json:"code"`
	APCost  int    `json:"apCost"`
}

type penguinZoneRecord struct {
	ZoneID string `json:"zoneId"`
	Type   string `json:"type"`
}

type penguinMatrixRecord struct {
	StageID  string `json:"stageId"`
	ItemID   string `json:"itemId"`
	Times    int    `json:"times"`
	Quantity int    `json:"quantity"`
}

type penguinDropDocument struct {
	Metadata   penguinMetadataDocument               `json:"metadata"`
	Stages     map[string]penguinStageDocument       `json:"stages"`
	DropMatrix map[string][]penguinDropEntryDocument `json:"dropMatrix"`
}

type penguinMetadataDocument struct {
	UpdatedAt int64  `json:"updatedAt"`
	Source    string `json:"source"`
}

type penguinStageDocument struct {
	Code     string `json:"code"`
	APCost   int    `json:"apCost"`
	ZoneType string `json:"zoneType"`
}

type penguinDropEntryDocument struct {
	StageID  string  `json:"stageId"`
	Expected float64 `json:"expected"`
	Samples  int     `json:"samples"`
}

func buildPenguinReferenceDocuments(stagesRaw, zonesRaw, matrixRaw []byte, now time.Time) (map[string][]byte, error) {
	var stageRecords []penguinStageRecord
	if err := decodeReferencePayload(stagesRaw, &stageRecords); err != nil {
		return nil, err
	}
	var zoneRecords []penguinZoneRecord
	if err := decodeReferencePayload(zonesRaw, &zoneRecords); err != nil {
		return nil, err
	}
	var matrixRecords []penguinMatrixRecord
	trimmedMatrix := bytes.TrimSpace(matrixRaw)
	if len(trimmedMatrix) > 0 && trimmedMatrix[0] == '[' {
		if err := decodeReferencePayload(matrixRaw, &matrixRecords); err != nil {
			return nil, err
		}
	} else {
		var envelope struct {
			Matrix []penguinMatrixRecord `json:"matrix"`
		}
		if err := decodeReferencePayload(matrixRaw, &envelope); err != nil {
			return nil, err
		}
		matrixRecords = envelope.Matrix
	}
	zoneTypes := make(map[string]string, len(zoneRecords))
	for _, zone := range zoneRecords {
		id := strings.TrimSpace(zone.ZoneID)
		if id != "" {
			zoneTypes[id] = strings.TrimSpace(zone.Type)
		}
	}
	stages := make(map[string]penguinStageDocument)
	for _, stage := range stageRecords {
		id := strings.TrimSpace(stage.StageID)
		code := strings.TrimSpace(stage.Code)
		if id == "" || code == "" {
			continue
		}
		zoneType := zoneTypes[strings.TrimSpace(stage.ZoneID)]
		if zoneType == "" {
			zoneType = "UNKNOWN"
		}
		stages[id] = penguinStageDocument{Code: code, APCost: stage.APCost, ZoneType: zoneType}
	}
	if len(stages) == 0 {
		return nil, errors.New("关卡数据为空")
	}
	dropMatrix := make(map[string][]penguinDropEntryDocument)
	for _, row := range matrixRecords {
		stageID := strings.TrimSpace(row.StageID)
		itemID := strings.TrimSpace(row.ItemID)
		if stageID == "" || itemID == "" || row.Times <= 0 || row.Quantity <= 0 {
			continue
		}
		dropMatrix[itemID] = append(dropMatrix[itemID], penguinDropEntryDocument{
			StageID: stageID, Expected: float64(row.Quantity) / float64(row.Times), Samples: row.Times,
		})
	}
	if len(dropMatrix) == 0 {
		return nil, errors.New("掉落矩阵数据为空")
	}
	document := penguinDropDocument{
		Metadata: penguinMetadataDocument{UpdatedAt: now.UnixMilli(), Source: "penguin-stats"},
		Stages:   stages, DropMatrix: dropMatrix,
	}
	data, err := json.Marshal(document)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{"penguin-drop-data.json": data}, nil
}

func validReferenceDocument(name string, data []byte) bool {
	switch name {
	case "operator-materials.json":
		var document struct {
			Operators map[string]json.RawMessage `json:"operators"`
		}
		return json.Unmarshal(data, &document) == nil && len(document.Operators) > 0
	case "material-formulas.json":
		var document map[string]struct {
			Materials map[string]int `json:"materials"`
		}
		if json.Unmarshal(data, &document) != nil {
			return false
		}
		for _, entry := range document {
			if len(entry.Materials) > 0 {
				return true
			}
		}
		return false
	case "materials.json":
		var document struct {
			Materials map[string]json.RawMessage `json:"materials"`
		}
		return json.Unmarshal(data, &document) == nil && len(document.Materials) > 0
	case "penguin-drop-data.json":
		var document struct {
			Stages     map[string]json.RawMessage `json:"stages"`
			DropMatrix map[string]json.RawMessage `json:"dropMatrix"`
		}
		return json.Unmarshal(data, &document) == nil &&
			len(document.Stages) > 0 && len(document.DropMatrix) > 0
	}
	return false
}

func validateReferenceDocuments(group string, docs map[string][]byte) error {
	for _, name := range referenceFilesForGroup(group) {
		data, exists := docs[name]
		if !exists || !validReferenceDocument(name, data) {
			return errors.New("转换结果缺少有效文档")
		}
	}
	return nil
}
