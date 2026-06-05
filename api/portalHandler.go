package api

import (
	"strconv"
	"strings"

	"github.com/alireza0/s-ui/service"
	"github.com/alireza0/s-ui/util/common"

	"github.com/gin-gonic/gin"
)

type PortalHandler struct {
	PortalService  service.PortalService
	SettingService service.SettingService
}

func NewPortalHandler(g *gin.RouterGroup) {
	a := &PortalHandler{}
	a.initRouter(g)
}

func (a *PortalHandler) initRouter(g *gin.RouterGroup) {
	g.POST("/:postAction", a.postHandler)
	g.GET("/:getAction", a.getHandler)
}

func (a *PortalHandler) postHandler(c *gin.Context) {
	action := c.Param("postAction")
	switch action {
	case "login":
		a.login(c)
	case "logout":
		ClearPortalSession(c)
		jsonMsg(c, "", nil)
	default:
		jsonMsg(c, "failed", common.NewError("unknown portal action: ", action))
	}
}

func (a *PortalHandler) getHandler(c *gin.Context) {
	action := c.Param("getAction")
	clientName, ok := a.authClientName(c)
	if !ok {
		return
	}

	switch action {
	case "me":
		overview, err := a.PortalService.GetOverview(clientName, getHostname(c))
		jsonObj(c, overview, err)
	case "stats":
		limit, err := strconv.Atoi(c.Query("limit"))
		if err != nil {
			limit = 24
		}
		stats, err := a.PortalService.GetClientStats(clientName, limit)
		jsonObj(c, stats, err)
	default:
		jsonMsg(c, "failed", common.NewError("unknown portal action: ", action))
	}
}

func (a *PortalHandler) login(c *gin.Context) {
	mode, _ := a.SettingService.GetPortalAuthMode()
	if strings.EqualFold(mode, "cloudflare") {
		jsonMsg(c, "", common.NewError("local portal login is disabled in cloudflare auth mode"))
		return
	}
	client, err := a.PortalService.Login(c.Request.FormValue("user"), c.Request.FormValue("pass"), getRemoteIp(c))
	if err != nil {
		jsonMsg(c, "", err)
		return
	}
	sessionMaxAge, err := a.SettingService.GetSessionMaxAge()
	if err != nil {
		sessionMaxAge = 0
	}
	if err = SetPortalClient(c, client.Name, sessionMaxAge); err != nil {
		jsonMsg(c, "", err)
		return
	}
	overview, err := a.PortalService.GetOverview(client.Name, getHostname(c))
	jsonObj(c, overview, err)
}

func (a *PortalHandler) authClientName(c *gin.Context) (string, bool) {
	mode, _ := a.SettingService.GetPortalAuthMode()
	if strings.EqualFold(mode, "cloudflare") {
		return a.authCloudflare(c)
	}
	clientName := GetPortalClient(c)
	if clientName == "" {
		jsonMsg(c, "", common.NewError("portal login required"))
		c.Abort()
		return "", false
	}
	return clientName, true
}

func (a *PortalHandler) authCloudflare(c *gin.Context) (string, bool) {
	token := c.GetHeader("Cf-Access-Jwt-Assertion")
	if token == "" {
		jsonMsg(c, "", common.NewError("missing cloudflare access jwt"))
		c.Abort()
		return "", false
	}
	teamDomain, _ := a.SettingService.GetPortalCfTeamDomain()
	aud, _ := a.SettingService.GetPortalCfAud()
	email, err := newCloudflareAccessVerifier(teamDomain, aud).verify(c.Request.Context(), token)
	if err != nil {
		jsonMsg(c, "", err)
		c.Abort()
		return "", false
	}
	client, err := a.PortalService.GetClientByPortalEmail(email)
	if err != nil {
		jsonMsg(c, "", err)
		c.Abort()
		return "", false
	}
	return client.Name, true
}
