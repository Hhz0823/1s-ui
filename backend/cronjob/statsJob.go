package cronjob

import (
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
)

type StatsJob struct {
	service.StatsService
	service.InboundService
}

func (s *StatsJob) Run() {
	err := s.StatsService.SaveStats()
	if err != nil {
		logger.Warning("Get stats failed: ", err)
		return
	}
	if err = s.InboundService.EnforceTrafficLimits(); err != nil {
		logger.Warning("Enforce inbound traffic limits failed: ", err)
	}
}
