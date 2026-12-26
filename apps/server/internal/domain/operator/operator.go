package operator

import "strings"

const (
	DefaultID    = "char_002_amiya"
	DefaultName  = "阿米娅"
	DefaultQuote = "今天也请多指教"
)

type Entry struct {
	ID         string
	Name       string
	Rarity     int
	Profession string
	Position   string
}

var builtinOperatorNames = map[string]string{
	"char_002_amiya":  "阿米娅",
	"char_003_kalts":  "凯尔希",
	"char_010_chen":   "陈",
	"char_017_huang":  "煌",
	"char_103_angel":  "能天使",
	"char_172_svrash": "银灰",
	"char_180_amgoat": "艾雅法拉",
	"char_202_demkni": "塞雷娅",
	"char_136_hsguma": "星熊",
	"char_112_siege":  "推进之王",
	"char_102_texas":  "德克萨斯",
	"char_140_whitew": "拉普兰德",
	"char_2023_ling":  "令",
	"char_293_thorns": "棘刺",
	"char_350_surtr":  "史尔特尔",
	"char_113_cqbw":   "W",
	"char_377_gdglow": "澄闪",
}

var promotedAliases = map[string]string{
	"char_1001_amiya2": DefaultID,
	"char_1037_amiya3": DefaultID,
}

func CanonicalID(id string) string {
	if alias, ok := promotedAliases[id]; ok {
		return alias
	}
	return id
}

func QuoteFor(_ Entry) string {
	return DefaultQuote
}

func BuiltinEntries() []Entry {
	entries := make([]Entry, 0, len(builtinOperatorNames))
	for id, name := range builtinOperatorNames {
		entries = append(entries, Entry{ID: id, Name: name})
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
