package usecase

func (s *RunService) SetTaskParamResolver(resolver TaskParamResolver) {
	s.params = resolver
}

func (s *RunService) SetADBPathResolver(resolver ADBPathResolver) {
	s.adb = resolver
}

func (s *RunService) SetDataService(data *DataService) {
	s.data = data
}

func (s *RunService) SetCopilotProgress(progress CopilotProgressRepository) {
	s.progress = progress
}

func (s *RunService) SetCompletionHook(hook RunCompletionHook) {
	s.completionHook = hook
}

func (s *RunService) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
