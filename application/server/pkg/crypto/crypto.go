package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	pbkdf2Algo       = "pbkdf2_sha256"
	pbkdf2Iterations = 100000
	pbkdf2SaltLen    = 16
	pbkdf2KeyLen     = 32
)

// SHA256Hex 计算文本的 SHA-256 十六进制哈希值（64位小写hex）
func SHA256Hex(plaintext string) string {
	return SHA256HexBytes([]byte(plaintext))
}

// SHA256HexBytes 计算字节切片的 SHA-256 十六进制哈希值（64位小写hex）
func SHA256HexBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// PBKDF2SHA256 按 RFC 2898 使用标准库实现 PBKDF2-HMAC-SHA256
func PBKDF2SHA256(password, salt []byte, iter, keyLen int) []byte {
	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	var blockBuf [4]byte

	for block := 1; block <= numBlocks; block++ {
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		binary.BigEndian.PutUint32(blockBuf[:], uint32(block))
		mac.Write(blockBuf[:])
		u := mac.Sum(nil)

		t := make([]byte, len(u))
		copy(t, u)

		for i := 2; i <= iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// HashPassword 使用随机 16 字节盐与 100000 次迭代 PBKDF2-HMAC-SHA256 派生密码哈希
func HashPassword(password string) (string, error) {
	salt := make([]byte, pbkdf2SaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("生成密码盐失败：%w", err)
	}
	dk := PBKDF2SHA256([]byte(password), salt, pbkdf2Iterations, pbkdf2KeyLen)
	return fmt.Sprintf("%s$%d$%s$%s", pbkdf2Algo, pbkdf2Iterations, hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

// VerifyPassword 常量时间核验用户密码与 PBKDF2 编码串
func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != pbkdf2Algo {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := hex.DecodeString(parts[3])
	if err != nil || len(expected) == 0 {
		return false
	}
	actual := PBKDF2SHA256([]byte(password), salt, iter, len(expected))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// EncryptAES256GCM 使用 AES-256-GCM 认证加密病历载荷，返回随机 12 字节 nonce(hex) 与密文+认证标签(hex)
func EncryptAES256GCM(plaintext, key []byte) (string, string, error) {
	if len(key) != 32 {
		return "", "", fmt.Errorf("AES-256 密钥长度必须为 32 字节，当前长度 %d", len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", fmt.Errorf("创建 AES 密码块失败：%w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", fmt.Errorf("创建 AES-GCM 实例失败：%w", err)
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", "", fmt.Errorf("生成随机 Nonce 失败：%w", err)
	}

	sealed := gcm.Seal(nil, nonce, plaintext, nil)
	return hex.EncodeToString(nonce), hex.EncodeToString(sealed), nil
}

// DecryptAES256GCM 解密链下 SQLite 存储的 AES-256-GCM 密文
// 若 hex 非法、nonce 长度异常或 GCM 认证标签校验失败，返回 corrupted=true 以触发链上篡改告警
func DecryptAES256GCM(nonceHex, cipherHex string, key []byte) (plaintext []byte, corrupted bool, err error) {
	if len(key) != 32 {
		return nil, false, fmt.Errorf("AES-256 密钥长度必须为 32 字节")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, false, fmt.Errorf("创建 AES 密码块失败：%w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, false, fmt.Errorf("创建 AES-GCM 实例失败：%w", err)
	}

	nonce, nErr := hex.DecodeString(strings.TrimSpace(nonceHex))
	cipherBytes, cErr := hex.DecodeString(strings.TrimSpace(cipherHex))
	if nErr != nil || len(nonce) != gcm.NonceSize() || cErr != nil || len(cipherBytes) < gcm.Overhead() {
		return nil, true, nil
	}

	plain, openErr := gcm.Open(nil, nonce, cipherBytes, nil)
	if openErr != nil {
		return nil, true, nil
	}
	return plain, false, nil
}

// MaskName 对患者姓名按 rune 脱敏（保留首字，其余替换为 *）
func MaskName(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) <= 1 {
		return "*"
	}
	return string(runes[0]) + strings.Repeat("*", len(runes)-1)
}

// GeneratePatientCode 生成不含个人信息的随机患者唯一编码（格式：PAT-XXXXXX）
func GeneratePatientCode() (string, error) {
	buf := make([]byte, 3)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("生成患者随机编码失败：%w", err)
	}
	return "PAT-" + strings.ToUpper(hex.EncodeToString(buf)), nil
}

func decodeSecretInput(raw string, exactLen int) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) == exactLen {
		return []byte(raw), nil
	}
	if len(raw) == exactLen*2 {
		if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == exactLen {
			return decoded, nil
		}
	}
	return nil, fmt.Errorf("密钥须为 %d 字节原文或 %d 位十六进制字符串", exactLen, exactLen*2)
}

// LoadOrCreateSecret 按环境变量 -> 配置文件 -> 本地持久化密钥文件(0600) 顺序解析密钥
func LoadOrCreateSecret(envName, cfgVal, keyFilePath string, exactLen int) ([]byte, error) {
	if envName != "" {
		if val := strings.TrimSpace(os.Getenv(envName)); val != "" {
			return decodeSecretInput(val, exactLen)
		}
	}
	if strings.TrimSpace(cfgVal) != "" {
		return decodeSecretInput(cfgVal, exactLen)
	}

	if data, err := os.ReadFile(keyFilePath); err == nil {
		trimmed := strings.TrimSpace(string(data))
		if decoded, decErr := decodeSecretInput(trimmed, exactLen); decErr == nil {
			return decoded, nil
		}
	}

	buf := make([]byte, exactLen)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return nil, fmt.Errorf("生成随机密钥失败：%w", err)
	}
	if err := os.MkdirAll(filepath.Dir(keyFilePath), 0755); err != nil {
		return nil, fmt.Errorf("创建密钥目录失败：%w", err)
	}
	if err := os.WriteFile(keyFilePath, []byte(hex.EncodeToString(buf)+"\n"), 0600); err != nil {
		return nil, fmt.Errorf("持久化密钥文件失败：%w", err)
	}
	return buf, nil
}
