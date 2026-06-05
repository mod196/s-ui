package service

import (
	"encoding/json"
	"testing"

	"github.com/alireza0/s-ui/database"
	"github.com/alireza0/s-ui/database/model"
)

func TestPortalLoginSuccessAndWrongPassword(t *testing.T) {
	setupClientTestDB(t)
	client := baseClient("leo")
	client.PortalEnabled = true
	client.PortalEmail = "leo@example.com"
	client.PortalPassword = "demo123456"
	saveClient(t, &ClientService{}, "new", client)

	portal := &PortalService{}
	loggedIn, err := portal.Login("leo", "demo123456", "127.0.0.1")
	if err != nil {
		t.Fatalf("expected portal login success: %v", err)
	}
	if loggedIn.Name != "leo" || loggedIn.PortalLastLogin == "" {
		t.Fatalf("unexpected login result: %+v", loggedIn)
	}

	if _, err := portal.Login("leo", "bad-password", "127.0.0.1"); err == nil {
		t.Fatal("expected wrong password to fail")
	}
}

func TestPortalLoginRequiresEnabledClient(t *testing.T) {
	setupClientTestDB(t)
	client := baseClient("haichao")
	client.PortalEnabled = false
	client.PortalPassword = "demo123456"
	saveClient(t, &ClientService{}, "new", client)

	if _, err := (&PortalService{}).Login("haichao", "demo123456", "127.0.0.1"); err == nil {
		t.Fatal("expected disabled portal client to fail")
	}
}

func TestPortalDuplicateEmailRejected(t *testing.T) {
	setupClientTestDB(t)
	svc := &ClientService{}

	first := baseClient("leo")
	first.PortalEnabled = true
	first.PortalEmail = "same@example.com"
	first.PortalPassword = "demo123456"
	saveClient(t, svc, "new", first)

	second := baseClient("haichao")
	second.PortalEnabled = true
	second.PortalEmail = "SAME@example.com"
	second.PortalPassword = "demo123456"
	data := mustMarshalClient(t, second)
	tx := database.GetDB().Begin()
	_, err := svc.Save(tx, "new", data, "example.com")
	tx.Rollback()
	if err == nil {
		t.Fatal("expected duplicate portal email to fail")
	}
}

func TestPortalEmailMapsToSingleClient(t *testing.T) {
	setupClientTestDB(t)
	client := baseClient("xueshen")
	client.PortalEnabled = true
	client.PortalEmail = "xueshen@example.com"
	client.PortalPassword = "demo123456"
	saveClient(t, &ClientService{}, "new", client)

	found, err := (&PortalService{}).GetClientByPortalEmail("XUESHEN@example.com")
	if err != nil {
		t.Fatalf("expected email lookup success: %v", err)
	}
	if found.Name != "xueshen" {
		t.Fatalf("expected xueshen, got %s", found.Name)
	}
}

func mustMarshalClient(t *testing.T, client model.Client) []byte {
	t.Helper()
	data, err := json.Marshal(client)
	if err != nil {
		t.Fatalf("marshal client: %v", err)
	}
	return data
}
