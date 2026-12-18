package service

import (
	"application/config"
	"application/pkg/crypto"
	"application/pkg/fabric"
	"application/pkg/sqlite"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	ORG_HOSPITAL_A = "org1" // 医院甲 -> Org1MSP
	ORG_PATIENT    = "org2" // 患者端 -> Org2MSP
	ORG_HOSPITAL_B = "org3" // 医院乙 -> Org3MSP

	TARGET_HOSPITAL_B_MSP = "Org3MSP"
)

// AccessDeniedError 链上授权核验未通过错误
type AccessDeniedError struct {
	RecordID   string `json:"recordId"`
	AuthStatus string `json:"authStatus"`
	Reason     string `json:"reason"`
	AuditTxID  string `json:"auditTxId"`
}

func (e *AccessDeniedError) Error() string {
	return e.Reason
}

// DataTamperedError 链下 SQLite 数据被篡改错误（哈希比对不一致）
type DataTamperedError struct {
	RecordID       string `json:"recordId"`
	PatientName    string `json:"patientName"`
	DiagnosisTitle string `json:"diagnosisTitle"`
	SourceHospital string `json:"sourceHospital"`
	ExpectedHash   string `json:"expectedHash"` // 链上不可篡改存证 SHA-256
	ActualHash     string `json:"actualHash"`   // 链下 SQLite 解密重算 SHA-256
	CorruptedRaw   bool   `json:"corruptedRaw"` // 密文格式本身是否被破坏
	Reason         string `json:"reason"`
}

func (e *DataTamperedError) Error() string {
	return e.Reason
}

// EMRService 电子病历核心业务服务
type EMRService struct{}

// CreateRecordInput 医院甲录入病历参数
type CreateRecordInput struct {
	ID             string `json:"id"`
	PatientID      string `json:"patientId"`
	PatientName    string `json:"patientName"`
	Department     string `json:"department"`
	DiagnosisTitle string `json:"diagnosisTitle"`
	Content        string `json:"content"` // 完整病历正文原文（计算哈希上链，AES加密入SQLite）
	DoctorID       string `json:"doctorId"`
	DoctorName     string `json:"doctorName"`
}

// OnChainMedicalRecord 链上病历元数据结构
type OnChainMedicalRecord struct {
	ID                  string   `json:"id"`
	PatientID           string   `json:"patientId"`
	PatientName         string   `json:"patientName"`
	Department          string   `json:"department"`
	DiagnosisTitle      string   `json:"diagnosisTitle"`
	ContentHash         string   `json:"contentHash"`
	SourceHospital      string   `json:"sourceHospital"`
	SourceOrgMSP        string   `json:"sourceOrgMsp"`
	DoctorID            string   `json:"doctorId"`
	DoctorName          string   `json:"doctorName"`
	AuthorizedHospitals []string `json:"authorizedHospitals"`
	LastTxID            string   `json:"lastTxId"`
	CreateTime          string   `json:"createTime"`
	UpdateTime          string   `json:"updateTime"`
}

// ChainAccessCheckResult 链码 VerifyAndLogAccess 返回结构
type ChainAccessCheckResult struct {
	Allowed    bool                  `json:"allowed"`
	AuthStatus string                `json:"authStatus"`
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
	return []byte(config.GlobalConfig.Security.AESKey)
}

