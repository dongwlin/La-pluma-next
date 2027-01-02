package task

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/invopop/jsonschema"
)

type Type string

const (
	TypeStartUp            Type = "StartUp"
	TypeCloseDown          Type = "CloseDown"
	TypeFight              Type = "Fight"
	TypeRecruit            Type = "Recruit"
	TypeInfrast            Type = "Infrast"
	TypeMall               Type = "Mall"
	TypeAward              Type = "Award"
	TypeRoguelike          Type = "Roguelike"
	TypeCopilot            Type = "Copilot"
	TypeSSSCopilot         Type = "SSSCopilot"
	TypeParadoxCopilot     Type = "ParadoxCopilot"
	TypeDepot              Type = "Depot"
	TypeOperBox            Type = "OperBox"
	TypeReclamation        Type = "Reclamation"
	TypeCustom             Type = "Custom"
	TypeSingleStep         Type = "SingleStep"
	TypeSwitchTheme        Type = "SwitchTheme"
	TypeOperProgress       Type = "OperProgress"
	TypeVideoRecognition   Type = "VideoRecognition"
	TypeGacha              Type = "Gacha"
	TypeMiniGame           Type = "MiniGame"
	TypeStrongholdProtocol Type = "StrongholdProtocol"
)

const (
	PseudoUserDataUpdate Type = "UserDataUpdate"
	PseudoDepotMaintain  Type = "DepotMaintain"
)

const (
	SafetyNormal                = "normal"
	SafetyConsumesGameResources = "consumes_game_resources"
	SafetyStateChanging         = "state_changing"
)

const (
	AvailabilityAvailable = "available"
	AvailabilityDeferred  = "deferred"
)

const (
	ResultKindTaskChain    = "taskchain"
	ResultKindFight        = "fight"
	ResultKindRecruit      = "recruit"
	ResultKindInfrast      = "infrast"
	ResultKindMall         = "mall"
	ResultKindAward        = "award"
	ResultKindRoguelike    = "roguelike"
	ResultKindCopilot      = "copilot"
	ResultKindReclamation  = "reclamation"
	ResultKindDepot        = "depot"
	ResultKindOperBox      = "operbox"
	ResultKindOperProgress = "operprogress"
	ResultKindSwitchTheme  = "switchtheme"
	ResultKindGeneric      = "generic"
)

type Example struct {
	Title  string         `json:"title"`
	Params map[string]any `json:"params"`
}

