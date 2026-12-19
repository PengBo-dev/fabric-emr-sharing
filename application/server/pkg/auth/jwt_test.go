package auth

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestGenerateAndParseToken(t *testing.T) {
	secret := bytes.Repeat([]byte{0x19}, 32)
	tok, err := GenerateToken(Claims{
		Username: "patient_zhang",
		RealName: "张伟",
		Role:     "PATIENT",
		OrgMSP:   "Org2MSP",
	}, secret, time.Hour)
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}

	claims, err := ParseToken(tok, secret)
	if err != nil {
		t.Fatalf("ParseToken error: %v", err)
	}
	if claims.Username != "patient_zhang" || claims.Role != "PATIENT" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// 篡改 payload
	parts := strings.Split(tok, ".")
	tamperedPayload := base64.RawURLEncoding.EncodeToString([]byte(`{"sub":"doc_chen","role":"HOSPITAL_A","exp":9999999999}`))
	if _, err := ParseToken(parts[0]+"."+tamperedPayload+"."+parts[2], secret); err == nil {
		t.Fatalf("expected tampered token to fail")
	}

	// 篡改 alg=none
	noneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	if _, err := ParseToken(noneHdr+"."+parts[1]+"."+parts[2], secret); err == nil {
		t.Fatalf("expected alg=none to fail")
	}

	// 过期 token
	expiredTok, err := GenerateToken(Claims{
		Username: "doc_chen",
		Role:     "HOSPITAL_A",
	}, secret, -time.Second)
	if err != nil {
		t.Fatalf("GenerateToken error: %v", err)
	}
	if _, err := ParseToken(expiredTok, secret); err == nil {
		t.Fatalf("expected expired token to fail")
	}
}

func TestAuthAndRoleMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	secret := bytes.Repeat([]byte{0x2a}, 32)

	r := gin.New()
	r.GET("/hospital-a", RequireAuth(secret), RequireRole("HOSPITAL_A"), func(c *gin.Context) {
		c.String(http.StatusOK, GetClaims(c).Username)
	})

	// 1. 无 token -> 401
	req := httptest.NewRequest(http.MethodGet, "/hospital-a", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}

	// 2. 错误角色 -> 403
	patientTok, _ := GenerateToken(Claims{Username: "patient_zhang", Role: "PATIENT"}, secret, time.Hour)
	req = httptest.NewRequest(http.MethodGet, "/hospital-a", nil)
	req.Header.Set("Authorization", "Bearer "+patientTok)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", w.Code)
	}

	// 3. 正确角色 -> 200
	docTok, _ := GenerateToken(Claims{Username: "doc_chen", Role: "HOSPITAL_A"}, secret, time.Hour)
	req = httptest.NewRequest(http.MethodGet, "/hospital-a", nil)
	req.Header.Set("Authorization", "Bearer "+docTok)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Body.String() != "doc_chen" {
		t.Fatalf("expected 200 doc_chen, got %d %q", w.Code, w.Body.String())
	}
}
