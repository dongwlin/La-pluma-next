package usecase

func (s *MaintenanceService) SetNotifier(notifier NotificationSender) {
	s.mu.Lock()
	s.notifier = notifier
	s.mu.Unlock()
}

func (s *MaintenanceService) notifierPort() NotificationSender {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notifier
}

func (s *MaintenanceService) claimFailureNotification(jobID string) bool {
	if jobID == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failureNotified == nil {
		s.failureNotified = map[string]struct{}{}
	}
	if _, exists := s.failureNotified[jobID]; exists {
		return false
	}
	s.failureNotified[jobID] = struct{}{}
	const maxRememberedJobs = 128
	if len(s.failureNotified) > maxRememberedJobs {
		for id := range s.failureNotified {
			if id != jobID {
				delete(s.failureNotified, id)
				break
			}
		}
	}
	return true
}

func (s *MaintenanceService) dispatchMaintenanceFailure(job MaintenanceJobView) {
	notifier := s.notifierPort()
	if notifier == nil {
		return
	}
	if !s.claimFailureNotification(job.ID) {
		return
	}
	dispatchNotificationAsync(notifier, buildMaintenanceFailureNotification(job))
}
