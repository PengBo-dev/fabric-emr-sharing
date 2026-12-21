package service

import (
	"application/config"
	"application/pkg/crypto"
	"application/pkg/fabric"
	"application/pkg/sqlite"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	ORG_HOSPITAL_A = "org1" // 医院甲 -> Org1MSP
	ORG_PATIENT    = "org2" // 患者端 -> Org2MSP
	ORG_HOSPITAL_B = "org3" // 医院乙 -> Org3MSP

	TARGET_HOSPITAL_B_MSP = "Org3MSP"

	deniedCooldownTTL = 60 * time.Second
)

// AccessDeniedError 链上授权核验未通过错误
type AccessDeniedError struct {
	RecordID     string `json:"recordId"`
	AuthStatus   string `json:"authStatus"`
	ExpiresAt    string `json:"expiresAt,omitempty"`
	Reason       string `json:"reason"`
	AuditTxID    string `json:"auditTxId,omitempty"`
	Deduplicated bool   `json:"deduplicated,omitempty"`
}

func (e *AccessDeniedError) Error() string {
	return e.Reason
}

// DataTamperedError 链下 SQLite 数据被篡改错误（GCM 认证失败或哈希比对不一致）
type DataTamperedError struct {
	RecordID          string `json:"recordId"`
	PatientName       string `json:"patientName"`
	DiagnosisTitle    string `json:"diagnosisTitle"`
	SourceHospital    string `json:"sourceHospital"`
	ExpectedHash      string `json:"expectedHash"` // 链上不可篡改存证 SHA-256
	ActualHash        string `json:"actualHash"`   // 链下重算哈希（明文）或损坏密文留证摘要
	CorruptedRaw      bool   `json:"corruptedRaw"` // 密文格式或 GCM 认证标签是否被破坏
	AuditTxID         string `json:"auditTxId,omitempty"`
	AlertDeduplicated bool   `json:"alertDeduplicated,omitempty"`
	AlertPersistError string `json:"alertPersistError,omitempty"`
	Reason            string `json:"reason"`
}

func (e *DataTamperedError) Error() string {
	return e.Reason
}

// RecordPayload 链下加密与 SHA-256 哈希存证的完整敏感病历载荷（字段顺序固定，序列化确定）
type RecordPayload struct {
	PatientName    string `json:"patientName"`
	DiagnosisTitle string `json:"diagnosisTitle"`
	Content        string `json:"content"`
}

type deniedCacheEntry struct {
	auditTxID string
	expiresAt time.Time
}

// EMRService 电子病历核心业务服务
type EMRService struct {
	deniedMu       sync.Mutex
	deniedCooldown map[string]deniedCacheEntry
}

func NewEMRService() *EMRService {
	return &EMRService{
		deniedCooldown: make(map[string]deniedCacheEntry),
	}
}

func (s *EMRService) lookupDeniedCooldown(key string) (string, bool) {
	s.deniedMu.Lock()
	defer s.deniedMu.Unlock()
	if s.deniedCooldown == nil {
		return "", false
	}
	entry, ok := s.deniedCooldown[key]
	if !ok {
		return "", false
	}
	if time.Now().After(entry.expiresAt) {
		delete(s.deniedCooldown, key)
		return "", false
	}
	return entry.auditTxID, true
}

func (s *EMRService) recordDeniedCooldown(key, txID string) {
	s.deniedMu.Lock()
	defer s.deniedMu.Unlock()
	if s.deniedCooldown == nil {
		s.deniedCooldown = make(map[string]deniedCacheEntry)
	}
	now := time.Now()
	for k, v := range s.deniedCooldown {
		if now.After(v.expiresAt) {
			delete(s.deniedCooldown, k)
		}
	}
	s.deniedCooldown[key] = deniedCacheEntry{
		auditTxID: txID,
		expiresAt: now.Add(deniedCooldownTTL),
	}
}