type Info struct {
	Type         Type            `json:"type"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	Schema       json.RawMessage `json:"schema"`
	Examples     []Example       `json:"examples"`
	Safety       string          `json:"safety"`
	Availability string          `json:"availability"`
	ResultKind   string          `json:"resultKind"`
}

type startUpParams struct {
	ClientType       string `json:"client_type,omitempty" jsonschema:"enum=Official,enum=Bilibili,enum=Txwy,enum=YoStarEN,enum=YoStarJP,enum=YoStarKR"`
	AccountName      string `json:"account_name,omitempty"`
	StartGameEnabled *bool  `json:"start_game_enabled,omitempty"`
}

type closeDownParams struct {
	ClientType string `json:"client_type,omitempty" jsonschema:"enum=Official,enum=Bilibili,enum=Txwy,enum=YoStarEN,enum=YoStarJP,enum=YoStarKR"`
}

type fightParams struct {
	Stage              string         `json:"stage,omitempty"`
	Times              *int           `json:"times,omitempty"`
	Medicine           *int           `json:"medicine,omitempty"`
	MedicineExpireDays *int           `json:"medicine_expire_days,omitempty"`
	Stone              *int           `json:"stone,omitempty"`
	Series             *int           `json:"series,omitempty"`
	Drops              map[string]int `json:"drops,omitempty"`
	DrGrandet          *bool          `json:"DrGrandet,omitempty"`
	ReportToPenguin    *bool          `json:"report_to_penguin,omitempty"`
	PenguinID          string         `json:"penguin_id,omitempty"`
	ReportToYituliu    *bool          `json:"report_to_yituliu,omitempty"`
	YituliuID          string         `json:"yituliu_id,omitempty"`
	ClientType         string         `json:"client_type,omitempty"`
}

type recruitParams struct {
	Select                         []int          `json:"select,omitempty"`
	Confirm                        []int          `json:"confirm,omitempty"`
	Refresh                        *bool          `json:"refresh,omitempty"`
	ForceRefresh                   *bool          `json:"force_refresh,omitempty"`
	SetTime                        *bool          `json:"set_time,omitempty"`
	Expedite                       *bool          `json:"expedite,omitempty"`
	ExpediteTimes                  *int           `json:"expedite_times,omitempty"`
	Times                          *int           `json:"times,omitempty"`
	PreserveTags                   []string       `json:"preserve_tags,omitempty"`
	Level3RecruitmentPermitReserve *int           `json:"level3_recruitment_permit_reserve,omitempty"`
	ExtraTagsMode                  *int           `json:"extra_tags_mode,omitempty"`
	FirstTags                      []string       `json:"first_tags,omitempty"`
	RecruitmentTime                map[string]int `json:"recruitment_time,omitempty"`
}

type infrastParams struct {
	Mode                  *int     `json:"mode,omitempty" jsonschema:"enum=0,enum=10000,enum=20000,description=0 常规 10000 自定义 20000 队列轮换"`
	Facility              []string `json:"facility,omitempty"`
	Drones                string   `json:"drones,omitempty" jsonschema:"enum=_NotUse,enum=Money,enum=SyntheticJade,enum=CombatRecord,enum=PureGold,enum=OriginStone,enum=Chip"`
	Threshold             *float64 `json:"threshold,omitempty"`
	Replenish             *bool    `json:"replenish,omitempty"`
	Filename              string   `json:"filename,omitempty"`
	PlanIndex             *int     `json:"plan_index,omitempty"`
	ContinueTraining      *bool    `json:"continue_training,omitempty"`
	NotStationedEnabled   *bool    `json:"dorm_notstationed_enabled,omitempty"`
	TrustEnabled          *bool    `json:"dorm_trust_enabled,omitempty"`
	ReceptionMessageBoard *bool    `json:"reception_message_board,omitempty"`
	ReceptionClueExchange *bool    `json:"reception_clue_exchange,omitempty"`
	ReceptionSendClue     *bool    `json:"reception_send_clue,omitempty"`
	FiammettaRecovery     *bool    `json:"fiammetta_recovery_enabled,omitempty"`
	FiammettaTargets      []string `json:"fiammetta_targets,omitempty"`
	UsePinusSylvestris    *bool    `json:"use_pinus_sylvestris,omitempty"`
	UsePerceptionInfo     *bool    `json:"use_perception_information,omitempty"`
	UseWorldlyPlight      *bool    `json:"use_worldly_plight,omitempty"`
	UseAbyssalHunter      *bool    `json:"use_abyssal_hunter,omitempty"`
}

type mallParams struct {
	VisitFriends              *bool    `json:"visit_friends,omitempty"`
	Shopping                  *bool    `json:"shopping,omitempty"`
	BuyFirst                  []string `json:"buy_first,omitempty"`
	Blacklist                 []string `json:"blacklist,omitempty"`
	ForceShoppingIfCreditFull *bool    `json:"force_shopping_if_credit_full,omitempty"`
	OnlyBuyDiscount           *bool    `json:"only_buy_discount,omitempty"`
	ReserveMaxCredit          *bool    `json:"reserve_max_credit,omitempty"`
	CreditFight               *bool    `json:"credit_fight,omitempty"`
	FormationIndex            *int     `json:"formation_index,omitempty"`
}

type awardParams struct {
	Award         *bool `json:"award,omitempty"`
	Mail          *bool `json:"mail,omitempty"`
	Recruit       *bool `json:"recruit,omitempty"`
	Orundum       *bool `json:"orundum,omitempty"`
	Mining        *bool `json:"mining,omitempty"`
	SpecialAccess *bool `json:"specialaccess,omitempty"`
	SignInEvent   *bool `json:"signinevent,omitempty"`
}

type roguelikeParams struct {
	Theme                        string           `json:"theme,omitempty" jsonschema:"enum=Phantom,enum=Mizuki,enum=Sami,enum=Sarkaz,enum=JieGarden,enum=BlackFlow"`
	Mode                         *int             `json:"mode,omitempty"`
	Squad                        string           `json:"squad,omitempty"`
	Roles                        string           `json:"roles,omitempty"`
	CoreChar                     string           `json:"core_char,omitempty"`
	CoreCharList                 []map[string]any `json:"core_char_list,omitempty"`
	StartsCount                  *int             `json:"starts_count,omitempty"`
	Difficulty                   *int             `json:"difficulty,omitempty"`
	InvestmentsCount             *int             `json:"investments_count,omitempty"`
	StartWithEliteTwo            *bool            `json:"start_with_elite_two,omitempty"`
	OnlyStartWithEliteTwo        *bool            `json:"only_start_with_elite_two,omitempty"`
	StopAtFinalBoss              *bool            `json:"stop_at_final_boss,omitempty"`
	StopAtMaxLevel               *bool            `json:"stop_at_max_level,omitempty"`
	InvestmentEnabled            *bool            `json:"investment_enabled,omitempty"`
	StopWhenInvestmentFull       *bool            `json:"stop_when_investment_full,omitempty"`
	FindPlayTimeTarget           *int             `json:"find_playTime_target,omitempty"`
	BlackflowStrategy            string           `json:"blackflow_strategy,omitempty"`
	BlackflowCultivationTarget   string           `json:"blackflow_cultivation_target,omitempty"`
	BlackflowStartAnimals        []string         `json:"blackflow_start_animals,omitempty"`
	BlackflowStartRewards        *int             `json:"blackflow_start_rewards,omitempty"`
	BlackflowStartUtopia         *bool            `json:"blackflow_start_utopia,omitempty"`
	BlackflowStartRewardPriority []string         `json:"blackflow_start_reward_priority,omitempty"`
	StartWithSeed                string           `json:"start_with_seed,omitempty"`
}

type copilotParams struct {
	Enable             *bool            `json:"enable,omitempty"`
	Filename           string           `json:"filename,omitempty"`
	CopilotList        []map[string]any `json:"copilot_list,omitempty"`
	LoopTimes          *int             `json:"loop_times,omitempty"`
	UseSanityPotion    *bool            `json:"use_sanity_potion,omitempty"`
	Formation          *bool            `json:"formation,omitempty"`
	FormationIndex     *int             `json:"formation_index,omitempty"`
	UserAdditional     []map[string]any `json:"user_additional,omitempty"`
	AddTrust           *bool            `json:"add_trust,omitempty"`
	IgnoreRequirements *bool            `json:"ignore_requirements,omitempty"`
	SupportUnitUsage   *int             `json:"support_unit_usage,omitempty"`
	SupportUnitName    string           `json:"support_unit_name,omitempty"`
}

type sssCopilotParams struct {
	Enable    *bool  `json:"enable,omitempty"`
	Filename  string `json:"filename,omitempty"`
	LoopTimes *int   `json:"loop_times,omitempty"`
}

type paradoxCopilotParams struct {
	Filename          string   `json:"filename,omitempty"`
	ExecutionStrategy string   `json:"execution_strategy,omitempty"`
	List              []string `json:"list,omitempty"`
}

type toggleParams struct {
	Enable *bool `json:"enable,omitempty"`
}

type reclamationParams struct {
	Theme           string   `json:"theme,omitempty" jsonschema:"enum=Tales,enum=RelaunchAnchor"`
	Mode            *int     `json:"mode,omitempty"`
	ToolsToCraft    []string `json:"tools_to_craft,omitempty"`
	ClearStore      *bool    `json:"clear_store,omitempty"`
	IncrementMode   *int     `json:"increment_mode,omitempty"`
	NumCraftBatches *int     `json:"num_craft_batches,omitempty"`
}

type switchThemeParams struct {
	Themes []string `json:"themes"`
}

type operProgressPlan struct {
	Name         string `json:"name"`
	Role         string `json:"role,omitempty" jsonschema:"enum=Unknown,enum=Pioneer,enum=Warrior,enum=Tank,enum=Sniper,enum=Caster,enum=Medic,enum=Support,enum=Special"`
	Elite        *int   `json:"elite,omitempty"`
	SkillLevel   *int   `json:"skill_level,omitempty"`
	SkillMastery []int  `json:"skill_mastery,omitempty"`
}

type operProgressParams struct {
	Plans []operProgressPlan `json:"plans"`
}

type openObject map[string]any

func reflectSchema(value any) json.RawMessage {
	reflector := &jsonschema.Reflector{
		ExpandedStruct: true,
		DoNotReference: true,
	}
	schema := reflector.Reflect(value)
	schema.Version = "https://json-schema.org/draft/2020-12/schema"
	schema.AdditionalProperties = jsonschema.TrueSchema
	data, err := json.Marshal(schema)
	if err != nil {
		panic(err)
	}
	return data
}

func buildCatalog() []Info {
	specs := []struct {
		typ          Type
		title        string
		description  string
		sample       any
		example      map[string]any
		safety       string
		availability string
		resultKind   string
	}{
		{TypeStartUp, "启动游戏", "启动客户端并进入主界面", &startUpParams{}, map[string]any{"client_type": "Official", "start_game_enabled": true}, SafetyStateChanging, AvailabilityAvailable, ResultKindTaskChain},
		{TypeCloseDown, "关闭游戏", "关闭客户端或返回主界面", &closeDownParams{}, map[string]any{"client_type": "Official"}, SafetyStateChanging, AvailabilityAvailable, ResultKindTaskChain},
		{TypeFight, "理智作战", "按关卡消耗理智作战并接收掉落回调", &fightParams{}, map[string]any{"stage": "1-7", "times": 3, "medicine": 0}, SafetyConsumesGameResources, AvailabilityAvailable, ResultKindFight},
		{TypeRecruit, "自动公招", "执行公开招募与加急", &recruitParams{}, map[string]any{"refresh": true, "select": []int{4, 5}, "confirm": []int{3, 4}}, SafetyNormal, AvailabilityAvailable, ResultKindRecruit},
		{TypeInfrast, "基建换班", "执行基建换班与设施配置", &infrastParams{}, map[string]any{"mode": 0, "facility": []string{"Mfg", "Trade", "Power"}}, SafetyNormal, AvailabilityAvailable, ResultKindInfrast},
		{TypeMall, "信用商店", "访问好友与信用商店购物", &mallParams{}, map[string]any{"visit_friends": true, "shopping": true}, SafetyNormal, AvailabilityAvailable, ResultKindMall},
		{TypeAward, "领取奖励", "领取日常任务、邮件与签到奖励", &awardParams{}, map[string]any{"award": true, "mail": true}, SafetyNormal, AvailabilityAvailable, ResultKindAward},
		{TypeRoguelike, "集成战略", "执行集成战略与 BlackFlow 流程", &roguelikeParams{}, map[string]any{"theme": "Sarkaz", "mode": 0}, SafetyNormal, AvailabilityAvailable, ResultKindRoguelike},
		{TypeCopilot, "作业执行", "执行单作业或多作业 Copilot", &copilotParams{}, map[string]any{"filename": "example.json"}, SafetyNormal, AvailabilityAvailable, ResultKindCopilot},
		{TypeSSSCopilot, "保全派驻", "执行保全派驻 Copilot", &sssCopilotParams{}, map[string]any{"filename": "sss.json"}, SafetyNormal, AvailabilityAvailable, ResultKindCopilot},
		{TypeParadoxCopilot, "悖论模拟", "执行悖论模拟 Copilot", &paradoxCopilotParams{}, map[string]any{"filename": "paradox.json"}, SafetyNormal, AvailabilityAvailable, ResultKindCopilot},
		{TypeDepot, "仓库识别", "识别仓库物品与数量", &toggleParams{}, map[string]any{"enable": true}, SafetyNormal, AvailabilityAvailable, ResultKindDepot},
		{TypeOperBox, "干员识别", "识别已拥有干员与练度", &toggleParams{}, map[string]any{"enable": true}, SafetyNormal, AvailabilityAvailable, ResultKindOperBox},
		{TypeReclamation, "生息演算", "执行生息演算与工具制作", &reclamationParams{}, map[string]any{"theme": "Tales", "mode": 0}, SafetyNormal, AvailabilityAvailable, ResultKindReclamation},
		{TypeCustom, "自定义任务", "透传 Core 自定义任务参数", &openObject{}, map[string]any{}, SafetyNormal, AvailabilityDeferred, ResultKindGeneric},
		{TypeSingleStep, "单步任务", "透传 Core 单步任务参数", &openObject{}, map[string]any{}, SafetyNormal, AvailabilityDeferred, ResultKindGeneric},
		{TypeSwitchTheme, "切换主题", "切换游戏界面主题", &switchThemeParams{}, map[string]any{"themes": []string{"theme"}}, SafetyStateChanging, AvailabilityAvailable, ResultKindSwitchTheme},
		{TypeOperProgress, "游戏内培养", "按培养计划提升干员练度", &operProgressParams{}, map[string]any{"plans": []map[string]any{{"name": "阿米娅", "elite": 1}}}, SafetyNormal, AvailabilityAvailable, ResultKindOperProgress},
		{TypeGacha, "抽卡", "单抽或十连寻访，直接消耗合成玉或寻访凭证", &gachaParams{}, map[string]any{"once": false}, SafetyConsumesGameResources, AvailabilityAvailable, ResultKindGeneric},
		{TypeMiniGame, "牛杂", "执行小游戏与常驻功能任务，如商店兑换、自动提升潜能与缺口材料合成", &miniGameParams{}, map[string]any{"task_names": []string{"SS@Store@Begin"}}, SafetyStateChanging, AvailabilityAvailable, ResultKindGeneric},
		{TypeStrongholdProtocol, "卫戍协议", "执行卫戍协议极速模拟刷角标或刷分", &strongholdProtocolParams{}, map[string]any{"mode": "badge", "theme": "Regulation", "target": 3, "runs": 60}, SafetyNormal, AvailabilityAvailable, ResultKindGeneric},
	}
	infos := make([]Info, 0, len(specs))
	for _, spec := range specs {
		infos = append(infos, Info{
			Type:         spec.typ,
			Title:        spec.title,
			Description:  spec.description,
			Schema:       reflectSchema(spec.sample),
			Examples:     []Example{{Title: spec.title, Params: spec.example}},
			Safety:       spec.safety,
			Availability: spec.availability,
			ResultKind:   spec.resultKind,
		})
	}
	sort.SliceStable(infos, func(i, j int) bool { return infos[i].Type < infos[j].Type })
	return infos
}

var builtins = func() map[Type]Info {
	infos := buildCatalog()
	result := make(map[Type]Info, len(infos))
	for _, info := range infos {
		result[info.Type] = info
	}
	return result
}()

func All() []Info {
	out := make([]Info, 0, len(builtins))
	for _, info := range builtins {
		out = append(out, info)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Type < out[j].Type })
	return out
}

func Lookup(typ string) (Info, bool) {
	info, ok := builtins[Type(typ)]
	return info, ok
}

func IsCoreType(typ Type) bool {
	_, ok := builtins[typ]
	return ok
}

func ValidateType(typ string) error {
	if Type(typ) == TypeVideoRecognition {
		return fmt.Errorf("VideoRecognition is not available")
	}
	if _, ok := builtins[Type(typ)]; !ok {
		return fmt.Errorf("unknown task type %q", typ)
	}
	return nil
}
