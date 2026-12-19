package sqlite

import (
	"application/pkg/crypto"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

var db *sql.DB

// User 系统账号（医院甲医生 / 患者 / 医院乙医生）
type User struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	RealName    string `json:"realName"`
	Role        string `json:"role"`        // HOSPITAL_A / PATIENT / HOSPITAL_B
	OrgMSP      string `json:"orgMsp"`      // Org1MSP / Org2MSP / Org3MSP
	Department  string `json:"department"`
	PatientCode string `json:"patientCode"` // 患者脱敏随机唯一编码（如 PAT-3B7E91），医生账号为空
	CreatedAt   string `json:"createdAt"`
}

// StoredMedicalRecord 链下 SQLite 存储的 AES-256-GCM 加密病历载荷（不含患者明文姓名与诊断）
type StoredMedicalRecord struct {
	RecordID         string `json:"recordId"`
	PatientID        string `json:"patientId"`
	CipherAlgo       string `json:"cipherAlgo"`
	IVHex            string `json:"ivHex"`
	EncryptedContent string `json:"encryptedContent"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
}

// InitSQLite 初始化本地 SQLite 数据库文件、表结构及默认演示账号
func InitSQLite(dbPath string) error {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("创建 SQLite 数据目录失败：%w", err)
	}

	conn, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return fmt.Errorf("打开 SQLite 数据库失败：%w", err)
	}
	conn.SetMaxOpenConns(1)

	// 使用 DELETE 日志模式，确保外部 sqlite3 命令行手工改动数据后无需重启服务即可实时生效
	pragmas := []string{
		"PRAGMA journal_mode=DELETE;",
		"PRAGMA synchronous=FULL;",
		"PRAGMA busy_timeout=5000;",
	}
	for _, p := range pragmas {
		if _, err := conn.Exec(p); err != nil {
			_ = conn.Close()
			return fmt.Errorf("执行 SQLite PRAGMA 失败：%w", err)
		}
	}

	schema := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		password_hash TEXT NOT NULL,
		real_name TEXT NOT NULL,
		role TEXT NOT NULL,
		org_msp TEXT NOT NULL,
		department TEXT NOT NULL DEFAULT '',
		patient_code TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL
	);

	CREATE TABLE IF NOT EXISTS medical_records (
		record_id TEXT PRIMARY KEY,
		patient_id TEXT NOT NULL,
		cipher_algo TEXT NOT NULL DEFAULT 'AES-256-GCM',
		iv_hex TEXT NOT NULL,
		encrypted_content TEXT NOT NULL,
		created_at TEXT NOT NULL,
		updated_at TEXT NOT NULL
	);
	`
	if _, err := conn.Exec(schema); err != nil {
		_ = conn.Close()
		return fmt.Errorf("初始化 SQLite 表结构失败：%w", err)
	}

	db = conn
	if err := ensurePatientCodeColumn(); err != nil {
		_ = conn.Close()
		return err
	}
	return seedDefaultUsers()
}

