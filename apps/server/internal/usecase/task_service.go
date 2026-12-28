package usecase

import (
	"encoding/json"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/task"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

type TaskCatalog struct{}

func NewTaskCatalog() *TaskCatalog {
	return &TaskCatalog{}
}

func (c *TaskCatalog) List() []task.Info {
	return task.All()
}

func (c *TaskCatalog) Get(taskType string) (task.Info, *fault.Error) {
	if task.Type(taskType) == task.TypeVideoRecognition {
		return task.Info{}, fault.NotFound("task.type_not_found", "任务类型不存在", "VideoRecognition 不在支持范围")
	}
	info, ok := task.Lookup(taskType)
	if !ok {
		return task.Info{}, fault.NotFound("task.type_not_found", "任务类型不存在", "未知任务类型")
	}
	return info, nil
}

func CompileTaskParams(taskType string, raw json.RawMessage, clientType string) (json.RawMessage, *fault.Error) {
	normalized, err := task.CompileRaw(taskType, raw, clientType)
	if err != nil {
		return nil, fault.Validation(err.Pointer, err.Code, err.Message)
	}
	return normalized, nil
}

func CompileTaskSteps(taskType string, raw json.RawMessage, clientType string) ([]task.CompiledStep, *fault.Error) {
	steps, err := task.CompileSteps(taskType, raw, clientType)
	if err != nil {
		return nil, fault.Validation(err.Pointer, err.Code, err.Message)
	}
	return steps, nil
}
