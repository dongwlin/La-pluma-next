package operator

import "strings"

const (
	DefaultID    = "char_002_amiya"
	DefaultQuote = "今天也请多指教"
)

type Entry struct {
	ID         string
	Name       string
	Rarity     int
	Profession string
	Position   string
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

func IsPlayableID(id string) bool {
	if !strings.HasPrefix(id, "char_") {
		return false
	}
	if len(id) > 8 && (id[5] == '5' || id[5] == '6') && id[6] >= '0' && id[6] <= '9' && id[7] >= '0' && id[7] <= '9' && id[8] == '_' {
		return false
	}
	return true
}
