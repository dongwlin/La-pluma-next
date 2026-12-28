package id

import "github.com/google/uuid"

func NewV4() string {
	return uuid.NewString()
}

func NewV7() (string, error) {
	v, err := uuid.NewV7()
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

func ValidV4(value string) bool {
	parsed, err := uuid.Parse(value)
	if err != nil {
		return false
	}
	return parsed.Version() == 4 && parsed.String() == value
}

func NormalizeV4(value string) (string, bool) {
	parsed, err := uuid.Parse(value)
	if err != nil || parsed.Version() != 4 {
		return "", false
	}
	normalized := parsed.String()
	return normalized, normalized == value
}

func ValidUUID(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}