// CreateRecordInput 医院甲录入病历参数（操作医生由后端 JWT 注入）
type CreateRecordInput struct {
	ID             string `json:"id"`
	PatientID      string `json:"patientId"`
	Department     string `json:"department"`
	DiagnosisTitle string `json:"diagnosisTitle"`
	Content        string `json:"content"`
	DoctorID       string `json:"-"`
	DoctorName     string `json:"-"`
}

// OnChainMedicalRecord 链上脱敏病历元数据结构（列表视图按角色动态补充链下解密摘要）
type OnChainMedicalRecord struct {
	ID                  string   `json:"id"`
	PatientID           string   `json:"patientId"`
	PatientCode         string   `json:"patientCode"`
	PatientMasked       string   `json:"patientMasked"`
	PatientName         string   `json:"patientName"`
	Department          string   `json:"department"`
	DiagnosisTitle      string   `json:"diagnosisTitle"`
	ContentHash         string   `json:"contentHash"`
	SourceHospital      string   `json:"sourceHospital"`
	SourceOrgMSP        string   `json:"sourceOrgMsp"`
	DoctorID            string   `json:"doctorId"`
	DoctorName          string   `json:"doctorName"`
	AuthorizedHospitals []string `json:"authorizedHospitals"`
	HospitalBAuthStatus string   `json:"hospitalBAuthStatus"`
	HospitalBExpiresAt  string   `json:"hospitalBExpiresAt"`
	IntegrityOk         bool     `json:"integrityOk"`
	LastTxID            string   `json:"lastTxId"`
	CreateTime          string   `json:"createTime"`
	UpdateTime          string   `json:"updateTime"`
}

// RecordPageResult 分页列表返回结构
type RecordPageResult struct {
	Records             []OnChainMedicalRecord `json:"records"`
	RecordsCount        int32                  `json:"recordsCount"`
	Bookmark            string                 `json:"bookmark"`
	FetchedRecordsCount int32                  `json:"fetchedRecordsCount"`
}

// ChainAccessCheckResult 链码 CheckAccess / VerifyAndLogAccess 返回结构
type ChainAccessCheckResult struct {
	Allowed    bool                  `json:"allowed"`
	AuthStatus string                `json:"authStatus"`
	ExpiresAt  string                `json:"expiresAt,omitempty"`
	Reason     string                `json:"reason"`
	TxID       string                `json:"txId"`
	Record     *OnChainMedicalRecord `json:"record"`
}

// VerifiedRecordDetail 验权与哈希核验通过后的完整病历详情
type VerifiedRecordDetail struct {
	Verified       bool                  `json:"verified"`
	Record         *OnChainMedicalRecord `json:"record"`
	Content        string                `json:"content"`
	OnChainHash    string                `json:"onChainHash"`
	CalculatedHash string                `json:"calculatedHash"`
	CipherAlgo     string                `json:"cipherAlgo"`
	AccessTxID     string                `json:"accessTxId,omitempty"`
}

func aesKeyBytes() []byte {
	return config.GlobalConfig.Security.AESKeyBytes
}

func generateRandomRecordID() string {
	var b [3]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		return fmt.Sprintf("EMR-%s-%06d", time.Now().Format("20060102"), time.Now().UnixNano()%1000000)
	}
	return fmt.Sprintf("EMR-%s-%s", time.Now().Format("20060102"), strings.ToUpper(hex.EncodeToString(b[:])))
}

