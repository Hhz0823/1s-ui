package service

import (
	"github.com/Hhz0823/1s-ui/core"
	"testing"
)

func BenchmarkPanelCoreStatus(b *testing.B) {
	saved := corePtr
	corePtr = core.NewCore()
	b.Cleanup(func() { corePtr = saved })
	s := new(ServerService)
	b.ReportAllocs()
	for b.Loop() {
		s.GetSingboxInfo()
	}
}