// CreateMedicalRecord 医院甲录入病历：计算原文 SHA-256 哈希写入链上，并将 AES-256-CTR 加密正文写入 SQLite
func (s *EMRService) CreateMedicalRecord(in CreateRecordInput) (map[string]interface{}, error) {
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" {
		return nil, fmt.Errorf("完整病历正文不能为空")
	}
	if strings.TrimSpace(in.PatientID) == "" {
		return nil, fmt.Errorf("请选择或输入患者账号")
	}
	if strings.TrimSpace(in.PatientName) == "" {
		u, err := sqlite.GetUserByUsername(in.PatientID)
		if err != nil {
			return nil, err
		}
		in.PatientName = u.RealName
	}
	if strings.TrimSpace(in.ID) == "" {
		in.ID = fmt.Sprintf("EMR-%s-%04d", time.Now().Format("20060102"), time.Now().UnixNano()%10000)
	}
	if strings.TrimSpace(in.DoctorID) == "" {
		in.DoctorID = "doc_chen"
	}
	if strings.TrimSpace(in.DoctorName) == "" {
		in.DoctorName = "陈建国 主任医师"
	}

	// 1. 计算完整病历原文 SHA-256 哈希
	contentHash := crypto.SHA256Hex(in.Content)

	// 2. 使用 AES-256-CTR 加密完整病历正文
	ivHex, encryptedHex, err := crypto.EncryptAES256CTR(in.Content, aesKeyBytes())
	if err != nil {
		return nil, fmt.Errorf("加密病历正文失败：%w", err)
	}

	// 3. 医院甲（Org1）将病历元数据与原文哈希写入 Fabric 区块链
	contract := fabric.GetContract(ORG_HOSPITAL_A)
	_, err = contract.SubmitTransaction(
		"CreateMedicalRecord",
		in.ID,
		in.PatientID,
		in.PatientName,
		in.Department,
		in.DiagnosisTitle,
		contentHash,
		in.DoctorID,
		in.DoctorName,
	)
	if err != nil {
		return nil, fmt.Errorf("病历哈希上链失败：%s", fabric.ExtractErrorMessage(err))
	}

	// 4. 将加密后的完整病历正文存入本地 SQLite
	if err := sqlite.SaveEncryptedRecord(in.ID, in.PatientID, in.PatientName, ivHex, encryptedHex); err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"id":          in.ID,
		"contentHash": contentHash,
		"cipherAlgo":  "AES-256-CTR",
	}, nil
}

// QueryRecordList 查询链上病历元数据列表
func (s *EMRService) QueryRecordList(orgKey string, pageSize int32, bookmark, patientID, authFilter string) (map[string]interface{}, error) {
	contract := fabric.GetContract(orgKey)
	result, err := contract.EvaluateTransaction(
		"QueryMedicalRecordList",
		fmt.Sprintf("%d", pageSize),
		bookmark,
		patientID,
		authFilter,
	)
	if err != nil {
		return nil, fmt.Errorf("查询链上病历列表失败：%s", fabric.ExtractErrorMessage(err))
	}

	var queryResult map[string]interface{}
	if err := json.Unmarshal(result, &queryResult); err != nil {
		return nil, fmt.Errorf("解析链上病历列表失败：%v", err)
	}
	return queryResult, nil
}

// decryptAndVerifyIntegrity 解密 SQLite 病历正文并重算 SHA-256 与链上哈希比对
func (s *EMRService) decryptAndVerifyIntegrity(
	reportOrgKey string,
	onChain *OnChainMedicalRecord,
	operatorID, operatorName string,
) (*VerifiedRecordDetail, error) {
	stored, err := sqlite.GetEncryptedRecord(onChain.ID)
	if err != nil {
		return nil, err
	}

	var decrypted string
	var corrupted bool
	var actualHash string
	cipherAlgo := "AES-256-CTR"

	if stored == nil {
		// SQLite 记录被外部直接删除，也属于链下数据完整性被破坏
		corrupted = true
		actualHash = "0000000000000000000000000000000000000000000000000000000000000000 (SQLite记录缺失)"
	} else {
		cipherAlgo = stored.CipherAlgo
		decrypted, corrupted, err = crypto.DecryptAES256CTR(stored.IVHex, stored.EncryptedContent, aesKeyBytes())
		if err != nil {
			return nil, err
		}
		actualHash = crypto.SHA256Hex(decrypted)
	}

	// 核心完整性校验：比对链下解密重算哈希与链上不可篡改存证哈希
	if !strings.EqualFold(actualHash, onChain.ContentHash) {
		// 将篡改告警事件上链存证至审计日志
		contract := fabric.GetContract(reportOrgKey)
		_, _ = contract.SubmitTransaction(
			"ReportTamperAlert",
			onChain.ID,
			operatorID,
			operatorName,
			onChain.ContentHash,
			actualHash,
		)

		return nil, &DataTamperedError{
			RecordID:       onChain.ID,
			PatientName:    onChain.PatientName,
			DiagnosisTitle: onChain.DiagnosisTitle,
			SourceHospital: onChain.SourceHospital,
			ExpectedHash:   onChain.ContentHash,
			ActualHash:     actualHash,
			CorruptedRaw:   corrupted,
			Reason:         "严重安全告警：链下 SQLite 病历解密重算哈希与区块链存证哈希不一致，数据已被篡改！",
		}
	}

	return &VerifiedRecordDetail{
		Verified:       true,
		Record:         onChain,
		Content:        decrypted,
		OnChainHash:    onChain.ContentHash,
		CalculatedHash: actualHash,
		CipherAlgo:     cipherAlgo,
	}, nil
}