// CreateMedicalRecord 医院甲录入病历：先加密写入 SQLite，再将脱敏元数据与载荷哈希上链；若上链失败则回滚 SQLite
func (s *EMRService) CreateMedicalRecord(in CreateRecordInput) (map[string]interface{}, error) {
	in.PatientID = strings.TrimSpace(in.PatientID)
	in.Department = strings.TrimSpace(in.Department)
	in.DiagnosisTitle = strings.TrimSpace(in.DiagnosisTitle)
	in.Content = strings.TrimSpace(in.Content)
	if in.PatientID == "" {
		return nil, fmt.Errorf("请选择就诊患者账号")
	}
	if in.Department == "" || in.DiagnosisTitle == "" || in.Content == "" {
		return nil, fmt.Errorf("就诊科室、诊断摘要与完整病历正文均不能为空")
	}

	patient, err := sqlite.GetUserByUsernameOrCode(in.PatientID)
	if err != nil {
		return nil, err
	}
	if patient.Role != "PATIENT" {
		return nil, fmt.Errorf("目标账号 [%s] 不是患者账号", in.PatientID)
	}
	patientCode := strings.TrimSpace(patient.PatientCode)
	if patientCode == "" {
		return nil, fmt.Errorf("患者账号 [%s] 缺少随机唯一编码", patient.Username)
	}

	if strings.TrimSpace(in.ID) == "" {
		in.ID = generateRandomRecordID()
	}

	payload := RecordPayload{
		PatientName:    patient.RealName,
		DiagnosisTitle: in.DiagnosisTitle,
		Content:        in.Content,
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("序列化病历载荷失败：%w", err)
	}

	// 1. 计算完整病历载荷（含患者真实姓名、诊断摘要与正文）SHA-256 哈希
	contentHash := crypto.SHA256HexBytes(payloadBytes)
	patientMasked := crypto.MaskName(patient.RealName)

	// 2. 使用 AES-256-GCM 认证加密完整载荷
	nonceHex, encryptedHex, err := crypto.EncryptAES256GCM(payloadBytes, aesKeyBytes())
	if err != nil {
		return nil, fmt.Errorf("加密病历载荷失败：%w", err)
	}

	// 3. 先写链下 SQLite（使用随机患者编码，支持上链失败时回滚删除）
	if err := sqlite.SaveEncryptedRecord(in.ID, patientCode, nonceHex, encryptedHex); err != nil {
		return nil, err
	}

	// 4. 医院甲（Org1MSP）将脱敏病历索引（不含登录用户名）与载荷 SHA-256 哈希写入 Fabric 区块链
	contract := fabric.GetContract(ORG_HOSPITAL_A)
	_, err = contract.SubmitTransaction(
		"CreateMedicalRecord",
		in.ID,
		patientCode,
		patientMasked,
		in.Department,
		contentHash,
		in.DoctorID,
		in.DoctorName,
	)
	if err != nil {
		_ = sqlite.DeleteEncryptedRecord(in.ID)
		return nil, fmt.Errorf("病历哈希上链失败：%s", fabric.ExtractErrorMessage(err))
	}

	return map[string]interface{}{
		"id":          in.ID,
		"patientCode": patientCode,
		"contentHash": contentHash,
		"cipherAlgo":  "AES-256-GCM",
	}, nil
}

