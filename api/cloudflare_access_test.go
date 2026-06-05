package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCloudflareAccessVerifierExtractsEmail(t *testing.T) {
	privateKey, certPEM := testAccessCert(t)
	audience := "portal-aud"
	var teamDomain string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cdn-cgi/access/certs" {
			t.Fatalf("unexpected cert path: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"public_certs": []map[string]string{
				{"kid": "test-key", "cert": certPEM},
			},
		})
	}))
	defer server.Close()
	teamDomain = server.URL

	token := signAccessJWT(t, privateKey, "test-key", map[string]interface{}{
		"iss":   teamDomain,
		"aud":   audience,
		"email": "Leo@Example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})

	email, err := newCloudflareAccessVerifier(teamDomain, audience).verify(context.Background(), token)
	if err != nil {
		t.Fatalf("verify access token: %v", err)
	}
	if email != "leo@example.com" {
		t.Fatalf("expected normalized email, got %s", email)
	}
}

func TestCloudflareAccessVerifierRejectsWrongAudience(t *testing.T) {
	privateKey, certPEM := testAccessCert(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"public_certs": []map[string]string{
				{"kid": "test-key", "cert": certPEM},
			},
		})
	}))
	defer server.Close()

	token := signAccessJWT(t, privateKey, "test-key", map[string]interface{}{
		"iss":   server.URL,
		"aud":   "wrong-aud",
		"email": "leo@example.com",
		"exp":   time.Now().Add(time.Hour).Unix(),
	})

	if _, err := newCloudflareAccessVerifier(server.URL, "portal-aud").verify(context.Background(), token); err == nil {
		t.Fatal("expected wrong audience to fail")
	}
}

func testAccessCert(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "cloudflare-access-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	return privateKey, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func signAccessJWT(t *testing.T, key *rsa.PrivateKey, kid string, payload map[string]interface{}) string {
	t.Helper()
	header := map[string]string{"alg": "RS256", "kid": kid}
	headerJSON, _ := json.Marshal(header)
	payloadJSON, _ := json.Marshal(payload)
	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." + base64.RawURLEncoding.EncodeToString(payloadJSON)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
}
