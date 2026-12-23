package usecase

const blackFlowNodeIdentityLimit = 32

func isBlackFlowEvent(what string) bool {
	switch what {
	case "BlackFlowMapSummary", "BlackFlowRoutingDecision", "BlackFlowNodeResolution",
		"BlackFlowMilestoneChanged", "BlackFlowStrategyStarted", "BlackFlowStrategyResult",
		"BlackFlowRoutingWarning":
		return true
	}
	return false
}

type blackFlowNodeIdentity struct {
	name     *string
	nodeType *string
}

type blackFlowActionPointsState struct {
	before *int
	after  *int
	atMs   *int64
}

type blackFlowRouteState struct {
	atMs                 *int64
	floor                *int
	targetID             *string
	landingID            *string
	movement             *string
	actionPointsBefore   *int
	actionPointsAfter    *int
	exactCost            *int
	predictedCost        *int
	safetyMargin         *int
	reasonCategory       *string
	decisiveMilestoneIDs []string
	usesInferredEdge     bool
	arrived              bool
	decisionID           string
	transactionID        *string
	sequence             int
}

type blackFlowResolutionState struct {
	atMs      *int64
	floor     *int
	nodeID    *string
	nodeType  *string
	eventName *string
	progress  *string
}

type blackFlowMilestoneState struct {
	id       string
	floor    *int
	progress *int
	status   string
	atMs     *int64
}

type blackFlowStrategyState struct {
	atMs                  *int64
	profile               *string
	outcome               *string
	terminationReason     *string
	nextAction            *string
	succeeded             *bool
	cultivatedAnimals     *int
	cultivationTarget     *string
	cultivatedAnimalTypes []string
}

type blackFlowWarningState struct {
	atMs    int64
	code    string
	message *string
}

type blackFlowState struct {
	observed           bool
	profile            *string
	runRevision        *int
	floor              *int
	floorAtMs          *int64
	floorSource        string
	mapRevision        *int
	lastObservationSeq *int
	currentNode        *string
	currentNodeAtMs    *int64
	identities         map[string]blackFlowNodeIdentity
	identityOrder      []string
	actionPoints       *blackFlowActionPointsState
	lastRoute          *blackFlowRouteState
	lastResolution     *blackFlowResolutionState
	milestones         []blackFlowMilestoneState
	strategy           *blackFlowStrategyState
	strategyAtMs       *int64
	strategyEnded      bool
	updatedAtMs        *int64
	lastDecisionSeq    *int
	seenTransactions   map[string]struct{}
	warnings           []blackFlowWarningState
}

func newBlackFlowState() *blackFlowState {
	return &blackFlowState{identities: map[string]blackFlowNodeIdentity{}, seenTransactions: map[string]struct{}{}}
}

func (s *blackFlowState) apply(event CoreEvent, details map[string]any) bool {
	if details == nil {
		return false
	}
	atMs := event.AtMs
	switch event.What {
	case "BlackFlowMapSummary":
		return s.applyMapSummary(details, atMs)
	case "BlackFlowRoutingDecision":
		return s.applyRoutingDecision(details, atMs)
	case "BlackFlowNodeResolution":
		return s.applyNodeResolution(details, atMs)
	case "BlackFlowMilestoneChanged":
		return s.applyMilestone(details, atMs)
	case "BlackFlowStrategyStarted":
		return s.applyStrategyStarted(details, atMs)
	case "BlackFlowStrategyResult":
		return s.applyStrategyResult(details, atMs)
	case "BlackFlowRoutingWarning":
		return s.applyWarning(details, atMs)
	}
	return false
}

func (s *blackFlowState) applyRunRevision(value *int) bool {
	if value == nil {
		return true
	}
	if s.runRevision == nil {
		s.runRevision = value
		return true
	}
	if *value < *s.runRevision {
		return false
	}
	if *value > *s.runRevision {
		profile := cloneStringPtr(s.profile)
		s.runRevision = value
		s.floor = nil
		s.floorAtMs = nil
		s.floorSource = ""
		s.mapRevision = nil
		s.lastObservationSeq = nil
		s.currentNode = nil
		s.currentNodeAtMs = nil
		s.identities = map[string]blackFlowNodeIdentity{}
		s.identityOrder = nil
		s.actionPoints = nil
		s.lastRoute = nil
		s.lastResolution = nil
		s.milestones = nil
		s.strategy = nil
		s.strategyAtMs = nil
		s.strategyEnded = false
		s.lastDecisionSeq = nil
		s.seenTransactions = map[string]struct{}{}
		s.warnings = nil
		s.profile = profile
	}
	return true
}

func (s *blackFlowState) updateFloor(floor int, atMs int64, source string) {
	if s.floor != nil && floor < *s.floor {
		return
	}
	if s.floor != nil && floor == *s.floor {
		refresh := source == "map" || (source == "route" && s.floorSource != "map") ||
			(s.floorSource == "" || s.floorSource == "milestone")
		if refresh {
			value := atMs
			s.floorAtMs = &value
			s.floorSource = source
		}
		return
	}
	value := floor
	s.floor = &value
	at := atMs
	s.floorAtMs = &at
	s.floorSource = source
	s.currentNode = nil
	s.currentNodeAtMs = nil
	s.identities = map[string]blackFlowNodeIdentity{}
	s.identityOrder = nil
	s.actionPoints = nil
}