// QueryRecordList 分页查询链上病历列表，并按角色控制链下敏感摘要可见性
func (s *EMRService) QueryRecordList(orgKey, role string, pageSize int32, bookmark, patientID, authFilter string) (*RecordPageResult, error) {
	contract := fabric.GetContract(orgKey)
	result, err := contract.EvaluateTransaction(
		"QueryMedicalRecordList",
		strconv.Itoa(int(pageSize)),
		bookmark,
		patientID,
		authFilter,
	)
	if err != nil {
		return nil, fmt.Errorf("查询链上病历列表失败：%s", fabric.ExtractErrorMessage(err))
	}

	var page RecordPageResult
	if err := json.Unmarshal(result, &page); err != nil {
		return nil, fmt.Errorf("解析链上病历列表失败：%v", err)
	}
	if page.Records == nil {
		page.Records = make([]OnChainMedicalRecord, 0)
	}

	for i := range page.Records {
		rec := &page.Records[i]
		rec.PatientCode = rec.PatientID
		if rec.AuthorizedHospitals == nil {
			rec.AuthorizedHospitals = []string{}
		}
		// 医院乙在未显式调阅验权前绝不解密患者姓名与诊断摘要，防止链上/列表隐私泄露
		if role == "HOSPITAL_B" {
			rec.PatientName = rec.PatientMasked
			rec.DiagnosisTitle = "须患者授权后调阅解密"
			rec.IntegrityOk = true
			continue
		}

		// 医院甲（建档方）与患者本人可解密展示摘要，并标记链下完整性状态
		integrityMsg := "链下完整性异常，请点右侧“查看本院病历原文”"
		if role == "PATIENT" {
			integrityMsg = "链下完整性异常，请点右侧“查看病历”"
		}
		stored, err := sqlite.GetEncryptedRecord(rec.ID)
		if err != nil || stored == nil {
			rec.PatientName = rec.PatientMasked
			rec.DiagnosisTitle = integrityMsg
			rec.IntegrityOk = false
			continue
		}
		plainBytes, corrupted, decErr := crypto.DecryptAES256GCM(stored.IVHex, stored.EncryptedContent, aesKeyBytes())
		if decErr != nil || corrupted || !strings.EqualFold(crypto.SHA256HexBytes(plainBytes), rec.ContentHash) {
			rec.PatientName = rec.PatientMasked
			rec.DiagnosisTitle = integrityMsg
			rec.IntegrityOk = false
			continue
		}
		var payload RecordPayload
		if err := json.Unmarshal(plainBytes, &payload); err != nil {
			rec.PatientName = rec.PatientMasked
			rec.DiagnosisTitle = integrityMsg
			rec.IntegrityOk = false
			continue
		}
		rec.PatientName = payload.PatientName
		rec.DiagnosisTitle = payload.DiagnosisTitle
		rec.IntegrityOk = true
	}

	return &page, nil
}

// decryptAndVerifyPayload 解密 SQLite 载荷并核验 GCM 认证标签与链上 SHA-256 存证哈希
func (s *EMRService) decryptAndVerifyPayload(
	reportOrgKey string,
	onChain *OnChainMedicalRecord,
	operatorID, operatorName string,
) (*RecordPayload, string, string, error) {
	stored, err := sqlite.GetEncryptedRecord(onChain.ID)
	if err != nil {
		return nil, "", "", err
	}

	var plainBytes []byte
	var corrupted bool
	var actualHash string
	var reason string
	cipherAlgo := "AES-256-GCM"

	if stored == nil {
		corrupted = true
		actualHash = crypto.SHA256Hex("[MISSING_RECORD]:" + onChain.ID)
		reason = "严重安全告警：链下 SQLite 加密病历记录缺失，数据完整性遭到破坏！"
	} else {
		cipherAlgo = stored.CipherAlgo
		plainBytes, corrupted, err = crypto.DecryptAES256GCM(stored.IVHex, stored.EncryptedContent, aesKeyBytes())
		if err != nil {
			return nil, "", "", err
		}
		if corrupted {
			actualHash = crypto.SHA256Hex("[CORRUPTED_CIPHERTEXT]:" + stored.IVHex + ":" + stored.EncryptedContent)
			reason = "严重安全告警：AES-256-GCM 认证解密失败，无法还原原文，已对损坏密文计算留证摘要！"
		} else {
			actualHash = crypto.SHA256HexBytes(plainBytes)
			if !strings.EqualFold(actualHash, onChain.ContentHash) {
				reason = "严重安全告警：链下 SQLite 病历解密重算 SHA-256 哈希与区块链存证哈希不一致，数据已被篡改！"
			}
		}
	}

	if corrupted || !strings.EqualFold(actualHash, onChain.ContentHash) {
		contract := fabric.GetContract(reportOrgKey)
		auditTxID := ""
		alertDeduplicated := false
		alertPersistError := ""

		// 先只读查询链上是否已为同一病历和异常哈希留存告警，防止重复点击反复写区块
		if existingBytes, qErr := contract.EvaluateTransaction("QueryTamperAlert", onChain.ID, actualHash); qErr == nil {
			if existingTx := strings.TrimSpace(string(existingBytes)); existingTx != "" {
				auditTxID = existingTx
				alertDeduplicated = true
			}
		}

		if auditTxID == "" {
			txBytes, alertErr := contract.SubmitTransaction(
				"ReportTamperAlert",
				onChain.ID,
				operatorID,
				operatorName,
				onChain.ContentHash,
				actualHash,
				strconv.FormatBool(corrupted),
			)
			if alertErr != nil {
				alertPersistError = fabric.ExtractErrorMessage(alertErr)
				log.Printf("[WARN] 篡改告警上链失败 record=%s err=%s", onChain.ID, alertPersistError)
			} else {
				auditTxID = strings.TrimSpace(string(txBytes))
			}
		}

		return nil, "", "", &DataTamperedError{
			RecordID:          onChain.ID,
			PatientName:       onChain.PatientMasked,
			DiagnosisTitle:    "已阻断展示（链下数据完整性校验失败）",
			SourceHospital:    onChain.SourceHospital,
			ExpectedHash:      onChain.ContentHash,
			ActualHash:        actualHash,
			CorruptedRaw:      corrupted,
			AuditTxID:         auditTxID,
			AlertDeduplicated: alertDeduplicated,
			AlertPersistError: alertPersistError,
			Reason:            reason,
		}
	}

	var payload RecordPayload
	if err := json.Unmarshal(plainBytes, &payload); err != nil {
		return nil, "", "", fmt.Errorf("解析链下病历载荷失败：%w", err)
	}
	return &payload, actualHash, cipherAlgo, nil
}

