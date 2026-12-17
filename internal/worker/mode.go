package worker

import "sync/atomic"

type ModeController struct {
	calcInRedis atomic.Bool
	readCache   atomic.Bool
}

func NewModeController(calcRedis, useCache bool) *ModeController {
	mc := &ModeController{}
	mc.calcInRedis.Store(calcRedis)
	mc.readCache.Store(useCache)
	return mc
}

func (mc *ModeController) CalcInRedis() bool { return mc.calcInRedis.Load() }

func (mc *ModeController) ReadCache() bool { return mc.readCache.Load() }

func (mc *ModeController) Set(calcRedis, useCache bool) {
	mc.calcInRedis.Store(calcRedis)
	mc.readCache.Store(useCache)
}