func ensurePatientCodeColumn() error {
	rows, err := db.Query("PRAGMA table_info(users)")
	if err != nil {
		return fmt.Errorf("检查 users 表字段失败：%w", err)
	}
	hasCol := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		if name == "patient_code" {
			hasCol = true
		}
	}
	_ = rows.Close()

	if !hasCol {
		if _, err := db.Exec(`ALTER TABLE users ADD COLUMN patient_code TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("升级 users 表添加 patient_code 列失败：%w", err)
		}
	}

	// 为历史已存在但缺少 patient_code 的患者账号补齐唯一随机编码
	pRows, err := db.Query(`SELECT id, username FROM users WHERE role = 'PATIENT' AND (patient_code IS NULL OR patient_code = '')`)
	if err != nil {
		return err
	}
	type missingP struct {
		id       int64
		username string
	}
	var missing []missingP
	for pRows.Next() {
		var m missingP
		if err := pRows.Scan(&m.id, &m.username); err != nil {
			_ = pRows.Close()
			return err
		}
		missing = append(missing, m)
	}
	_ = pRows.Close()

	for _, m := range missing {
		code, err := allocateUniquePatientCode(m.username)
		if err != nil {
			return err
		}
		if _, err := db.Exec(`UPDATE users SET patient_code = ? WHERE id = ?`, code, m.id); err != nil {
			return err
		}
	}
	return nil
}

func allocateUniquePatientCode(username string) (string, error) {
	if username == "patient_zhang" {
		return "PAT-3B7E91", nil
	}
	if username == "patient_wang" {
		return "PAT-9C4D28", nil
	}
	for i := 0; i < 8; i++ {
		code, err := crypto.GeneratePatientCode()
		if err != nil {
			return "", err
		}
		var count int
		if err := db.QueryRow(`SELECT COUNT(1) FROM users WHERE patient_code = ?`, code).Scan(&count); err != nil {
			return "", err
		}
		if count == 0 {
			return code, nil
		}
	}
	return "", fmt.Errorf("分配唯一患者编码失败，请重试")
}

// RoleToOrgMSP 角色转对应联盟链 MSP
func RoleToOrgMSP(role string) (string, error) {
	switch role {
	case "HOSPITAL_A":
		return "Org1MSP", nil
	case "PATIENT":
		return "Org2MSP", nil
	case "HOSPITAL_B":
		return "Org3MSP", nil
	default:
		return "", fmt.Errorf("未知的角色类型：%s", role)
	}
}

func seedDefaultUsers() error {
	defaults := []struct {
		username    string
		password    string
		realName    string
		role        string
		orgMSP      string
		department  string
		patientCode string
	}{
		{"doc_chen", "123456", "陈建国 主任医师", "HOSPITAL_A", "Org1MSP", "心血管内科", ""},
		{"doc_lin", "123456", "林晓雯 主治医师", "HOSPITAL_A", "Org1MSP", "呼吸内科", ""},
		{"patient_zhang", "123456", "张伟", "PATIENT", "Org2MSP", "患者本人", "PAT-3B7E91"},
		{"patient_wang", "123456", "王芳", "PATIENT", "Org2MSP", "患者本人", "PAT-9C4D28"},
		{"doc_zhao", "123456", "赵明远 主任医师", "HOSPITAL_B", "Org3MSP", "心胸外科", ""},
		{"doc_su", "123456", "苏晴 副主任医师", "HOSPITAL_B", "Org3MSP", "神经内科", ""},
	}

	now := time.Now().Format(time.RFC3339)
	for _, u := range defaults {
		var count int
		if err := db.QueryRow("SELECT COUNT(1) FROM users WHERE username = ?", u.username).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			pwdHash, err := crypto.HashPassword(u.password)
			if err != nil {
				return fmt.Errorf("生成默认账号[%s]密码哈希失败：%w", u.username, err)
			}
			if _, err := db.Exec(
				`INSERT INTO users (username, password_hash, real_name, role, org_msp, department, patient_code, created_at)
				 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				u.username, pwdHash, u.realName, u.role, u.orgMSP, u.department, u.patientCode, now,
			); err != nil {
				return fmt.Errorf("初始化默认账号[%s]失败：%w", u.username, err)
			}
		}
	}
	return nil
}

// AuthenticateUser 校验用户账号密码（PBKDF2-HMAC-SHA256 常量时间比对，可选限定门户角色）
func AuthenticateUser(username, password, expectedRole string) (*User, error) {
	username = strings.TrimSpace(username)
	var u User
	var pwdHash string
	err := db.QueryRow(
		`SELECT id, username, password_hash, real_name, role, org_msp, department, patient_code, created_at
		 FROM users WHERE username = ?`,
		username,
	).Scan(&u.ID, &u.Username, &pwdHash, &u.RealName, &u.Role, &u.OrgMSP, &u.Department, &u.PatientCode, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("账号或密码不正确")
	}
	if err != nil {
		return nil, fmt.Errorf("查询用户失败：%w", err)
	}

	if !crypto.VerifyPassword(password, pwdHash) {
		return nil, fmt.Errorf("账号或密码不正确")
	}
	if expectedRole != "" && u.Role != expectedRole {
		return nil, fmt.Errorf("该账号所属角色为 [%s]，无法登录当前机构端", u.Role)
	}
	return &u, nil
}

