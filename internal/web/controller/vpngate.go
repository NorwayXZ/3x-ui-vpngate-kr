package controller

import (
	"context"
	"strconv"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/web/middleware"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service/vpngate"

	"github.com/gin-gonic/gin"
)

type VpngateController struct {
	service vpngate.Service
}

func NewVpngateController(g *gin.RouterGroup) *VpngateController {
	a := &VpngateController{}
	a.initRouter(g)
	return a
}

func (a *VpngateController) initRouter(g *gin.RouterGroup) {
	g = g.Group("/vpngate")
	g.GET("/status", a.status)
	g.GET("/nodes", a.nodes)
	g.GET("/logs", a.logs)
	g.POST("/config", a.saveConfig)
	g.POST("/refresh", a.refresh)
	g.POST("/probe", a.probe)
	g.POST("/start", a.start)
	g.POST("/stop", a.stop)
	g.POST("/restart", a.restart)
	g.POST("/exit-ip", a.exitIP)
}

func (a *VpngateController) status(c *gin.Context) {
	resp, err := a.service.Status()
	jsonObj(c, resp, err)
}

func (a *VpngateController) nodes(c *gin.Context) {
	resp, err := a.service.Nodes()
	jsonObj(c, resp, err)
}

func (a *VpngateController) logs(c *gin.Context) {
	limit, _ := strconv.Atoi(c.Query("limit"))
	resp, err := a.service.Logs(limit)
	jsonObj(c, resp, err)
}

func (a *VpngateController) saveConfig(c *gin.Context) {
	form, ok := middleware.BindJSONAndValidate[vpngate.SaveConfigRequest](c)
	if !ok {
		return
	}
	resp, err := a.service.SaveConfig(*form)
	jsonObj(c, resp, err)
}

func (a *VpngateController) refresh(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 35*time.Second)
	defer cancel()
	resp, err := a.service.Refresh(ctx)
	jsonObj(c, resp, err)
}

func (a *VpngateController) probe(c *gin.Context) {
	form, ok := middleware.BindJSONAndValidate[vpngate.ProbeRequest](c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Minute)
	defer cancel()
	resp, err := a.service.Probe(ctx, *form)
	jsonObj(c, resp, err)
}

func (a *VpngateController) start(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Minute)
	defer cancel()
	err := a.service.Start(ctx)
	resp, statusErr := a.service.Status()
	if err == nil {
		err = statusErr
	}
	jsonObj(c, resp, err)
}

func (a *VpngateController) stop(c *gin.Context) {
	err := a.service.Stop()
	resp, statusErr := a.service.Status()
	if err == nil {
		err = statusErr
	}
	jsonObj(c, resp, err)
}

func (a *VpngateController) restart(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Minute)
	defer cancel()
	err := a.service.Restart(ctx)
	resp, statusErr := a.service.Status()
	if err == nil {
		err = statusErr
	}
	jsonObj(c, resp, err)
}

func (a *VpngateController) exitIP(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	resp, err := a.service.ExitIP(ctx)
	jsonObj(c, resp, err)
}
