package usecase

import (
	"context"
	"fmt"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/fault"
)

const trainingCompletedNotificationKeyField = "lastCompletedNotificationKey"

func (s *TrainingService) SetNotifier(notifier NotificationSender) {
	s.notifierMu.Lock()
	s.notifier = notifier
	s.notifierMu.Unlock()
}

func (s *TrainingService) notifierPort() NotificationSender {
	s.notifierMu.Lock()
	defer s.notifierMu.Unlock()
	return s.notifier
}

type trainingCompletionTarget struct {
	OperatorName    string
	CurrentElite    int
	TargetElite     int
	LMDStillNeeded  int
	NotificationKey string
}

func trainingQueueTarget(item map[string]any) (string, int, int) {
	operatorID, _ := stringField(item, "operatorId")
	currentElite, _ := intField(item, "currentElite")
	targetElite, _ := intField(item, "targetElite")
	if targetElite == 0 {
		targetElite = 2
	}
	return operatorID, currentElite, targetElite
}

func trainingCompletionNotificationKey(item map[string]any) string {
	operatorID, currentElite, targetElite := trainingQueueTarget(item)
	return operatorID + ":" + itoa(currentElite) + "->" + itoa(targetElite)
}

func reconcileTrainingCompletionNotificationKey(doc map[string]any, queue []map[string]any) {
	if _, exists := doc[trainingCompletedNotificationKeyField]; !exists {
		return
	}
	recordedKey, _ := stringField(doc, trainingCompletedNotificationKeyField)
	if len(queue) == 0 || recordedKey != trainingCompletionNotificationKey(queue[0]) {
		delete(doc, trainingCompletedNotificationKeyField)
	}
}

func trainingOperatorName(materialsData map[string]OperatorMaterialData, operatorID string) string {
	if opData, ok := materialsData[operatorID]; ok {
		if name := strings.TrimSpace(opData.Name); name != "" {
			return name
		}
	}
	return strings.TrimSpace(operatorID)
}

func resolveTrainingCompletionTarget(item map[string]any, materialsData map[string]OperatorMaterialData, depotCounts map[string]int) (trainingCompletionTarget, bool) {
	operatorID, currentElite, targetElite := trainingQueueTarget(item)
	if currentElite < 0 || currentElite > 2 || targetElite < 1 || targetElite > 2 {
		return trainingCompletionTarget{}, false
	}
	opData, ok := materialsData[operatorID]
	if !ok {
		return trainingCompletionTarget{}, false
	}
	if currentElite < 1 && targetElite >= 1 && opData.Elite1 == nil {
		return trainingCompletionTarget{}, false
	}
	if currentElite < 2 && targetElite >= 2 && opData.Elite2 == nil {
		return trainingCompletionTarget{}, false
	}
	calc := calculateOperatorMaterials(opData, currentElite, targetElite, depotCounts)
	for _, material := range calc.Materials {
		if material.StillNeeded > 0 {
			return trainingCompletionTarget{}, false
		}
	}
	return trainingCompletionTarget{
		OperatorName: trainingOperatorName(materialsData, operatorID),
		CurrentElite: currentElite, TargetElite: targetElite,
		LMDStillNeeded:  calc.LMD.StillNeeded,
		NotificationKey: trainingCompletionNotificationKey(item),
	}, true
}

func trainingCompletionFollowUp(advanced bool, queue []map[string]any, nextItem map[string]any, materialsData map[string]OperatorMaterialData) string {
	if advanced {
		nextID, _ := stringField(nextItem, "operatorId")
		return "已自动切换至下一目标：" + trainingOperatorName(materialsData, nextID)
	}
	if len(queue) <= 1 {
		return "当前队列无下一目标，已清空智能养成关卡"
	}
	return "未开启自动切换，已清空智能养成关卡"
}

func buildTrainingCompletionNotification(profileItem *profile.Profile, target trainingCompletionTarget, followUp string) NotificationMessage {
	profileName := strings.TrimSpace(profileItem.Name)
	title := "养成完成"
	if profileName != "" {
		title += " · " + profileName
	}
	profileLabel := profileName
	if profileLabel == "" {
		profileLabel = strings.TrimSpace(profileItem.ID)
	}
	stageLabel := "精" + itoa(target.CurrentElite) + " → 精" + itoa(target.TargetElite)
	var content strings.Builder
	fmt.Fprintf(&content, "执行配置：%s\n干员：%s\n目标阶段：%s\n后续：%s",
		profileLabel, target.OperatorName, stageLabel, followUp)
	data := map[string]any{
		"执行配置": profileLabel,
		"干员":   target.OperatorName,
		"目标阶段": stageLabel,
		"后续":   followUp,
	}
	if target.LMDStillNeeded > 0 {
		fmt.Fprintf(&content, "\n提示：尚缺 %d 龙门币，需另行安排", target.LMDStillNeeded)
		data["龙门币缺口"] = target.LMDStillNeeded
	}
	return NotificationMessage{
		Title: title, Content: content.String(), Level: "success", Data: data,
	}
}

func (s *TrainingService) notifyTrainingCompletion(
	ctx context.Context,
	profileItem *profile.Profile,
	doc map[string]any,
	queue []map[string]any,
	settings map[string]any,
	target trainingCompletionTarget,
	advanced bool,
	nextItem map[string]any,
	materialsData map[string]OperatorMaterialData,
) error {
	enabled, ok := settings["notifyOnComplete"].(bool)
	if !ok || !enabled {
		return nil
	}
	notifier := s.notifierPort()
	if notifier == nil {
		return nil
	}
	if !advanced {
		previousKey, _ := stringField(doc, trainingCompletedNotificationKeyField)
		if previousKey == target.NotificationKey {
			return nil
		}
		updateErr := s.updateTrainingDoc(ctx, profileItem.ID, func(targetDoc map[string]any) *fault.Error {
			targetDoc[trainingCompletedNotificationKeyField] = target.NotificationKey
			return nil
		})
		if updateErr != nil {
			return updateErr
		}
	}
	followUp := trainingCompletionFollowUp(advanced, queue, nextItem, materialsData)
	dispatchNotificationAsync(notifier, buildTrainingCompletionNotification(profileItem, target, followUp))
	return nil
}
