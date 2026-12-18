package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
)

// SHA256Hex 计算文本的 SHA-256 十六进制哈希值（64位小写hex）
func SHA256Hex(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// HashPassword 对用户登录密码进行带盐 SHA-256 哈希
func HashPassword(username, password string) string {
	return SHA256Hex(fmt.Sprintf("fabric-emr-salt::%s::%s", username, password))
}

// EncryptAES256CTR 使用 AES-256-CTR 加密完整病历正文，返回随机 IV(hex) 与密文(hex)
func EncryptAES256CTR(plaintext string, key []byte) (string, string, error) {
	if len(key) != 32 {
		return "", "", fmt.Errorf("AES-256 密钥长度必须为 32 字节，当前长度 %d", len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", "", fmt.Errorf("创建 AES 密码块失败：%w", err)
	}

	iv := make([]byte, aes.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return "", "", fmt.Errorf("生成随机 IV 失败：%w", err)
	}

	plainBytes := []byte(plaintext)
	cipherBytes := make([]byte, len(plainBytes))
	stream := cipher.NewCTR(block, iv)
	stream.XORKeyStream(cipherBytes, plainBytes)

	return hex.EncodeToString(iv), hex.EncodeToString(cipherBytes), nil
}

// DecryptAES256CTR 解密链下 SQLite 存储的病历密文
// 若密文在 SQLite 中被手工篡改为非合法十六进制字符，则返回 corrupted=true 并以原始被污染内容参与重算哈希，确保 100% 触发篡改哈希比对告警
func DecryptAES256CTR(ivHex string, cipherHex string, key []byte) (plaintext string, corrupted bool, err error) {
	if len(key) != 32 {
		return "", false, fmt.Errorf("AES-256 密钥长度必须为 32 字节")
	}

	iv, ivErr := hex.DecodeString(ivHex)
	cipherBytes, cErr := hex.DecodeString(cipherHex)
	if ivErr != nil || len(iv) != aes.BlockSize || cErr != nil {
		// 密文或 IV 格式已被外部直接破坏，返回污染串以触发哈希不一致告警
		return "[CORRUPTED_CIPHERTEXT]:" + ivHex + ":" + cipherHex, true, nil
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", false, fmt.Errorf("创建 AES 密码块失败：%w", err)
	}

	plainBytes := make([]byte, len(cipherBytes))
	stream := cipher.NewCTR(block, iv)
	stream.XORKeyStream(plainBytes, cipherBytes)

	return string(plainBytes), false, nil
}
