package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/alireza0/s-ui/config"
	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
	"github.com/alireza0/s-ui/service"
)

func seedPortalDemo() {
	if !config.IsDebug() {
		fmt.Println("portal-seed-demo is only available when SUI_DEBUG=true")
		return
	}
	if os.Getenv("SUI_DB_FOLDER") == "" {
		fmt.Println("refusing to seed demo data without SUI_DB_FOLDER")
		return
	}
	if err := database.InitDB(config.GetDBPath()); err != nil {
		fmt.Println("init db failed:", err)
		return
	}
	_, _ = (&service.SettingService{}).GetAllSetting()

	db := database.GetDB()
	hash, err := service.HashPortalPassword("demo123456")
	if err != nil {
		fmt.Println("hash demo password failed:", err)
		return
	}

	now := time.Now().Unix()
	anchorAt := now - 25*3600
	if err := db.Model(model.Setting{}).
		Where("key = ?", "trafficPoolAnchorAt").
		Update("value", strconv.FormatInt(anchorAt, 10)).Error; err != nil {
		fmt.Println("save demo traffic pool anchor failed:", err)
		return
	}
	resetAt := now + 17*86400
	clients := []model.Client{
		demoPortalClient("leo", "leo@example.com", 200, 8, 0.41, resetAt, hash),
		demoPortalClient("haichao", "haichao@example.com", 200, 15, 0.26, resetAt, hash),
		demoPortalClient("xueshen", "xueshen@example.com", 200, 1, 0.17, resetAt, hash),
	}
	for _, client := range clients {
		var existing model.Client
		err := db.Model(model.Client{}).Where("name = ?", client.Name).First(&existing).Error
		if err == nil {
			client.Id = existing.Id
		}
		if err := db.Save(&client).Error; err != nil {
			fmt.Println("save demo client failed:", err)
			return
		}
	}

	names := []string{"leo", "haichao", "xueshen"}
	_ = db.Where("resource = ? AND tag IN ?", "user", names).Delete(model.Stats{}).Error
	stats := make([]model.Stats, 0, len(names)*48)
	for i, name := range names {
		for h := 24; h > 0; h-- {
			ts := now - int64(h*3600)
			base := int64((i + 1) * (25 - h) * 1024 * 1024)
			stats = append(stats,
				model.Stats{DateTime: ts, Resource: "user", Tag: name, Direction: true, Traffic: base / 3},
				model.Stats{DateTime: ts, Resource: "user", Tag: name, Direction: false, Traffic: base},
			)
		}
	}
	if err := db.Create(&stats).Error; err != nil {
		fmt.Println("save demo stats failed:", err)
		return
	}
	fmt.Println("portal demo clients created: leo, haichao, xueshen")
	fmt.Println("portal demo password: demo123456")
}

func demoPortalClient(name string, email string, volumeGiB int64, upGiB float64, downGiB float64, resetAt int64, hash string) model.Client {
	inbounds, _ := json.Marshal([]uint{})
	config, _ := json.Marshal(map[string]interface{}{})
	links, _ := json.Marshal([]map[string]string{})
	gib := float64(1024 * 1024 * 1024)
	return model.Client{
		Enable:             true,
		Name:               name,
		Config:             config,
		Inbounds:           inbounds,
		Links:              links,
		Volume:             volumeGiB * 1024 * 1024 * 1024,
		Expiry:             0,
		Up:                 int64(upGiB * gib),
		Down:               int64(downGiB * gib),
		Desc:               "portal demo user",
		Group:              "demo",
		DelayStart:         false,
		AutoReset:          true,
		ResetDays:          30,
		NextReset:          resetAt,
		DisableReason:      "",
		PortalEnabled:      true,
		PortalEmail:        email,
		PortalPasswordHash: hash,
	}
}
