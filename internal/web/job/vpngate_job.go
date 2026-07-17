package job

import (
	"context"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/vpngate"
)

type VpngateJob struct {
	service *vpngate.Service
}

func NewVpngateJob() *VpngateJob {
	return &VpngateJob{service: &vpngate.Service{}}
}

func (j *VpngateJob) Run() {
	if j.service == nil {
		j.service = &vpngate.Service{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			logger.Warning("VPNGate job panic recovered:", r)
		}
	}()
	j.service.Tick(ctx)
}
