package crypto

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestPBKDF2RFC6070Vectors(t *testing.T) {
	v1 := hex.EncodeToString(PBKDF2SHA256([]byte("password"), []byte("salt"), 1, 32))
	want1 := "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b"
	if v1 != want1 {
		t.Fatalf("c=1 got %s, want %s", v1, want1)
	}

	v2 := hex.EncodeToString(PBKDF2SHA256([]byte("password"), []byte("salt"), 2, 32))
	want2 := "ae4d0c95af6b46d32d0adff928f06dd02a303f8ef3c251dfd6e2d85a95474c43"
	if v2 != want2 {
		t.Fatalf("c=2 got %s, want %s", v2, want2)
	}
}

func TestHashAndVerifyPassword(t *testing.T) {
	h1, err := HashPassword("123456")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	h2, err := HashPassword("123456")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}
	if h1 == h2 {
		t.Fatalf("expected distinct salted hashes")
	}
	if !VerifyPassword("123456", h1) {
		t.Fatalf("expected valid password verification")
	}
	if VerifyPassword("wrong", h1) {
		t.Fatalf("expected wrong password to fail")
	}
}

func TestAES256GCMRoundTripAndTamper(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	plain := []byte(`{"patientName":"张伟","diagnosisTitle":"肺炎","content":"完整病历内容"}`)

	nonceHex, cipherHex, err := EncryptAES256GCM(plain, key)
	if err != nil {
		t.Fatalf("EncryptAES256GCM error: %v", err)
	}

	got, corrupted, err := DecryptAES256GCM(nonceHex, cipherHex, key)
	if err != nil || corrupted {
		t.Fatalf("DecryptAES256GCM failed: err=%v corrupted=%v", err, corrupted)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("plaintext mismatch: got %q want %q", got, plain)
	}

	// 篡改密文首字节应触发 GCM 认证失败
	tampered := "0000" + cipherHex[4:]
	if tampered == cipherHex {
		tampered = "ffff" + cipherHex[4:]
	}
	_, corrupted, err = DecryptAES256GCM(nonceHex, tampered, key)
	if err != nil || !corrupted {
		t.Fatalf("expected corrupted=true for tampered ciphertext, got corrupted=%v err=%v", corrupted, err)
	}
}

func TestMaskName(t *testing.T) {
	cases := map[string]string{
		"张伟":   "张*",
		"欧阳修":  "欧**",
		"李":    "*",
		"":     "*",
		"Alice": "A****",
	}
	for in, want := range cases {
		if got := MaskName(in); got != want {
			t.Fatalf("MaskName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLoadOrCreateSecret(t *testing.T) {
	tmp := t.TempDir()
	keyPath := filepath.Join(tmp, ".aes.key")

	k1, err := LoadOrCreateSecret("TEST_EMR_SECRET_NONE", "", keyPath, 32)
	if err != nil || len(k1) != 32 {
		t.Fatalf("create failed: len=%d err=%v", len(k1), err)
	}
	k2, err := LoadOrCreateSecret("TEST_EMR_SECRET_NONE", "", keyPath, 32)
	if err != nil || !bytes.Equal(k1, k2) {
		t.Fatalf("reload mismatch: err=%v", err)
	}

	envKey := hex.EncodeToString(bytes.Repeat([]byte{0xab}, 32))
	t.Setenv("TEST_EMR_SECRET_ENV", envKey)
	k3, err := LoadOrCreateSecret("TEST_EMR_SECRET_ENV", "", keyPath, 32)
	if err != nil || !bytes.Equal(k3, bytes.Repeat([]byte{0xab}, 32)) {
		t.Fatalf("env override failed: err=%v", err)
	}
	if _, err := os.Stat(keyPath); err != nil {
		t.Fatalf("expected key file to exist: %v", err)
	}
}

func TestGeneratePatientCode(t *testing.T) {
	c1, err := GeneratePatientCode()
	if err != nil {
		t.Fatalf("GeneratePatientCode error: %v", err)
	}
	if len(c1) != 10 || c1[:4] != "PAT-" {
		t.Fatalf("unexpected patient code format: %q", c1)
	}
	if _, err := hex.DecodeString(c1[4:]); err != nil {
		t.Fatalf("patient code suffix must be hex: %q (%v)", c1, err)
	}
	seen := map[string]bool{c1: true}
	for i := 0; i < 10; i++ {
		c, err := GeneratePatientCode()
		if err != nil {
			t.Fatalf("GeneratePatientCode error: %v", err)
		}
		seen[c] = true
	}
	if len(seen) < 2 {
		t.Fatalf("expected random patient codes, got only %v", seen)
	}
}