// ViewOwnRecord 医院甲或患者本人查看病历详情（同样执行链下解密与链上哈希一致性校验）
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

	if patientIDFilter != "" && onChain.PatientID != patientIDFilter {
		return nil, &AccessDeniedError{
			RecordID:   recordID,
			AuthStatus: "FORBIDDEN",
			Reason:     "权限拒绝：患者只能查看本人名下的电子病历",
		}
	}

	if operatorID == "" {
		operatorID = onChain.DoctorID
	}
	if operatorName == "" {
		operatorName = onChain.DoctorName
	}

	return s.decryptAndVerifyIntegrity(orgKey, &onChain, operatorID, operatorName)
}

// GrantHospitalBAccess 患者向医院乙授予指定病历的访问权限（Org2MSP 上链交易）
func (s *EMRService) GrantHospitalBAccess(recordID, patientID, patientName string) error {
	contract := fabric.GetContract(ORG_PATIENT)
	_, err := contract.SubmitTransaction("GrantAccess", recordID, patientID, patientName, TARGET_HOSPITAL_B_MSP)
	if err != nil {
		return fmt.Errorf("患者授权上链失败：%s", fabric.ExtractErrorMessage(err))
	}
	return nil
}

// RevokeHospitalBAccess 患者撤销医院乙对指定病历的访问权限（Org2MSP 上链交易）
func (s *EMRService) RevokeHospitalBAccess(recordID, patientID, patientName string) error {
	contract := fabric.GetContract(ORG_PATIENT)
	_, err := contract.SubmitTransaction("RevokeAccess", recordID, patientID, patientName, TARGET_HOSPITAL_B_MSP)
	if err != nil {
		return fmt.Errorf("撤销授权上链失败：%s", fabric.ExtractErrorMessage(err))
	}
	return nil
}

// AccessRecordFromHospitalB 医院乙跨院调阅病历：
// 第1步：调用 Org3MSP 链码交易核验是否存在有效授权并记录链上审计日志；
// 第2步：若未授权或已撤权，立即拦截返回 AccessDeniedError；
// 第3步：若授权有效，从 SQLite 读取密文解密，重算 SHA-256 与链上哈希比对；不一致则返回 DataTamperedError。
func (s *EMRService) AccessRecordFromHospitalB(recordID, doctorID, doctorName string) (*VerifiedRecordDetail, error) {
	if strings.TrimSpace(doctorID) == "" {
		doctorID = "doc_zhao"
	}
	if strings.TrimSpace(doctorName) == "" {
		doctorName = "赵明远 主任医师"
	}

	contract := fabric.GetContract(ORG_HOSPITAL_B)
	resBytes, err := contract.SubmitTransaction("VerifyAndLogAccess", recordID, doctorID, doctorName)
	if err != nil {
		return nil, fmt.Errorf("链上授权核验调用失败：%s", fabric.ExtractErrorMessage(err))
	}

	var checkRes ChainAccessCheckResult
	if err := json.Unmarshal(resBytes, &checkRes); err != nil {
		return nil, fmt.Errorf("解析链上授权核验结果失败：%v", err)
	}

	if !checkRes.Allowed || checkRes.Record == nil {
		return nil, &AccessDeniedError{
			RecordID:   recordID,
			AuthStatus: checkRes.AuthStatus,
			Reason:     checkRes.Reason,
			AuditTxID:  checkRes.TxID,
		}
	}

	detail, err := s.decryptAndVerifyIntegrity(ORG_HOSPITAL_B, checkRes.Record, doctorID, doctorName)
	if err != nil {
		return nil, err
	}
	detail.AccessTxID = checkRes.TxID
	return detail, nil
}

// QueryAuditLogs 查询链上全流程操作审计日志
func (s *EMRService) QueryAuditLogs(recordID, actionFilter string) ([]map[string]interface{}, error) {
	contract := fabric.GetContract(ORG_HOSPITAL_A)
	resBytes, err := contract.EvaluateTransaction("QueryAuditLogs", recordID, actionFilter)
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