// RegisterUser 注册新用户写入 SQLite（患者角色自动分配不含个人信息的随机唯一编码 PAT-XXXXXX）
func RegisterUser(username, password, realName, role, department string) (*User, error) {
	username = strings.TrimSpace(username)
	realName = strings.TrimSpace(realName)
	if username == "" || password == "" || realName == "" {
		return nil, fmt.Errorf("用户名、密码和姓名不能为空")
	}
	if len(password) < 6 {
		return nil, fmt.Errorf("登录密码长度至少为 6 位")
	}
	orgMSP, err := RoleToOrgMSP(role)
	if err != nil {
		return nil, err
	}
	patientCode := ""
	if role == "PATIENT" {
		if department == "" {
			department = "患者本人"
		}
		patientCode, err = allocateUniquePatientCode(username)
		if err != nil {
			return nil, err
		}
	}

	now := time.Now().Format(time.RFC3339)
	pwdHash, err := crypto.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("加密用户密码失败：%w", err)
	}
	res, err := db.Exec(
		`INSERT INTO users (username, password_hash, real_name, role, org_msp, department, patient_code, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		username, pwdHash, realName, role, orgMSP, department, patientCode, now,
	)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return nil, fmt.Errorf("用户名 [%s] 已存在", username)
		}
		return nil, fmt.Errorf("创建用户失败：%w", err)
	}
	id, _ := res.LastInsertId()
	return &User{
		ID:          id,
		Username:    username,
		RealName:    realName,
		Role:        role,
		OrgMSP:      orgMSP,
		Department:  department,
		PatientCode: patientCode,
		CreatedAt:   now,
	}, nil
}

// ListUsers 按角色查询账号列表（不含密码哈希）
func ListUsers(role string) ([]User, error) {
	var rows *sql.Rows
	var err error
	if role != "" {
		rows, err = db.Query(
			`SELECT id, username, real_name, role, org_msp, department, patient_code, created_at
			 FROM users WHERE role = ? ORDER BY id ASC`, role,
		)
	} else {
		rows, err = db.Query(
			`SELECT id, username, real_name, role, org_msp, department, patient_code, created_at
			 FROM users ORDER BY id ASC`,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]User, 0)
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.RealName, &u.Role, &u.OrgMSP, &u.Department, &u.PatientCode, &u.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, nil
}

// GetUserByUsername 查询单个账号信息
func GetUserByUsername(username string) (*User, error) {
	var u User
	err := db.QueryRow(
		`SELECT id, username, real_name, role, org_msp, department, patient_code, created_at
		 FROM users WHERE username = ?`,
		strings.TrimSpace(username),
	).Scan(&u.ID, &u.Username, &u.RealName, &u.Role, &u.OrgMSP, &u.Department, &u.PatientCode, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("账号 [%s] 不存在", username)
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUserByUsernameOrCode 支持按登录用户名或脱敏随机编码 PAT-XXXXXX 查询账号
func GetUserByUsernameOrCode(identifier string) (*User, error) {
	trimmed := strings.TrimSpace(identifier)
	var u User
	err := db.QueryRow(
		`SELECT id, username, real_name, role, org_msp, department, patient_code, created_at
		 FROM users WHERE username = ? OR patient_code = ?`,
		trimmed, trimmed,
	).Scan(&u.ID, &u.Username, &u.RealName, &u.Role, &u.OrgMSP, &u.Department, &u.PatientCode, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("患者账号或编码 [%s] 不存在", identifier)
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// SaveEncryptedRecord 保存 AES-256-GCM 加密后的病历载荷至本地 SQLite
func SaveEncryptedRecord(recordID, patientID, ivHex, encryptedContent string) error {
	now := time.Now().Format(time.RFC3339)
	_, err := db.Exec(
		`INSERT INTO medical_records (record_id, patient_id, cipher_algo, iv_hex, encrypted_content, created_at, updated_at)
		 VALUES (?, ?, 'AES-256-GCM', ?, ?, ?, ?)`,
		recordID, patientID, ivHex, encryptedContent, now, now,
	)
	if err != nil {
		return fmt.Errorf("写入 SQLite 加密病历失败：%w", err)
	}
	return nil
}

// DeleteEncryptedRecord 当链上交易失败时回滚删除刚写入 SQLite 的记录，避免链上链下不一致
func DeleteEncryptedRecord(recordID string) error {
	_, err := db.Exec(`DELETE FROM medical_records WHERE record_id = ?`, recordID)
	return err
}

// GetEncryptedRecord 从本地 SQLite 读取加密病历记录
func GetEncryptedRecord(recordID string) (*StoredMedicalRecord, error) {
	var rec StoredMedicalRecord
	err := db.QueryRow(
		`SELECT record_id, patient_id, cipher_algo, iv_hex, encrypted_content, created_at, updated_at
		 FROM medical_records WHERE record_id = ?`,
		recordID,
	).Scan(
		&rec.RecordID,
		&rec.PatientID,
		&rec.CipherAlgo,
		&rec.IVHex,
		&rec.EncryptedContent,
		&rec.CreatedAt,
		&rec.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取 SQLite 加密病历失败：%w", err)
	}
	return &rec, nil
}