// ViewOwnRecord 医院甲或患者本人查看病历详情（强制校验患者归属，并执行链下解密与链上哈希比对）
func (s *EMRService) ViewOwnRecord(orgKey, recordID, patientIDFilter, operatorID, operatorName string) (*VerifiedRecordDetail, error) {
	contract := fabric.GetContract(orgKey)
	resBytes, err := contract.EvaluateTransaction("QueryMedicalRecord", recordID)
	if err != nil {
		return nil, fmt.Errorf("查询链上病历失败：%s", fabric.ExtractErrorMessage(err))
	}

	var onChain OnChainMedicalRecord
	if err := json.Unmarshal(resBytes, &onChain); err != nil {
		return nil, fmt.Errorf("解析链上病历失败：%v", err)
	}

	if orgKey == ORG_PATIENT {
		if strings.TrimSpace(patientIDFilter) == "" || onChain.PatientID != patientIDFilter {
			return nil, &AccessDeniedError{
				RecordID:   recordID,
				AuthStatus: "FORBIDDEN",
				Reason:     "权限拒绝：患者只能查看本人名下的电子病历",
			}
		}
	}

	auditOperatorName := operatorName
	if orgKey == ORG_PATIENT {
		auditOperatorName = crypto.MaskName(operatorName)
	}
	payload, actualHash, cipherAlgo, err := s.decryptAndVerifyPayload(orgKey, &onChain, operatorID, auditOperatorName)
	if err != nil {
		return nil, err
	}

	onChain.PatientCode = onChain.PatientID
	onChain.PatientName = payload.PatientName
	onChain.DiagnosisTitle = payload.DiagnosisTitle
	onChain.IntegrityOk = true

	return &VerifiedRecordDetail{
		Verified:       true,
		Record:         &onChain,
		Content:        payload.Content,
		OnChainHash:    onChain.ContentHash,
		CalculatedHash: actualHash,
		CipherAlgo:     cipherAlgo,
	}, nil
}

// GrantHospitalBAccess 患者向医院乙授予限时病历访问权限（Org2MSP 上链交易）
func (s *EMRService) GrantHospitalBAccess(recordID, patientID, patientName string, durationMinutes int64) error {
	if durationMinutes <= 0 {
		durationMinutes = 1440
	}
	contract := fabric.GetContract(ORG_PATIENT)
	_, err := contract.SubmitTransaction(
		"GrantAccess",
		recordID,
		patientID,
		crypto.MaskName(patientName),
		TARGET_HOSPITAL_B_MSP,
		strconv.FormatInt(durationMinutes, 10),
	)
	if err != nil {
		return fmt.Errorf("患者授权上链失败：%s", fabric.ExtractErrorMessage(err))
	}
	return nil
}

