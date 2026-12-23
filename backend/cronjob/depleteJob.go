package cronjob

import (
	"github.com/Hhz0823/1s-ui/logger"
	"github.com/Hhz0823/1s-ui/service"
	"github.com/Hhz0823/1s-ui/util/common"
	"sync"
)

type DepleteJob struct {
	service.ClientService
	mu      sync.Mutex
	pending []uint
}

func NewDepleteJob() *DepleteJob {
	return new(DepleteJob)
}

func (s *DepleteJob) Run() {
	s.mu.Lock()
	defer s.mu.Unlock()
	inboundIds, err := s.ClientService.DepleteClients()
	if err != nil {
		logger.Warning("Disable depleted users failed: ", err)
		return
	}
	s.pending = common.UnionUintArray(s.pending, inboundIds)
	if err := (&service.ConfigService{}).RefreshClientAccess(s.pending); err != nil {
		logger.Error("failed to apply changed user access, will retry: ", err)
		return
	}
	s.pending = nil
}
