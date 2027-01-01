package files

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type gameDataCharacterTable map[string]gameDataCharacter

type gameDataCharacter struct {
	Name            string                   `json:"name"`
	Rarity          json.RawMessage          `json:"rarity"`
	Profession      string                   `json:"profession"`
	IsNotObtainable bool                     `json:"isNotObtainable"`
	Phases          []gameDataCharacterPhase `json:"phases"`
}

type gameDataCharacterPhase struct {
	EvolveCost []gameDataEvolveCost `json:"evolveCost"`
}

type gameDataEvolveCost struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
	Type  string `json:"type"`
}

type gameDataItemTable struct {
	Items map[string]gameDataItem `json:"items"`
}

type gameDataItem struct {
	Name         string          `json:"name"`
	Rarity       json.RawMessage `json:"rarity"`
	IconID       string          `json:"iconId"`
	ClassifyType string          `json:"classifyType"`
	ItemType     string          `json:"itemType"`
}

type gameDataBuildingData struct {
	WorkshopFormulas map[string]gameDataWorkshopFormula `json:"workshopFormulas"`
}

type gameDataWorkshopFormula struct {
	SortID int                   `json:"sortId"`
	ItemID string                `json:"itemId"`
	Count  int                   `json:"count"`
	Costs  []gameDataFormulaCost `json:"costs"`
}

type gameDataFormulaCost struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
	Type  string `json:"type"`
}

type operatorMaterialsDocument struct {
	Operators map[string]operatorMaterialsEntry `json:"operators"`
}

type operatorMaterialsEntry struct {
	ID         string                     `json:"id"`
	Name       string                     `json:"name"`
	Rarity     int                        `json:"rarity"`
	Profession string                     `json:"profession"`
	Elite1     *trainingElitePlanDocument `json:"elite1,omitempty"`
	Elite2     *trainingElitePlanDocument `json:"elite2,omitempty"`
}

type trainingElitePlanDocument struct {
	LMD       int                                   `json:"lmd,omitempty"`
	Materials []trainingMaterialRequirementDocument `json:"materials,omitempty"`
	Chips     []trainingMaterialRequirementDocument `json:"chips,omitempty"`
}

type trainingMaterialRequirementDocument struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type materialFormulasDocument map[string]materialFormulaDocument

type materialFormulaDocument struct {
	Materials map[string]int `json:"materials"`
}

type materialsDocument struct {
	Materials map[string]materialDefinitionDocument `json:"materials"`
}

type materialDefinitionDocument struct {
	Name   string `json:"name"`
	Rarity int    `json:"rarity"`
	IconID string `json:"iconId"`
}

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

func buildGameDataReferenceDocuments(characterRaw, itemRaw, buildingRaw []byte) (map[string][]byte, error) {
	var characters gameDataCharacterTable
	if err := decodeReferencePayload(characterRaw, &characters); err != nil {
		return nil, err
	}
	var items gameDataItemTable
	if err := decodeReferencePayload(itemRaw, &items); err != nil {
		return nil, err
	}
	var building gameDataBuildingData
	if err := decodeReferencePayload(buildingRaw, &building); err != nil {
		return nil, err
	}
	operatorData, err := buildOperatorMaterialsDocument(characters, items)
	if err != nil {
		return nil, err
	}
	formulaData, err := buildMaterialFormulasDocument(building)
	if err != nil {
		return nil, err
	}
	materialData, err := buildMaterialsDocument(items)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"operator-materials.json": operatorData,
		"material-formulas.json":  formulaData,
		"materials.json":          materialData,
	}, nil
}

func buildOperatorMaterialsDocument(characters gameDataCharacterTable, items gameDataItemTable) ([]byte, error) {
	operators := make(map[string]operatorMaterialsEntry)
	for key, character := range characters {
		id := strings.TrimSpace(key)
		name := strings.TrimSpace(character.Name)
		profession := strings.TrimSpace(character.Profession)
		if id == "" || name == "" || character.IsNotObtainable || len(character.Phases) == 0 {
			continue
		}
		if strings.EqualFold(profession, "TOKEN") || strings.EqualFold(profession, "TRAP") {
			continue
		}
		rarity, ok := normalizeGameDataRarity(character.Rarity)
		if !ok {
			continue
		}
		entry := operatorMaterialsEntry{ID: id, Name: name, Rarity: rarity, Profession: profession}
		if len(character.Phases) > 1 {
			entry.Elite1 = buildTrainingElitePlan(character.Phases[1].EvolveCost, rarity, 1, items)
		}
		if len(character.Phases) > 2 {
			entry.Elite2 = buildTrainingElitePlan(character.Phases[2].EvolveCost, rarity, 2, items)
		}
		operators[id] = entry
	}
	if len(operators) == 0 {
		return nil, errors.New("干员材料数据为空")
	}
	return json.Marshal(operatorMaterialsDocument{Operators: operators})
}

