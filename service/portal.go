package service

import (
	"net/url"
	"strings"
	"time"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/util/common"

	"golang.org/x/crypto/bcrypt"
)

type PortalService struct {
	SettingService
	StatsService
}

type PortalSubURLs struct {
	Default string `json:"default"`
	Json    string `json:"json"`
	Clash   string `json:"clash"`
	SingBox string `json:"singbox"`
}

type PortalOverview struct {
	Name            string        `json:"name"`
	Desc            string        `json:"desc"`
	Group           string        `json:"group"`
	Enable          bool          `json:"enable"`
	Up              int64         `json:"up"`
	Down            int64         `json:"down"`
	Used            int64         `json:"used"`
	Volume          int64         `json:"volume"`
	Remaining       int64         `json:"remaining"`
	Percent         int64         `json:"percent"`
	Unlimited       bool          `json:"unlimited"`
	Expiry          int64         `json:"expiry"`
	NextReset       int64         `json:"nextReset"`
	ResetDays       int           `json:"resetDays"`
	AutoReset       bool          `json:"autoReset"`
	DelayStart      bool          `json:"delayStart"`
	DisableReason   string        `json:"disableReason"`
	Online          bool          `json:"online"`
	DeviceCount     int           `json:"deviceCount"`
	ConnectionCount int           `json:"connectionCount"`
	SubURLs         PortalSubURLs `json:"subUrls"`
	PortalEmail     string        `json:"portalEmail"`
	PortalLastLogin string        `json:"portalLastLogin"`
}

func (s *PortalService) Login(clientName string, password string, remoteIP string) (*model.Client, error) {
	clientName = strings.TrimSpace(clientName)
	if clientName == "" || password == "" {
		return nil, common.NewError("client name and password are required")
	}

	client, err := s.GetClientByName(clientName)
	if err != nil {
		return nil, err
	}
	if !client.PortalEnabled {
		return nil, common.NewError("portal is not enabled for this client")
	}
	if client.PortalPasswordHash == "" {
		return nil, common.NewError("portal password is not set")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(client.PortalPasswordHash), []byte(password)); err != nil {
		return nil, common.NewError("wrong client or password")
	}

	lastLogin := time.Now().Format("2006-01-02 15:04:05") + " " + remoteIP
	db := database.GetDB()
	err = db.Model(model.Client{}).Where("id = ?", client.Id).Update("portal_last_login", lastLogin).Error
	if err != nil {
		return nil, err
	}
	client.PortalLastLogin = lastLogin
	return client, nil
}

func (s *PortalService) GetClientByName(clientName string) (*model.Client, error) {
	db := database.GetDB()
	client := &model.Client{}
	err := db.Model(model.Client{}).Where("name = ?", clientName).First(client).Error
	if err != nil {
		return nil, err
	}
	return client, nil
}

func (s *PortalService) GetClientByPortalEmail(email string) (*model.Client, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" {
		return nil, common.NewError("missing portal email")
	}
	db := database.GetDB()
	var clients []model.Client
	err := db.Model(model.Client{}).
		Where("portal_enabled = ? AND lower(portal_email) = ?", true, email).
		Find(&clients).Error
	if err != nil {
		return nil, err
	}
	if len(clients) != 1 {
		return nil, common.NewError("portal email maps to ", len(clients), " clients")
	}
	return &clients[0], nil
}

func (s *PortalService) GetOverview(clientName string, host string) (*PortalOverview, error) {
	client, err := s.GetClientByName(clientName)
	if err != nil {
		return nil, err
	}
	if !client.PortalEnabled {
		return nil, common.NewError("portal is not enabled for this client")
	}
	subURI, err := s.SettingService.GetFinalSubURI(host)
	if err != nil {
		return nil, err
	}
	onlines, err := s.StatsService.GetOnlines()
	if err != nil {
		return nil, err
	}

	used := client.Up + client.Down
	remaining := int64(0)
	percent := int64(0)
	unlimited := client.Volume <= 0
	if !unlimited {
		remaining = client.Volume - used
		if remaining < 0 {
			remaining = 0
		}
		percent = used * 100 / client.Volume
	}
	online := false
	for _, name := range onlines.User {
		if name == client.Name {
			online = true
			break
		}
	}
	deviceCount, connectionCount := s.GetOnlineCounts(client.Name)
	if online && deviceCount == 0 {
		deviceCount = 1
	}

	return &PortalOverview{
		Name:            client.Name,
		Desc:            client.Desc,
		Group:           client.Group,
		Enable:          client.Enable,
		Up:              client.Up,
		Down:            client.Down,
		Used:            used,
		Volume:          client.Volume,
		Remaining:       remaining,
		Percent:         percent,
		Unlimited:       unlimited,
		Expiry:          client.Expiry,
		NextReset:       client.NextReset,
		ResetDays:       client.ResetDays,
		AutoReset:       client.AutoReset,
		DelayStart:      client.DelayStart,
		DisableReason:   client.DisableReason,
		Online:          online,
		DeviceCount:     deviceCount,
		ConnectionCount: connectionCount,
		SubURLs:         buildPortalSubURLs(subURI, client.Name),
		PortalEmail:     client.PortalEmail,
		PortalLastLogin: client.PortalLastLogin,
	}, nil
}

func (s *PortalService) GetClientStats(clientName string, limit int) ([]model.Stats, error) {
	client, err := s.GetClientByName(clientName)
	if err != nil {
		return nil, err
	}
	if !client.PortalEnabled {
		return nil, common.NewError("portal is not enabled for this client")
	}
	if limit <= 0 {
		limit = 24
	}
	return s.StatsService.GetStats("user", client.Name, limit)
}

func (s *PortalService) GetOnlineCounts(clientName string) (int, int) {
	if corePtr == nil || corePtr.GetInstance() == nil || corePtr.GetInstance().ConnTracker() == nil {
		return 0, 0
	}
	return corePtr.GetInstance().ConnTracker().CountByUser(clientName)
}

func buildPortalSubURLs(subURI string, clientName string) PortalSubURLs {
	if !strings.HasSuffix(subURI, "/") {
		subURI += "/"
	}
	clientPath := url.PathEscape(clientName)
	defaultURL := subURI + clientPath
	jsonURL := defaultURL + "?format=json"
	clashURL := defaultURL + "?format=clash"
	singBoxURL := "sing-box://import-remote-profile?url=" + url.QueryEscape(jsonURL) + "#" + url.QueryEscape(clientName)
	return PortalSubURLs{
		Default: defaultURL,
		Json:    jsonURL,
		Clash:   clashURL,
		SingBox: singBoxURL,
	}
}