func (s *blackFlowState) rememberNode(id *string, name, nodeType *string) {
	if id == nil || *id == "" {
		return
	}
	key := *id
	existing, exists := s.identities[key]
	nextName := existing.name
	nextType := existing.nodeType
	if name != nil {
		nextName = name
	}
	if nodeType != nil {
		nextType = nodeType
	}
	if exists && equalPtrString(existing.name, nextName) && equalPtrString(existing.nodeType, nextType) {
		return
	}
	if !exists && nextName == nil && nextType == nil {
		return
	}
	delete(s.identities, key)
	s.identities[key] = blackFlowNodeIdentity{name: cloneStringPtr(nextName), nodeType: cloneStringPtr(nextType)}
	s.identityOrder = append(s.identityOrder, key)
	if len(s.identityOrder) > blackFlowNodeIdentityLimit {
		oldest := s.identityOrder[0]
		s.identityOrder = s.identityOrder[1:]
		delete(s.identities, oldest)
	}
}

func (s *blackFlowState) markRouteArrived(nodeID *string) {
	if s.lastRoute == nil || nodeID == nil || s.lastRoute.arrived {
		return
	}
	if (s.lastRoute.targetID != nil && *s.lastRoute.targetID == *nodeID) ||
		(s.lastRoute.landingID != nil && *s.lastRoute.landingID == *nodeID) {
		s.lastRoute.arrived = true
	}
}

func (s *blackFlowState) applyMapSummary(details map[string]any, atMs int64) bool {
	summaryFloor := intPtrFromField(details, "floor")
	if summaryFloor != nil && s.floor != nil && *summaryFloor < *s.floor {
		return false
	}
	mapRevision := intPtrFromField(details, "map_revision")
	observation := stringPtrFromField(details, "observation_id")
	sequence := parseObservationSequence(observation)
	if mapRevision != nil && s.mapRevision != nil {
		if *mapRevision < *s.mapRevision {
			return false
		}
		if *mapRevision == *s.mapRevision && sequence != nil && s.lastObservationSeq != nil && *sequence <= *s.lastObservationSeq {
			return false
		}
	}
	if !s.applyRunRevision(intPtrFromField(details, "run_revision")) || s.strategyEnded {
		return false
	}
	if mapRevision != nil {
		value := *mapRevision
		s.mapRevision = &value
	}
	if observation != nil {
		value := *observation
		_ = value
	}
	if sequence != nil {
		s.lastObservationSeq = sequence
	}
	updatedNode := nodeIDField(details, "updated_node")
	s.rememberNode(updatedNode, nil, nil)
	if currentNode := nodeIDField(details, "current_node"); currentNode != nil {
		s.currentNode = currentNode
		at := atMs
		s.currentNodeAtMs = &at
		s.markRouteArrived(currentNode)
	}
	if floorValue := intFieldPtr(details, "floor"); floorValue != nil {
		s.updateFloor(*floorValue, atMs, "map")
	}
	at := atMs
	s.updatedAtMs = &at
	return true
}

func (s *blackFlowState) applyRoutingDecision(details map[string]any, atMs int64) bool {
	if floor := intPtrFromField(details, "floor"); floor != nil && s.floor != nil && *floor < *s.floor {
		return false
	}
	if !s.applyRunRevision(intPtrFromField(details, "run_revision")) || s.strategyEnded {
		return false
	}
	decisionID, ok := stringField(details, "decision_id")
	if !ok {
		return false
	}
	sequence, ok := parseDecisionSequence(decisionID)
	if !ok {
		return false
	}
	if s.lastDecisionSeq != nil && sequence <= *s.lastDecisionSeq {
		return false
	}
	if floor := intPtrFromField(details, "floor"); floor != nil {
		s.updateFloor(*floor, atMs, "route")
	}
	targetID := nodeIDField(details, "target")
	nodeName := stringPtrFromField(details, "node_name")
	nodeType := stringPtrFromField(details, "node_type")
	landingID := nodeIDField(details, "landing")
	actionPointsBefore := intPtrFromField(details, "action_points_before")
	actionPointsAfter := intPtrFromField(details, "action_points_after")
	at := atMs
	s.lastRoute = &blackFlowRouteState{
		atMs: &at, floor: intPtrFromField(details, "floor"), targetID: targetID, landingID: landingID,
		movement:           stringPtrFromField(details, "movement"),
		actionPointsBefore: actionPointsBefore, actionPointsAfter: actionPointsAfter,
		exactCost: intPtrFromField(details, "exact_cost"), predictedCost: intPtrFromField(details, "predicted_cost"),
		safetyMargin: intPtrFromField(details, "safety_margin"), reasonCategory: stringPtrFromField(details, "reason_category"),
		decisiveMilestoneIDs: stringArrayFromField(details, "decisive_milestone_ids"),
		usesInferredEdge:     boolFieldDefault(details, "uses_inferred_edge"),
		decisionID:           decisionID, transactionID: stringPtrFromField(details, "transaction_id"), sequence: sequence,
	}
	seq := sequence
	s.lastDecisionSeq = &seq
	s.rememberNode(targetID, nodeName, nodeType)
	if actionPointsBefore != nil || actionPointsAfter != nil {
		s.actionPoints = &blackFlowActionPointsState{before: actionPointsBefore, after: actionPointsAfter, atMs: &at}
	}
	s.updatedAtMs = &at
	return true
}