// RevokeHospitalBAccess 患者撤销医院乙对指定病历的访问权限（Org2MSP 上链交易）
func (s *EMRService) RevokeHospitalBAccess(recordID, patientID, patientName string) error {
	contract := fabric.GetContract(ORG_PATIENT)
	_, err := contract.SubmitTransaction(
		"RevokeAccess",
		recordID,
		patientID,
		crypto.MaskName(patientName),
		TARGET_HOSPITAL_B_MSP,
	)
	if err != nil {
		return fmt.Errorf("撤销授权上链失败：%s", fabric.ExtractErrorMessage(err))
	}
	return nil
}

// AccessRecordFromHospitalB 医院乙跨院调阅病历（三步原子流程，防审计矛盾与并发撤权 TOCTOU）：
// 第1步：EvaluateTransaction("CheckAccess") 只读预检授权；若无效则 SubmitTransaction("VerifyAndLogAccess") 记 ACCESS_DENIED 并拦截；
// 第2步：从 SQLite 解密并核验 AES-256-GCM 认证标签与链上 SHA-256；若篡改则 SubmitTransaction("ReportTamperAlert") 并拦截，绝不误记 ACCESS_VIEW；
// 第3步：SubmitTransaction("VerifyAndLogAccess") 原子复核授权并写入 ACCESS_VIEW 审计日志，通过后返回完整解密正文。
func (s *EMRService) AccessRecordFromHospitalB(recordID, doctorID, doctorName string) (*VerifiedRecordDetail, error) {
	contract := fabric.GetContract(ORG_HOSPITAL_B)

	// Step 1: 只读预检链上授权（未授权 / 已撤权 / 已过期）
	preBytes, err := contract.EvaluateTransaction("CheckAccess", recordID)
	if err != nil {
		return nil, fmt.Errorf("链上授权预检失败：%s", fabric.ExtractErrorMessage(err))
	}
	var preRes ChainAccessCheckResult
	if err := json.Unmarshal(preBytes, &preRes); err != nil {
		return nil, fmt.Errorf("解析链上授权预检结果失败：%v", err)
	}

	if !preRes.Allowed || preRes.Record == nil {
		cooldownKey := doctorID + "|" + recordID + "|" + preRes.AuthStatus
		if cachedTxID, hit := s.lookupDeniedCooldown(cooldownKey); hit {
			return nil, &AccessDeniedError{
				RecordID:     recordID,
				AuthStatus:   preRes.AuthStatus,
				ExpiresAt:    preRes.ExpiresAt,
				Reason:       preRes.Reason,
				AuditTxID:    cachedTxID,
				Deduplicated: true,
			}
		}

		// 调用专用 LogDeniedAccess：若提交瞬间仍无权限则落账 ACCESS_DENIED；
		// 若并发窗口内患者刚好授权（Allowed=true），链码不写误记日志，后端无缝转入第 2 步解密核验
		denyBytes, subErr := contract.SubmitTransaction("LogDeniedAccess", recordID, doctorID, doctorName)
		auditTxID := preRes.TxID
		if subErr == nil {
			var denyRes ChainAccessCheckResult
			if json.Unmarshal(denyBytes, &denyRes) == nil {
				if denyRes.Allowed && denyRes.Record != nil {
					preRes = denyRes
				} else {
					if denyRes.TxID != "" {
						auditTxID = denyRes.TxID
					}
					s.recordDeniedCooldown(cooldownKey, auditTxID)
					return nil, &AccessDeniedError{
						RecordID:   recordID,
						AuthStatus: denyRes.AuthStatus,
						ExpiresAt:  denyRes.ExpiresAt,
						Reason:     denyRes.Reason,
						AuditTxID:  auditTxID,
					}
				}
			}
		}
		if !preRes.Allowed || preRes.Record == nil {
			s.recordDeniedCooldown(cooldownKey, auditTxID)
			return nil, &AccessDeniedError{
				RecordID:   recordID,
				AuthStatus: preRes.AuthStatus,
				ExpiresAt:  preRes.ExpiresAt,
				Reason:     preRes.Reason,
				AuditTxID:  auditTxID,
			}
		}
	}

	// Step 2: 链下解密并校验 GCM 认证标签与 SHA-256 哈希
	payload, actualHash, cipherAlgo, err := s.decryptAndVerifyPayload(ORG_HOSPITAL_B, preRes.Record, doctorID, doctorName)
	if err != nil {
		return nil, err
	}

	// Step 3: 链上原子复核授权并记录 ACCESS_VIEW 审计日志（防解密窗口内并发撤权/过期）
	commitBytes, err := contract.SubmitTransaction("VerifyAndLogAccess", recordID, doctorID, doctorName)
	if err != nil {
		return nil, fmt.Errorf("链上调阅审计记账失败：%s", fabric.ExtractErrorMessage(err))
	}
	var commitRes ChainAccessCheckResult
	if err := json.Unmarshal(commitBytes, &commitRes); err != nil {
		return nil, fmt.Errorf("解析链上调阅审计结果失败：%v", err)
	}
	if !commitRes.Allowed || commitRes.Record == nil {
		return nil, &AccessDeniedError{
			RecordID:   recordID,
			AuthStatus: commitRes.AuthStatus,
			ExpiresAt:  commitRes.ExpiresAt,
			Reason:     commitRes.Reason,
			AuditTxID:  commitRes.TxID,
		}
	}

	commitRes.Record.PatientCode = commitRes.Record.PatientID
	commitRes.Record.PatientName = payload.PatientName
	commitRes.Record.DiagnosisTitle = payload.DiagnosisTitle
	commitRes.Record.IntegrityOk = true

	return &VerifiedRecordDetail{
		Verified:       true,
		Record:         commitRes.Record,
		Content:        payload.Content,
		OnChainHash:    commitRes.Record.ContentHash,
		CalculatedHash: actualHash,
		CipherAlgo:     cipherAlgo,
		AccessTxID:     commitRes.TxID,
	}, nil
}

