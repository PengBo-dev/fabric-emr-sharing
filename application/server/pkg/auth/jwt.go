package auth

import (
	"application/utils"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const contextClaimsKey = "authClaims"

// Claims JWT 载荷声明
type Claims struct {
	Username    string `json:"sub"`
	RealName    string `json:"name"`
	Role        string `json:"role"`
	OrgMSP      string `json:"orgMsp"`
	Department  string `json:"department"`
	PatientCode string `json:"patientCode,omitempty"`
	IssuedAt    int64  `json:"iat"`
	ExpiresAt   int64  `json:"exp"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

func signHS256(signingInput string, secret []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signingInput))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// GenerateToken 使用标准库 HMAC-SHA256 签发 JWT
func GenerateToken(claims Claims, secret []byte, ttl time.Duration) (string, error) {
	if len(secret) < 16 {
		return "", errors.New("JWT 签名密钥长度不足")
	}
	now := time.Now()
	claims.IssuedAt = now.Unix()
	claims.ExpiresAt = now.Add(ttl).Unix()

	hdrBytes, err := json.Marshal(jwtHeader{Alg: "HS256", Typ: "JWT"})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString(hdrBytes) + "." + base64.RawURLEncoding.EncodeToString(payloadBytes)
	sig := signHS256(signingInput, secret)
	return signingInput + "." + sig, nil
}

// ParseToken 校验并解析 HS256 JWT
func ParseToken(tokenStr string, secret []byte) (*Claims, error) {
	parts := strings.Split(strings.TrimSpace(tokenStr), ".")
	if len(parts) != 3 {
		return nil, errors.New("token 格式无效")
	}

	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("token 头部解码失败")
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != "HS256" {
		return nil, errors.New("不支持的 token 签名算法")
	}

	expectedSig := signHS256(parts[0]+"."+parts[1], secret)
	if !hmac.Equal([]byte(expectedSig), []byte(parts[2])) {
		return nil, errors.New("token 签名校验失败")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("token 载荷解码失败")
	}
	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("token 载荷解析失败")
	}
	if claims.Username == "" || claims.Role == "" {
		return nil, errors.New("token 缺少必要身份声明")
	}
	if time.Now().Unix() >= claims.ExpiresAt {
		return nil, errors.New("登录状态已过期，请重新登录")
	}
	return &claims, nil
}

// RequireAuth Gin 鉴权中间件：强制校验 Bearer token
func RequireAuth(secret []byte) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
		if !strings.HasPrefix(authHeader, "Bearer ") {
			utils.Unauthorized(c, "未提供有效的登录凭证，请先登录")
			c.Abort()
			return
		}
		tokenStr := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		claims, err := ParseToken(tokenStr, secret)
		if err != nil {
			utils.Unauthorized(c, fmt.Sprintf("身份认证失败：%s", err.Error()))
			c.Abort()
			return
		}
		c.Set(contextClaimsKey, claims)
		c.Next()
	}
}

// RequireRole Gin 角色校验中间件（RBAC）
func RequireRole(allowed ...string) gin.HandlerFunc {
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, r := range allowed {
		allowedSet[r] = struct{}{}
	}
	return func(c *gin.Context) {
		claims := GetClaims(c)
		if claims == nil {
			utils.Unauthorized(c, "未通过身份认证")
			c.Abort()
			return
		}
		if _, ok := allowedSet[claims.Role]; !ok {
			utils.Forbidden(c, fmt.Sprintf("权限拒绝：当前角色 [%s] 无权访问该接口", claims.Role), nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

// GetClaims 从 Gin 上下文读取已验签用户身份
func GetClaims(c *gin.Context) *Claims {
	val, ok := c.Get(contextClaimsKey)
	if !ok {
		return nil
	}
	claims, _ := val.(*Claims)
	return claims
}
