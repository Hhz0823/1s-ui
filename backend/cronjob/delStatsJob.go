package cronjob

import (
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
)

type DelStatsJob struct {
	service.StatsService
}

func (s *DelStatsJob) Run() {
	err := s.StatsService.DelOldStats()
	if err != nil {
		logger.Warning("Deleting old statistics failed: ", err)
		return
	}
}
