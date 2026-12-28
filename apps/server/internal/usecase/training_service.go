package usecase

import (
	"context"
	"math"
	"sort"
	"strings"
	"sync"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type TrainingService struct {
	settings    SettingsRepository
	profiles    ProfileRepository
	data        *DataService
	assets      OperatorCatalog
	reference   TrainingReference
	clock       clock.Clock
	defaultType string
	scheduler   ScheduleSyncer
	mu          sync.Mutex
}

func (s *TrainingService) SetScheduler(syncer ScheduleSyncer) {
	s.scheduler = syncer
}

func NewTrainingService(settings SettingsRepository, profiles ProfileRepository, data *DataService, assets OperatorCatalog, reference TrainingReference, c clock.Clock, defaultType string) *TrainingService {
	return &TrainingService{
		settings: settings, profiles: profiles, data: data, assets: assets,
		reference: reference, clock: c, defaultType: defaultType,
	}
}

func (s *TrainingService) GetQueue(ctx context.Context, profileID string) (TrainingQueueSnapshot, *fault.Error) {
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
	if profileErr != nil {
		return TrainingQueueSnapshot{}, profileErr
	}
	clientType := profileClientType(profileItem, s.defaultType)
	now := s.clock.Now()
	day, _ := gameDay(now, clientType)
	root, _, _, err := s.loadTrainingRoot(ctx)
	if err != nil {
		return TrainingQueueSnapshot{}, fault.Internal("读取训练队列失败")
	}
	doc := trainingProfileDoc(root, profileItem.ID, isoMillis(now.UnixMilli()))
	snapshot, snapshotErr := s.buildQueueSnapshot(ctx, profileItem.ID, profileItem.Name, clientType, day, doc)
	if snapshotErr != nil {
		return TrainingQueueSnapshot{}, snapshotErr
	}
	snapshot.FlowSync = s.computeQueueFlowSync(ctx, profileItem.Name, string(profileItem.TaskFlow), doc)
	return snapshot, nil
}

func (s *TrainingService) buildQueueSnapshot(ctx context.Context, profileID, profileName, clientType, day string, doc map[string]any) (TrainingQueueSnapshot, *fault.Error) {
	queue := trainingDocQueue(doc)
	settings := trainingDocSettings(doc)
	materialsData := s.loadOperatorMaterials(ctx)
	depotCounts := s.depotCounts(ctx, profileID)
	views := make([]TrainingQueueItemView, 0, len(queue))
	for _, item := range queue {
		view, viewErr := s.enrichQueueItem(ctx, profileID, item, materialsData, depotCounts)
		if viewErr != nil {
			return TrainingQueueSnapshot{}, viewErr
		}
		views = append(views, view)
	}
	lastUpdated, _ := stringField(doc, "lastUpdated")
	if lastUpdated == "" {
		lastUpdated = isoMillis(s.clock.Now().UnixMilli())
	}
	return TrainingQueueSnapshot{
		ProfileID: profileID, Revision: trainingQueueRevision(queue), Queue: views,
		Settings: settings, LastUpdated: lastUpdated, GameDate: day, ClientType: clientType,
		FlowSync: TrainingFlowSync{Status: "not_applied", FlowName: flowNameFor(profileName), TaskName: "理智作战", Mode: "current"},
	}, nil
}

func (s *TrainingService) enrichQueueItem(ctx context.Context, profileID string, item map[string]any, materialsData map[string]OperatorMaterialData, depotCounts map[string]int) (TrainingQueueItemView, *fault.Error) {
	operatorID, _ := stringField(item, "operatorId")
	currentElite, _ := intField(item, "currentElite")
	targetElite, _ := intField(item, "targetElite")
	if targetElite == 0 {
		targetElite = 2
	}
	priority, _ := intField(item, "priority")
	status, _ := stringField(item, "status")
	addedAt, _ := stringField(item, "addedAt")
	opData, ok := materialsData[operatorID]
	view := TrainingQueueItemView{
		OperatorID: operatorID, CurrentElite: currentElite, TargetElite: targetElite,
		Priority: priority, Status: status, AddedAt: addedAt,
		Operator:  map[string]any{"id": operatorID, "name": operatorID},
		Materials: []TrainingMaterialNeed{}, Progress: 0,
	}
	if ok {
		view.Operator = map[string]any{
			"id": operatorID, "name": opData.Name, "rarity": opData.Rarity, "profession": opData.Profession,
		}
		calc := calculateOperatorMaterials(operatorID, opData, currentElite, targetElite, depotCounts)
		view.Materials = calc.Materials
		view.LMD = calc.LMD
		view.IsComplete = calc.IsComplete
		view.Progress = trainingProgress(calc)
		view.Extra = nil
	} else {
		view.LMD = LMDRequirement{Have: depotCounts["4001"]}
		if placed := s.operatorFallback(ctx, profileID, operatorID); placed != nil {
			view.Operator = placed
		}
	}
	return view, nil
}

func (s *TrainingService) operatorFallback(ctx context.Context, profileID, operatorID string) map[string]any {
	if s.assets != nil {
		for _, item := range s.assets.ListOperators(ctx) {
			if item.ID == operatorID {
				return map[string]any{
					"id": item.ID, "name": item.Name, "rarity": item.Rarity, "profession": item.Profession,
				}
			}
		}
	}
	if s.data != nil {
		if box, err := s.data.OperBox(ctx, profileID); err == nil {
			for _, entry := range box.Data {
				id, _ := stringField(entry, "id")
				if id != operatorID {
					continue
				}
				name, _ := stringField(entry, "name")
				rarity, _ := intField(entry, "rarity")
				return map[string]any{"id": id, "name": name, "rarity": rarity}
			}
		}
	}
	return nil
}

func trainingProgress(calc TrainingMaterialCalculation) int {
	totalNeeded := float64(0)
	totalStill := float64(0)
	for _, material := range calc.Materials {
		totalNeeded += float64(material.Needed)
		totalStill += float64(material.StillNeeded)
	}
	totalNeeded += float64(calc.LMD.Needed) / 1000
	totalStill += float64(calc.LMD.StillNeeded) / 1000
	if totalNeeded == 0 {
		return 100
	}
	progress := ((totalNeeded - totalStill) / totalNeeded) * 100
	progress = math.Round(progress)
	if progress < 0 {
		return 0
	}
	if progress > 100 {
		return 100
	}
	return int(progress)
}

func (s *TrainingService) depotCounts(ctx context.Context, profileID string) map[string]int {
	counts := map[string]int{}
	if s.data == nil {
		return counts
	}
	depot, err := s.data.Depot(ctx, profileID)
	if err != nil {
		return counts
	}
	for _, item := range depot.Items {
		counts[item.ID] = item.Count
	}
	return counts
}

type TrainingQueueUpdateInput struct {
	ProfileID   string
	Revision    string
	HasRevision bool
	Queue       []map[string]any
	HasQueue    bool
	Settings    map[string]any
	HasSettings bool
}

func (s *TrainingService) UpdateQueue(ctx context.Context, input TrainingQueueUpdateInput) (TrainingQueueSnapshot, *fault.Error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	profileItem, profileErr := lookupProfile(ctx, s.profiles, input.ProfileID)
	if profileErr != nil {
		return TrainingQueueSnapshot{}, profileErr
	}
	now := s.clock.Now()
	nowISO := isoMillis(now.UnixMilli())
	var currentRevision string
	updateErr := s.updateTrainingDoc(ctx, profileItem.ID, func(doc map[string]any) *fault.Error {
		currentQueue := trainingDocQueue(doc)
		currentRevision = trainingQueueRevision(currentQueue)
		if input.HasRevision && strings.TrimSpace(input.Revision) != currentRevision {
			return fault.Conflict("training.revision_conflict", "训练队列已被更新", "revision 与当前队列不一致")
		}
		if input.HasQueue {
			raw := make([]any, len(input.Queue))
			for index, entry := range input.Queue {
				raw[index] = entry
			}
			queue, queueErr := normalizeTrainingQueue(raw, nowISO)
			if queueErr != nil {
				return queueErr
			}
			asAny := make([]any, len(queue))
			for index, entry := range queue {
				asAny[index] = entry
			}
			doc["queue"] = asAny
		}
		if input.HasSettings {
			settings, settingsErr := mergeTrainingSettings(trainingDocSettings(doc), input.Settings)
			if settingsErr != nil {
				return settingsErr
			}
			doc["settings"] = settings
		}
		return nil
	})
	if updateErr != nil {
		return TrainingQueueSnapshot{}, updateErr
	}
	if input.HasQueue {
		if _, syncErr := s.syncTrainingFlowLocked(ctx, profileItem); syncErr != nil {
			return TrainingQueueSnapshot{}, syncErr
		}
	}
	return s.GetQueue(ctx, profileItem.ID)
}

type TrainingOperatorFilters struct {
	Rarity      int
	Profession  string
	Owned       *bool
	NeedsElite2 bool
	Status      string
}

func (s *TrainingService) ListOperators(ctx context.Context, profileID string, filters TrainingOperatorFilters) (TrainingOperatorList, *fault.Error) {
	profileItem, profileErr := lookupProfile(ctx, s.profiles, profileID)
	if profileErr != nil {
		return TrainingOperatorList{}, profileErr
	}
	box, boxErr := s.data.OperBox(ctx, profileItem.ID)
	if boxErr != nil {
		return TrainingOperatorList{}, fault.Internal("读取干员识别快照失败")
	}
	materialsData := s.loadOperatorMaterials(ctx)
	ownedMap := map[string]map[string]any{}
	for _, entry := range box.Data {
		id, _ := stringField(entry, "id")
		if id != "" {
			ownedMap[id] = entry
		}
	}
	catalogOwners := map[string]bool{}
	for _, entry := range box.AllOpers {
		id, _ := stringField(entry, "id")
		if id == "" {
			continue
		}
		own, ok := boolField(entry, "own")
		if !ok {
			own, _ = boolField(entry, "owned")
		}
		catalogOwners[id] = own
	}
	base := []OperatorView{}
	if s.assets != nil {
		base = s.assets.ListOperators(ctx)
	}
	if len(base) == 0 {
		seen := map[string]struct{}{}
		for id := range catalogOwners {
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			owned := ownedMap[id]
			name, _ := stringField(owned, "name")
			if name == "" {
				name = id
			}
			rarity, _ := intField(owned, "rarity")
			base = append(base, OperatorView{ID: id, Name: name, Rarity: rarity})
		}
		for id, owned := range ownedMap {
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			name, _ := stringField(owned, "name")
			if name == "" {
				name = id
			}
			rarity, _ := intField(owned, "rarity")
			base = append(base, OperatorView{ID: id, Name: name, Rarity: rarity})
		}
	}
	hasSnapshot := box.Recognition.Status != "missing"
	candidates := make([]TrainingOperatorCandidate, 0, len(base))
	unknown := 0
	ownedCount := 0
	missing := make([]string, 0)
	for _, operatorItem := range base {
		ownership := "unowned"
		ownedInfo, inOwned := ownedMap[operatorItem.ID]
		catalogOwn, inCatalog := catalogOwners[operatorItem.ID]
		switch {
		case inOwned:
			ownership = "owned"
			ownedCount++
		case !hasSnapshot:
			ownership = "unknown"
		case box.Recognition.Status == "complete":
			ownership = "unowned"
		case inCatalog && catalogOwn:
			ownership = "owned"
			ownedCount++
		default:
			ownership = "unknown"
		}
		if ownership == "unknown" {
			unknown++
			missing = append(missing, operatorItem.ID)
		}
		currentElite := 0
		currentLevel := 0
		potential := 0
		name := operatorItem.Name
		rarity := operatorItem.Rarity
		if inOwned {
			if value, ok := intField(ownedInfo, "elite"); ok {
				currentElite = value
			}
			if value, ok := intField(ownedInfo, "level"); ok {
				currentLevel = value
			}
			if value, ok := intField(ownedInfo, "potential"); ok {
				potential = value
			}
			if value, ok := stringField(ownedInfo, "name"); ok {
				name = value
			}
			if value, ok := intField(ownedInfo, "rarity"); ok && value > 0 {
				rarity = value
			}
		}
		opData, hasData := materialsData[operatorItem.ID]
		profession := operatorItem.Profession
		if hasData && opData.Profession != "" {
			profession = opData.Profession
		}
		disabled := ""
		switch {
		case ownership == "unknown":
			disabled = "unrecognized"
		case ownership != "owned":
			disabled = "unowned"
		case !hasData:
			disabled = "missing_material_data"
		case currentElite >= 2:
			disabled = "already_elite2"
		}
		materials := map[string]*TrainingElitePlan(nil)
		if hasData {
			materials = map[string]*TrainingElitePlan{"elite1": opData.Elite1, "elite2": opData.Elite2}
		}
		var disabledPtr *string
		if disabled != "" {
			disabledPtr = &disabled
		}
		trainingStatus := "trainable"
		if disabled != "" {
			trainingStatus = disabled
		}
		candidate := TrainingOperatorCandidate{
			ID: operatorItem.ID, Name: name, Rarity: rarity, Profession: profession,
			Position: operatorItem.Position, CurrentElite: currentElite, CurrentLevel: currentLevel,
			TargetElite: 2, Owned: ownership == "owned", Ownership: ownership, Potential: potential,
			HasMaterialData: hasData, Materials: materials, CanTrain: disabled == "",
			DisabledReason: disabledPtr, TrainingStatus: trainingStatus,
		}
		if filters.Rarity > 0 && candidate.Rarity != filters.Rarity {
			continue
		}
		if filters.Profession != "" && candidate.Profession != filters.Profession {
			continue
		}
		if filters.Owned != nil && candidate.Owned != *filters.Owned {
			continue
		}
		if filters.NeedsElite2 && candidate.Owned && candidate.CurrentElite >= 2 {
			continue
		}
		switch filters.Status {
		case "trainable":
			if !candidate.CanTrain {
				continue
			}
		case "owned":
			if !candidate.Owned {
				continue
			}
		case "", "all":
		default:
			return TrainingOperatorList{}, fault.Validation("/status", "validation.invalid_argument", "status 必须是 trainable、owned 或 all")
		}
		candidates = append(candidates, candidate)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		left, right := candidates[i], candidates[j]
		if left.CanTrain != right.CanTrain {
			return left.CanTrain
		}
		if left.Owned != right.Owned {
			return left.Owned
		}
		if left.Rarity != right.Rarity {
			return left.Rarity > right.Rarity
		}
		if left.CurrentElite != right.CurrentElite {
			return left.CurrentElite < right.CurrentElite
		}
		return left.Name < right.Name
	})
	status := "partial"
	if !hasSnapshot {
		status = "missing"
	} else if box.Recognition.Status == "complete" {
		status = "complete"
	}
	sort.Strings(missing)
	summary := TrainingOperatorRecognitionSummary{
		Status: status, RecognizedAt: box.CapturedAt, Total: len(base), Owned: ownedCount,
		Unknown: unknown, Missing: missing,
	}
	return TrainingOperatorList{
		ProfileID: profileItem.ID, Operators: candidates, Count: len(candidates), Recognition: summary,
	}, nil
}