func (s *blackFlowState) applyNodeResolution(details map[string]any, atMs int64) bool {
	if floor := intPtrFromField(details, "floor"); floor != nil && s.floor != nil && *floor < *s.floor {
		return false
	}
	if !s.applyRunRevision(intPtrFromField(details, "run_revision")) || s.strategyEnded {
		return false
	}
	transactionID := stringPtrFromField(details, "transaction_id")
	if transactionID != nil {
		if _, seen := s.seenTransactions[*transactionID]; seen {
			return false
		}
		s.seenTransactions[*transactionID] = struct{}{}
	}
	nodeID := nodeIDField(details, "node")
	nodeType := stringPtrFromField(details, "node_type")
	eventName := stringPtrFromField(details, "event_name")
	if transactionID != nil && s.lastRoute != nil && s.lastRoute.transactionID != nil && *s.lastRoute.transactionID == *transactionID {
		s.lastRoute.arrived = true
	}
	s.rememberNode(nodeID, eventName, nodeType)
	at := atMs
	s.lastResolution = &blackFlowResolutionState{
		atMs: &at, floor: intPtrFromField(details, "floor"), nodeID: nodeID,
		nodeType: nodeType, eventName: eventName, progress: stringPtrFromField(details, "progress"),
	}
	s.updatedAtMs = &at
	return true
}

func (s *blackFlowState) applyMilestone(details map[string]any, atMs int64) bool {
	milestoneID, ok := stringField(details, "milestone_id")
	if !ok {
		return false
	}
	status, ok := stringField(details, "status")
	if !ok {
		return false
	}
	if !s.applyRunRevision(intPtrFromField(details, "run_revision")) {
		return false
	}
	for index := range s.milestones {
		if s.milestones[index].id == milestoneID && s.milestones[index].status == status {
			return false
		}
	}
	floor := intPtrFromField(details, "floor")
	if !s.strategyEnded && (s.floorSource == "" || s.floorSource == "milestone") && floor != nil {
		s.updateFloor(*floor, atMs, "milestone")
	}
	var existingFloor, existingProgress *int
	var existingAt *int64
	filtered := make([]blackFlowMilestoneState, 0, len(s.milestones)+1)
	for _, item := range s.milestones {
		if item.id == milestoneID {
			existingFloor = item.floor
			existingProgress = item.progress
			existingAt = item.atMs
			continue
		}
		filtered = append(filtered, item)
	}
	updated := blackFlowMilestoneState{
		id: milestoneID, floor: firstIntPtr(floor, existingFloor),
		progress: firstIntPtr(intPtrFromField(details, "progress"), existingProgress),
		status:   status, atMs: firstInt64Ptr(int64Ptr(atMs), existingAt),
	}
	s.milestones = append(filtered, updated)
	at := atMs
	s.updatedAtMs = &at
	return true
}

func (s *blackFlowState) applyStrategyStarted(details map[string]any, atMs int64) bool {
	profile := stringPtrFromField(details, "profile")
	at := atMs
	*s = *newBlackFlowState()
	s.observed = true
	s.profile = profile
	if profile != nil {
		s.strategy = &blackFlowStrategyState{atMs: &at, profile: profile}
		s.strategyAtMs = &at
	}
	s.updatedAtMs = &at
	return true
}

func (s *blackFlowState) applyStrategyResult(details map[string]any, atMs int64) bool {
	if details == nil {
		return false
	}
	at := atMs
	profile := stringPtrFromField(details, "profile")
	if profile == nil {
		profile = s.profile
	}
	if profile != nil {
		s.profile = profile
	}
	strategyAt := &at
	if s.strategy != nil && s.strategy.atMs != nil {
		strategyAt = s.strategy.atMs
	} else if s.strategyAtMs != nil {
		strategyAt = s.strategyAtMs
	}
	s.strategy = &blackFlowStrategyState{
		atMs: strategyAt, profile: cloneStringPtr(profile),
		outcome:               stringPtrFromField(details, "outcome"),
		terminationReason:     stringPtrFromField(details, "termination_reason"),
		nextAction:            stringPtrFromField(details, "next_action"),
		succeeded:             boolPtrFromField(details, "succeeded"),
		cultivatedAnimals:     intPtrFromField(details, "cultivated_animals"),
		cultivationTarget:     stringPtrFromField(details, "cultivation_target"),
		cultivatedAnimalTypes: stringArrayFromField(details, "cultivated_animal_types"),
	}
	s.strategyAtMs = strategyAt
	s.strategyEnded = true
	s.updatedAtMs = &at
	return true
}
