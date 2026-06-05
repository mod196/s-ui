package api

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/alireza0/s-ui/util/common"
)

type cloudflareAccessVerifier struct {
	teamDomain string
	audience   string
	httpClient *http.Client
}

type cfAccessJWTHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type cfAccessJWTPayload struct {
	Iss   string      `json:"iss"`
	Aud   interface{} `json:"aud"`
	Email string      `json:"email"`
	Exp   int64       `json:"exp"`
	Nbf   int64       `json:"nbf"`
}

type cfAccessCerts struct {
	PublicCerts []struct {
		Kid  string `json:"kid"`
		Cert string `json:"cert"`
	} `json:"public_certs"`
	Keys []struct {
		Kty string `json:"kty"`
		Kid string `json:"kid"`
		Alg string `json:"alg"`
		N   string `json:"n"`
		E   string `json:"e"`
	} `json:"keys"`
}

func newCloudflareAccessVerifier(teamDomain string, audience string) *cloudflareAccessVerifier {
	return &cloudflareAccessVerifier{
		teamDomain: normalizeTeamDomain(teamDomain),
		audience:   strings.TrimSpace(audience),
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}
}

func (v *cloudflareAccessVerifier) verify(ctx context.Context, token string) (string, error) {
	if v.teamDomain == "" || v.audience == "" {
		return "", common.NewError("cloudflare access is not configured")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", common.NewError("invalid cloudflare access token")
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", err
	}
	header := cfAccessJWTHeader{}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return "", err
	}
	if header.Alg != "RS256" {
		return "", common.NewError("unsupported cloudflare access token alg: ", header.Alg)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	payload := cfAccessJWTPayload{}
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return "", err
	}
	if payload.Iss != v.teamDomain {
		return "", common.NewError("invalid cloudflare access issuer")
	}
	if !audienceMatches(payload.Aud, v.audience) {
		return "", common.NewError("invalid cloudflare access audience")
	}
	now := time.Now().Unix()
	if payload.Exp <= now {
		return "", common.NewError("cloudflare access token expired")
	}
	if payload.Nbf > 0 && payload.Nbf > now {
		return "", common.NewError("cloudflare access token is not active yet")
	}
	if payload.Email == "" {
		return "", common.NewError("cloudflare access token has no email")
	}

	key, err := v.fetchPublicKey(ctx, header.Kid)
	if err != nil {
		return "", err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], sig); err != nil {
		return "", common.NewError("invalid cloudflare access token signature")
	}
	return strings.ToLower(strings.TrimSpace(payload.Email)), nil
}

func (v *cloudflareAccessVerifier) fetchPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.teamDomain+"/cdn-cgi/access/certs", nil)
	if err != nil {
		return nil, err
	}
	resp, err := v.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, common.NewError("failed to fetch cloudflare access certs: ", resp.Status)
	}

	certs := cfAccessCerts{}
	if err := json.NewDecoder(resp.Body).Decode(&certs); err != nil {
		return nil, err
	}
	for _, cert := range certs.PublicCerts {
		if cert.Kid != "" && kid != "" && cert.Kid != kid {
			continue
		}
		key, err := parseRSAPublicKeyFromPEM(cert.Cert)
		if err == nil {
			return key, nil
		}
	}
	for _, key := range certs.Keys {
		if key.Kid != "" && kid != "" && key.Kid != kid {
			continue
		}
		if key.Kty != "RSA" {
			continue
		}
		pub, err := parseRSAPublicKeyFromJWK(key.N, key.E)
		if err == nil {
			return pub, nil
		}
	}
	return nil, common.NewError("cloudflare access public key not found")
}

func parseRSAPublicKeyFromPEM(certPEM string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil {
		return nil, common.NewError("invalid certificate pem")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, common.NewError("cloudflare access cert is not RSA")
	}
	return key, nil
}

func parseRSAPublicKeyFromJWK(n string, e string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(n)
	if err != nil {
		return nil, err
	}
	eb, err := base64.RawURLEncoding.DecodeString(e)
	if err != nil {
		return nil, err
	}
	exponent := 0
	for _, b := range eb {
		exponent = exponent<<8 + int(b)
	}
	if exponent == 0 {
		return nil, common.NewError("invalid RSA exponent")
	}
	return &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: exponent}, nil
}

func normalizeTeamDomain(teamDomain string) string {
	teamDomain = strings.TrimSpace(teamDomain)
	teamDomain = strings.TrimRight(teamDomain, "/")
	return teamDomain
}

func audienceMatches(aud interface{}, expected string) bool {
	switch value := aud.(type) {
	case string:
		return value == expected
	case []interface{}:
		for _, item := range value {
			if itemStr, ok := item.(string); ok && itemStr == expected {
				return true
			}
		}
	}
	return false
}