func buildTrainingElitePlan(costs []gameDataEvolveCost, rarity, elite int, items gameDataItemTable) *trainingElitePlanDocument {
	lmd := elitePromotionLMD(rarity, elite)
	plan := &trainingElitePlanDocument{LMD: lmd}
	for _, cost := range costs {
		id := strings.TrimSpace(cost.ID)
		if id == "" || cost.Count <= 0 {
			continue
		}
		item := items.Items[id]
		name := strings.TrimSpace(item.Name)
		if name == "" {
			name = id
		}
		requirement := trainingMaterialRequirementDocument{ID: id, Name: name, Count: cost.Count}
		if isChipReferenceItem(id, item) {
			plan.Chips = append(plan.Chips, requirement)
		} else {
			plan.Materials = append(plan.Materials, requirement)
		}
	}
	if lmd == 0 && len(plan.Materials) == 0 && len(plan.Chips) == 0 {
		return nil
	}
	return plan
}

func elitePromotionLMD(rarity, elite int) int {
	switch rarity {
	case 3:
		if elite == 1 {
			return 10000
		}
	case 4:
		if elite == 1 {
			return 15000
		}
		if elite == 2 {
			return 60000
		}
	case 5:
		if elite == 1 {
			return 20000
		}
		if elite == 2 {
			return 120000
		}
	case 6:
		if elite == 1 {
			return 30000
		}
		if elite == 2 {
			return 180000
		}
	}
	return 0
}

func isChipReferenceItem(id string, item gameDataItem) bool {
	if strings.HasPrefix(id, "32") {
		return true
	}
	classify := strings.ToLower(strings.TrimSpace(item.ClassifyType))
	itemType := strings.ToLower(strings.TrimSpace(item.ItemType))
	return strings.Contains(classify, "chip") || strings.Contains(itemType, "chip")
}

func buildMaterialFormulasDocument(building gameDataBuildingData) ([]byte, error) {
	keys := make([]string, 0, len(building.WorkshopFormulas))
	for key := range building.WorkshopFormulas {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	type formulaCandidate struct {
		key     string
		sortID  int
		formula gameDataWorkshopFormula
	}
	selected := make(map[string]formulaCandidate)
	for _, key := range keys {
		formula := building.WorkshopFormulas[key]
		itemID := strings.TrimSpace(formula.ItemID)
		if itemID == "" || len(formula.Costs) == 0 {
			continue
		}
		current, exists := selected[itemID]
		if !exists || formula.SortID < current.sortID ||
			(formula.SortID == current.sortID && key < current.key) {
			selected[itemID] = formulaCandidate{key: key, sortID: formula.SortID, formula: formula}
		}
	}
	formulas := make(map[string]materialFormulaDocument)
	for itemID, candidate := range selected {
		materials := make(map[string]int)
		for _, cost := range candidate.formula.Costs {
			costID := strings.TrimSpace(cost.ID)
			if costID == "" || cost.Count <= 0 {
				continue
			}
			materials[costID] += cost.Count
		}
		if len(materials) == 0 {
			continue
		}
		formulas[itemID] = materialFormulaDocument{Materials: materials}
	}
	if len(formulas) == 0 {
		return nil, errors.New("材料配方数据为空")
	}
	return json.Marshal(materialFormulasDocument(formulas))
}

func buildMaterialsDocument(items gameDataItemTable) ([]byte, error) {
	definitions := make(map[string]materialDefinitionDocument)
	for key, item := range items.Items {
		id := strings.TrimSpace(key)
		name := strings.TrimSpace(item.Name)
		if id == "" || name == "" || !isMaterialDefinitionItem(id, item) {
			continue
		}
		rarity, _ := normalizeGameDataRarity(item.Rarity)
		definitions[id] = materialDefinitionDocument{
			Name: name, Rarity: rarity, IconID: strings.TrimSpace(item.IconID),
		}
	}
	if len(definitions) == 0 {
		return nil, errors.New("材料定义数据为空")
	}
	return json.Marshal(materialsDocument{Materials: definitions})
}

func isMaterialDefinitionItem(id string, item gameDataItem) bool {
	if isChipReferenceItem(id, item) {
		return true
	}
	classify := strings.ToUpper(strings.TrimSpace(item.ClassifyType))
	itemType := strings.ToUpper(strings.TrimSpace(item.ItemType))
	return classify == "MATERIAL" || itemType == "MATERIAL"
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

func normalizeGameDataRarity(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return 0, false
	}
	switch typed := value.(type) {
	case string:
		trimmed := strings.ToUpper(strings.TrimSpace(typed))
		trimmed = strings.TrimPrefix(trimmed, "TIER_")
		number, err := strconv.Atoi(trimmed)
		if err != nil || number < 1 || number > 6 {
			return 0, false
		}
		return number, true
	case float64:
		if typed != math.Trunc(typed) {
			return 0, false
		}
		number := int(typed)
		if number >= 0 && number <= 5 {
			return number + 1, true
		}
		if number == 6 {
			return 6, true
		}
	}
	return 0, false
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