// QueryAuditLogs 按调用角色所属组织查询链上操作审计日志（患者角色强制按患者随机编码过滤）
func (s *EMRService) QueryAuditLogs(orgKey, recordID, actionFilter, patientIDFilter string) ([]map[string]interface{}, error) {
	if orgKey == "" {
		orgKey = ORG_HOSPITAL_A
	}
	contract := fabric.GetContract(orgKey)
	resBytes, err := contract.EvaluateTransaction("QueryAuditLogs", recordID, actionFilter, patientIDFilter)
	if err != nil {
		return nil, fmt.Errorf("查询链上审计日志失败：%s", fabric.ExtractErrorMessage(err))
	}

	logs := make([]map[string]interface{}, 0)
	if len(resBytes) == 0 {
		return logs, nil
	}
	if err := json.Unmarshal(resBytes, &logs); err != nil {
		return nil, fmt.Errorf("解析审计日志失败：%v", err)
	}
	return logs, nil
}

// QueryBlockList 分页查询指定组织视角的区块浏览器列表
func (s *EMRService) QueryBlockList(orgKey string, pageSize, pageNum int) (*fabric.BlockQueryResult, error) {
	if orgKey == "" {
		orgKey = ORG_HOSPITAL_A
	}
	result, err := fabric.GetBlockListener().GetBlocksByOrg(orgKey, pageSize, pageNum)
	if err != nil {
		return nil, fmt.Errorf("查询区块列表失败：%v", err)
	}
	return result, nil
}

// AsAccessDenied 提取越权拦截错误
func AsAccessDenied(err error) (*AccessDeniedError, bool) {
	var target *AccessDeniedError
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

// AsDataTampered 提取数据篡改错误
func AsDataTampered(err error) (*DataTamperedError, bool) {
	var target *DataTamperedError
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}
