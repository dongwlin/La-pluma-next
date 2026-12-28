package usecase

import (
	"errors"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

var errADBPathUnavailable = errors.New("adb path unavailable")

func FaultNotFound(code, title, detail string) *fault.Error {
	return fault.NotFound(code, title, detail)
}
