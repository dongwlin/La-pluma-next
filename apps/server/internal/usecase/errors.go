package usecase

import "github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"

func FaultNotFound(code, title, detail string) *fault.Error {
	return fault.NotFound(code, title, detail)
}
