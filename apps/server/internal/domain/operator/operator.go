package operator

import "strings"

const (
	DefaultID     = "char_002_amiya"
	DefaultName   = "阿米娅"
	DefaultQuote  = "今天也请多指教"
	FallbackQuote = "今天也请多指教"
)

type Entry struct {
	ID         string
	Name       string
	Rarity     int
	Profession string
	Position   string
}

type builtinQuote struct {
	Name  string
	Quote string
}

var builtinQuotes = map[string]builtinQuote{
	"char_002_amiya":  {Name: "阿米娅", Quote: "今天也请多指教"},
	"char_003_kalts":  {Name: "凯尔希", Quote: "作战记录已归档"},
	"char_010_chen":   {Name: "陈", Quote: "任务简报已经确认"},
	"char_017_huang":  {Name: "煌", Quote: "队伍状态不错"},
	"char_103_angel":  {Name: "能天使", Quote: "补给检查完成"},
	"char_172_svrash": {Name: "银灰", Quote: "战术安排已就绪"},
	"char_180_amgoat": {Name: "艾雅法拉", Quote: "数据采集稳定"},
	"char_202_demkni": {Name: "塞雷娅", Quote: "防护流程正常"},
	"char_136_hsguma": {Name: "星熊", Quote: "防线已经架好"},
	"char_112_siege":  {Name: "推进之王", Quote: "行动前先确认队形"},
	"char_102_texas":  {Name: "德克萨斯", Quote: "通讯频道保持畅通"},
	"char_140_whitew": {Name: "拉普兰德", Quote: "这次行动会很有趣"},
	"char_2023_ling":  {Name: "令", Quote: "今日也宜从容落子"},
	"char_293_thorns": {Name: "棘刺", Quote: "药剂和装备都已备齐"},
	"char_350_surtr":  {Name: "史尔特尔", Quote: "别让目标等太久"},
	"char_113_cqbw":   {Name: "W", Quote: "装置都在正确位置"},
	"char_377_gdglow": {Name: "澄闪", Quote: "信号稳定，可以开始"},
}

func QuoteFor(entry Entry) string {
	if value, ok := builtinQuotes[entry.ID]; ok && value.Quote != "" {
		return value.Quote
	}
	return FallbackQuote
}

func BuiltinEntries() []Entry {
	entries := make([]Entry, 0, len(builtinQuotes))
	for id, value := range builtinQuotes {
		entries = append(entries, Entry{ID: id, Name: value.Name})
	}
	return entries
}

func IsPlayableID(id string) bool {
	if !strings.HasPrefix(id, "char_") {
		return false
	}
	if len(id) > 8 && (id[5] == '5' || id[5] == '6') && id[6] >= '0' && id[6] <= '9' && id[7] >= '0' && id[7] <= '9' && id[8] == '_' {
		return false
	}
	return true
}
