package main

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hyperledger/fabric-chaincode-go/v2/pkg/cid"
	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// SmartContract 基于 Hyperledger Fabric 的跨医院电子病历授权共享智能合约
type SmartContract struct {
	contractapi.Contract
}

// 复合键对象类型常量
const (
	DOC_MEDICAL_RECORD = "EMR_RECORD"       // 病历链上脱敏元数据与存证哈希
	DOC_AUTHORIZATION  = "EMR_AUTH"         // 患者跨院授权关系
	DOC_AUDIT_LOG      = "EMR_AUDIT"        // 链上全流程操作审计日志
	DOC_TAMPER_DEDUP   = "EMR_TAMPER_DEDUP" // 篡改告警链上去重索引
)

// 三个联盟链组织 MSP ID 映射
const (
	HOSPITAL_A_MSPID = "Org1MSP" // 医院甲（病历录入与存证方）
	PATIENT_MSPID    = "Org2MSP" // 患者端（数据主权方：定时授权与撤销授权）
	HOSPITAL_B_MSPID = "Org3MSP" // 医院乙（跨院病历调阅申请方）
)

// 授权状态常量
const (
	AUTH_NONE    = "NONE"    // 未授权
	AUTH_GRANTED = "GRANTED" // 已授权且在有效期内
	AUTH_REVOKED = "REVOKED" // 已撤销
	AUTH_EXPIRED = "EXPIRED" // 已过期
)

// 审计日志操作类型常量
const (
	ACTION_REGISTER_RECORD = "REGISTER_RECORD" // 医院甲登记病历
	ACTION_GRANT_ACCESS    = "GRANT_ACCESS"    // 患者授予权限
	ACTION_REVOKE_ACCESS   = "REVOKE_ACCESS"   // 患者撤销权限
	ACTION_ACCESS_VIEW     = "ACCESS_VIEW"     // 医院乙获权查看
	ACTION_ACCESS_DENIED   = "ACCESS_DENIED"   // 越权/撤权/过期访问拦截
	ACTION_TAMPER_DETECTED = "TAMPER_DETECTED" // 链下数据篡改告警
)

// 审计结果状态常量
const (
	RESULT_SUCCESS = "SUCCESS"
	RESULT_DENIED  = "DENIED"
	RESULT_ALERT   = "ALERT"
)

// 授权时长边界（1 分钟至 30 天）
const (
	MIN_GRANT_MINUTES = 1
	MAX_GRANT_MINUTES = 43200
)

// MedicalRecord 链上脱敏病历元数据（患者真实姓名、诊断摘要与完整正文均经 AES-256-GCM 加密存于链下 SQLite）
type MedicalRecord struct {
	ID                  string   `json:"id"`                  // 病历唯一ID
	PatientID           string   `json:"patientId"`           // 患者伪匿名账号ID
	PatientMasked       string   `json:"patientMasked"`       // 患者脱敏姓名（如 张*）
	Department          string   `json:"department"`          // 就诊科室大类
	ContentHash         string   `json:"contentHash"`         // 完整病历载荷 SHA-256 哈希（64位小写十六进制）
	SourceHospital      string   `json:"sourceHospital"`      // 来源医院名称
	SourceOrgMSP        string   `json:"sourceOrgMsp"`        // 来源医院 MSP ID
	DoctorID            string   `json:"doctorId"`            // 录入医生账号
	DoctorName          string   `json:"doctorName"`          // 录入医生姓名
	AuthorizedHospitals []string `json:"authorizedHospitals"` // 当前已获有效授权的医院 MSP 列表
	HospitalBAuthStatus string   `json:"hospitalBAuthStatus"` // 对医院乙授权状态（NONE/GRANTED/REVOKED/EXPIRED）
	HospitalBExpiresAt  string   `json:"hospitalBExpiresAt"`  // 对医院乙授权到期时间 (RFC3339 UTC)
	LastTxID            string   `json:"lastTxId"`            // 最近一次链上交易ID
	CreateTime          string   `json:"createTime"`          // 创建时间 (RFC3339 UTC)
	UpdateTime          string   `json:"updateTime"`          // 更新时间 (RFC3339 UTC)
}

// Authorization 跨院病历授权状态
type Authorization struct {
	RecordID   string `json:"recordId"`   // 病历ID
	PatientID  string `json:"patientId"`  // 患者账号ID
	TargetOrg  string `json:"targetOrg"`  // 目标医院 MSP ID（Org3MSP）
	TargetName string `json:"targetName"` // 目标医院名称（医院乙）
	Status     string `json:"status"`     // GRANTED / REVOKED / EXPIRED / NONE
	GrantTime  string `json:"grantTime"`  // 最近授权时间
	ExpiresAt  string `json:"expiresAt"`  // 授权到期时间 (RFC3339 UTC)
	RevokeTime string `json:"revokeTime"` // 最近撤权时间
	UpdateTime string `json:"updateTime"` // 状态更新时间
	LastTxID   string `json:"lastTxId"`   // 交易ID
}

// AuditLog 链上操作审计日志
type AuditLog struct {
	LogID        string `json:"logId"`        // 日志唯一ID
	TxID         string `json:"txId"`         // 区块链交易哈希ID
	RecordID     string `json:"recordId"`     // 关联病历ID
	PatientID    string `json:"patientId"`    // 所属患者脱敏随机编码（用于患者维度审计隔离）
	Action       string `json:"action"`       // 操作类型
	OperatorOrg  string `json:"operatorOrg"`  // 操作组织 MSP ID
	OperatorRole string `json:"operatorRole"` // 操作组织角色名称
	OperatorID   string `json:"operatorId"`   // 操作人标识
	OperatorName string `json:"operatorName"` // 操作人脱敏/机构姓名
	Result       string `json:"result"`       // SUCCESS / DENIED / ALERT
	Detail       string `json:"detail"`       // 审计详情说明（不含明文病历与诊断）
	Timestamp    string `json:"timestamp"`    // 确定性交易时间 (RFC3339 UTC)
	SortNano     int64  `json:"sortNano"`     // 排序纳秒时间戳
}

// AccessCheckResult 跨院调阅链上验权返回结构
type AccessCheckResult struct {
	Allowed    bool           `json:"allowed"`             // 是否允许调阅
	AuthStatus string         `json:"authStatus"`          // GRANTED / REVOKED / EXPIRED / NONE
	ExpiresAt  string         `json:"expiresAt"`           // 有效或已过期的到期时间
	Reason     string         `json:"reason"`              // 通过或拦截原因
	TxID       string         `json:"txId"`                // 本次交易ID
	Record     *MedicalRecord `json:"record"`              // 验权通过时返回链上脱敏元数据与存证哈希
}

// QueryResult 通用分页列表查询结果
type QueryResult struct {
	Records             []interface{} `json:"records"`
	RecordsCount        int32         `json:"recordsCount"`
	Bookmark            string        `json:"bookmark"`
	FetchedRecordsCount int32         `json:"fetchedRecordsCount"`
}

func isValidHexSHA256(s string) bool {
	trimmed := strings.TrimSpace(s)
	if len(trimmed) != 64 {
		return false
	}
	_, err := hex.DecodeString(trimmed)
	return err == nil
}

func isValidOrgMSP(mspID string) bool {
	return mspID == HOSPITAL_A_MSPID || mspID == PATIENT_MSPID || mspID == HOSPITAL_B_MSPID
}

// 获取客户端身份 MSP ID
func (s *SmartContract) getClientIdentityMSPID(ctx contractapi.TransactionContextInterface) (string, error) {
	clientID, err := cid.New(ctx.GetStub())
	if err != nil {
		return "", fmt.Errorf("获取客户端身份信息失败：%v", err)
	}
	return clientID.GetMSPID()
}

// 将 MSPID 转换为中文角色名称
func orgRoleName(mspID string) string {
	switch mspID {
	case HOSPITAL_A_MSPID:
		return "医院甲"
	case PATIENT_MSPID:
		return "患者端"
	case HOSPITAL_B_MSPID:
		return "医院乙"
	default:
		return mspID
	}
}

// 获取确定性的提案交易时间戳（保证多组织背书节点读写集完全一致）
func (s *SmartContract) getDeterministicTxTime(ctx contractapi.TransactionContextInterface) (time.Time, string, int64, error) {
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return time.Time{}, "", 0, fmt.Errorf("获取交易时间戳失败：%v", err)
	}
	t := time.Unix(ts.Seconds, int64(ts.Nanos)).UTC()
	return t, t.Format(time.RFC3339), t.UnixNano(), nil
}

// 动态计算授权是否已到期（仅用于查询视图呈现，不写入状态）
func applyLiveAuthStatus(rec *MedicalRecord, now time.Time) {
	if rec.AuthorizedHospitals == nil {
		rec.AuthorizedHospitals = []string{}
	}
	if rec.HospitalBAuthStatus == "" {
		rec.HospitalBAuthStatus = AUTH_NONE
	}
	if rec.HospitalBAuthStatus == AUTH_GRANTED && rec.HospitalBExpiresAt != "" {
		exp, err := time.Parse(time.RFC3339, rec.HospitalBExpiresAt)
		if err == nil && !now.Before(exp) {
			rec.HospitalBAuthStatus = AUTH_EXPIRED
			filtered := make([]string, 0, len(rec.AuthorizedHospitals))
			for _, org := range rec.AuthorizedHospitals {
				if org != HOSPITAL_B_MSPID {
					filtered = append(filtered, org)
				}
			}
			rec.AuthorizedHospitals = filtered
		}
	}
}

var cnTimeZone = time.FixedZone("CST", 8*3600)

// formatCNTime 将链上 RFC3339 UTC 时间确定性格式化为北京时间（UTC+8），保证多节点背书一致且与前端同屏统一
func formatCNTime(rfc3339 string) string {
	trimmed := strings.TrimSpace(rfc3339)
	if trimmed == "" {
		return "-"
	}
	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return trimmed
	}
	return parsed.In(cnTimeZone).Format("2006-01-02 15:04:05 (UTC+8)")
}

// 写入链上审计日志
func (s *SmartContract) writeAuditLog(
	ctx contractapi.TransactionContextInterface,
	recordID, patientID, action, operatorID, operatorName, result, detail string,
) error {
	mspID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return err
	}
	_, txTimeStr, txNano, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return err
	}
	txID := ctx.GetStub().GetTxID()

	auditKey, err := ctx.GetStub().CreateCompositeKey(DOC_AUDIT_LOG, []string{
		fmt.Sprintf("%020d", txNano),
		txID,
	})
	if err != nil {
		return fmt.Errorf("创建审计日志复合键失败：%v", err)
	}

	shortTx := txID
	if len(shortTx) > 12 {
		shortTx = shortTx[:12]
	}

	entry := AuditLog{
		LogID:        fmt.Sprintf("LOG-%s", shortTx),
		TxID:         txID,
		RecordID:     recordID,
		PatientID:    strings.TrimSpace(patientID),
		Action:       action,
		OperatorOrg:  mspID,
		OperatorRole: orgRoleName(mspID),
		OperatorID:   operatorID,
		OperatorName: operatorName,
		Result:       result,
		Detail:       detail,
		Timestamp:    txTimeStr,
		SortNano:     txNano,
	}

	bytes, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("序列化审计日志失败：%v", err)
	}
	return ctx.GetStub().PutState(auditKey, bytes)
}

// 读取病历元数据内部辅助方法
func (s *SmartContract) getRecordInternal(ctx contractapi.TransactionContextInterface, id string) (*MedicalRecord, string, error) {
	key, err := ctx.GetStub().CreateCompositeKey(DOC_MEDICAL_RECORD, []string{id})
	if err != nil {
		return nil, "", fmt.Errorf("创建病历复合键失败：%v", err)
	}
	bytes, err := ctx.GetStub().GetState(key)
	if err != nil {
		return nil, "", fmt.Errorf("读取链上病历失败：%v", err)
	}
	if bytes == nil {
		return nil, "", fmt.Errorf("病历 [%s] 在链上不存在", id)
	}
	var record MedicalRecord
	if err := json.Unmarshal(bytes, &record); err != nil {
		return nil, "", fmt.Errorf("解析链上病历数据失败：%v", err)
	}
	if record.AuthorizedHospitals == nil {
		record.AuthorizedHospitals = []string{}
	}
	return &record, key, nil
}

// CreateMedicalRecord 医院甲登记脱敏病历元数据与载荷哈希（仅 Org1MSP 医院甲可调用）
func (s *SmartContract) CreateMedicalRecord(
	ctx contractapi.TransactionContextInterface,
	id string,
	patientID string,
	patientMasked string,
	department string,
	contentHash string,
	doctorID string,
	doctorName string,
) error {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return err
	}
	if clientMSPID != HOSPITAL_A_MSPID {
		return fmt.Errorf("权限拒绝：仅医院甲（%s）可录入登记电子病历，当前身份为 %s", HOSPITAL_A_MSPID, clientMSPID)
	}

	id = strings.TrimSpace(id)
	patientID = strings.TrimSpace(patientID)
	patientMasked = strings.TrimSpace(patientMasked)
	department = strings.TrimSpace(department)
	contentHash = strings.ToLower(strings.TrimSpace(contentHash))
	doctorID = strings.TrimSpace(doctorID)
	doctorName = strings.TrimSpace(doctorName)

	if id == "" || patientID == "" || patientMasked == "" || department == "" || doctorID == "" || doctorName == "" {
		return fmt.Errorf("病历ID、患者标识、脱敏姓名、科室与录入医生信息均不能为空")
	}
	if !isValidHexSHA256(contentHash) {
		return fmt.Errorf("病历原文 SHA-256 哈希必须为合法的 64 位十六进制字符串")
	}

	key, err := ctx.GetStub().CreateCompositeKey(DOC_MEDICAL_RECORD, []string{id})
	if err != nil {
		return fmt.Errorf("创建病历复合键失败：%v", err)
	}
	existing, err := ctx.GetStub().GetState(key)
	if err != nil {
		return fmt.Errorf("检查病历是否存在失败：%v", err)
	}
	if existing != nil {
		return fmt.Errorf("病历ID [%s] 已存在", id)
	}

	_, txTimeStr, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return err
	}
	txID := ctx.GetStub().GetTxID()

	record := MedicalRecord{
		ID:                  id,
		PatientID:           patientID,
		PatientMasked:       patientMasked,
		Department:          department,
		ContentHash:         contentHash,
		SourceHospital:      "医院甲",
		SourceOrgMSP:        HOSPITAL_A_MSPID,
		DoctorID:            doctorID,
		DoctorName:          doctorName,
		AuthorizedHospitals: []string{},
		HospitalBAuthStatus: AUTH_NONE,
		HospitalBExpiresAt:  "",
		LastTxID:            txID,
		CreateTime:          txTimeStr,
		UpdateTime:          txTimeStr,
	}

	recordBytes, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("序列化病历失败：%v", err)
	}
	if err := ctx.GetStub().PutState(key, recordBytes); err != nil {
		return fmt.Errorf("病历写入账本失败：%v", err)
	}

	detail := fmt.Sprintf("医院甲医生[%s]为患者[%s(%s)]登记脱敏病历索引，科室：%s，载荷SHA-256：%s",
		doctorName, patientMasked, patientID, department, record.ContentHash)
	return s.writeAuditLog(ctx, id, patientID, ACTION_REGISTER_RECORD, doctorID, doctorName, RESULT_SUCCESS, detail)
}

// GrantAccess 患者授予医院乙限时查看权限（仅 Org2MSP 患者端可调用）
func (s *SmartContract) GrantAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	patientID string,
	patientMasked string,
	targetOrg string,
	durationMinutes int64,
) error {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return err
	}
	if clientMSPID != PATIENT_MSPID {
		return fmt.Errorf("权限拒绝：仅患者端（%s）可执行病历授权操作", PATIENT_MSPID)
	}
	targetOrg = strings.TrimSpace(targetOrg)
	if targetOrg == "" {
		targetOrg = HOSPITAL_B_MSPID
	}
	if targetOrg != HOSPITAL_B_MSPID {
		return fmt.Errorf("不支持的目标授权组织：%s，当前仅允许向医院乙（%s）授权", targetOrg, HOSPITAL_B_MSPID)
	}
	if durationMinutes < MIN_GRANT_MINUTES || durationMinutes > MAX_GRANT_MINUTES {
		return fmt.Errorf("授权时长须在 %d 分钟至 %d 分钟之间", MIN_GRANT_MINUTES, MAX_GRANT_MINUTES)
	}

	record, recordKey, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return err
	}
	if record.PatientID != patientID {
		return fmt.Errorf("权限拒绝：您只能对本人名下的病历进行授权")
	}
	patientMasked = strings.TrimSpace(patientMasked)
	if patientMasked == "" {
		patientMasked = record.PatientMasked
	}

	txNow, txTimeStr, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return err
	}
	expiresAt := txNow.Add(time.Duration(durationMinutes) * time.Minute).UTC().Format(time.RFC3339)
	txID := ctx.GetStub().GetTxID()

	authKey, err := ctx.GetStub().CreateCompositeKey(DOC_AUTHORIZATION, []string{recordID, targetOrg})
	if err != nil {
		return fmt.Errorf("创建授权复合键失败：%v", err)
	}

	var auth Authorization
	oldBytes, err := ctx.GetStub().GetState(authKey)
	if err != nil {
		return fmt.Errorf("查询原授权状态失败：%v", err)
	}
	if oldBytes != nil {
		_ = json.Unmarshal(oldBytes, &auth)
	}

	auth.RecordID = recordID
	auth.PatientID = patientID
	auth.TargetOrg = targetOrg
	auth.TargetName = orgRoleName(targetOrg)
	auth.Status = AUTH_GRANTED
	auth.GrantTime = txTimeStr
	auth.ExpiresAt = expiresAt
	auth.RevokeTime = ""
	auth.UpdateTime = txTimeStr
	auth.LastTxID = txID

	authBytes, err := json.Marshal(auth)
	if err != nil {
		return fmt.Errorf("序列化授权记录失败：%v", err)
	}
	if err := ctx.GetStub().PutState(authKey, authBytes); err != nil {
		return fmt.Errorf("保存授权记录失败：%v", err)
	}

	found := false
	for _, org := range record.AuthorizedHospitals {
		if org == targetOrg {
			found = true
			break
		}
	}
	if !found {
		record.AuthorizedHospitals = append(record.AuthorizedHospitals, targetOrg)
	}
	record.HospitalBAuthStatus = AUTH_GRANTED
	record.HospitalBExpiresAt = expiresAt
	record.UpdateTime = txTimeStr
	record.LastTxID = txID
	recBytes, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(recordKey, recBytes); err != nil {
		return err
	}

	detail := fmt.Sprintf("患者[%s(%s)]授权[%s(%s)]调阅病历[%s]，时长 %d 分钟，有效期至 %s",
		patientMasked, patientID, orgRoleName(targetOrg), targetOrg, recordID, durationMinutes, formatCNTime(expiresAt))
	return s.writeAuditLog(ctx, recordID, patientID, ACTION_GRANT_ACCESS, patientID, patientMasked, RESULT_SUCCESS, detail)
}

// RevokeAccess 患者撤销目标医院的病历查看权限（仅 Org2MSP 患者端可调用）
func (s *SmartContract) RevokeAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	patientID string,
	patientMasked string,
	targetOrg string,
) error {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return err
	}
	if clientMSPID != PATIENT_MSPID {
		return fmt.Errorf("权限拒绝：仅患者端（%s）可执行撤销授权操作", PATIENT_MSPID)
	}
	targetOrg = strings.TrimSpace(targetOrg)
	if targetOrg == "" {
		targetOrg = HOSPITAL_B_MSPID
	}
	if targetOrg != HOSPITAL_B_MSPID {
		return fmt.Errorf("不支持的目标授权组织：%s", targetOrg)
	}

	record, recordKey, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return err
	}
	if record.PatientID != patientID {
		return fmt.Errorf("权限拒绝：您只能撤销本人名下病历的授权")
	}
	patientMasked = strings.TrimSpace(patientMasked)
	if patientMasked == "" {
		patientMasked = record.PatientMasked
	}

	authKey, err := ctx.GetStub().CreateCompositeKey(DOC_AUTHORIZATION, []string{recordID, targetOrg})
	if err != nil {
		return fmt.Errorf("创建授权复合键失败：%v", err)
	}
	oldBytes, err := ctx.GetStub().GetState(authKey)
	if err != nil {
		return fmt.Errorf("读取授权状态失败：%v", err)
	}
	if oldBytes == nil {
		return fmt.Errorf("当前尚未对[%s]授予权限，无需撤销", orgRoleName(targetOrg))
	}

	var auth Authorization
	if err := json.Unmarshal(oldBytes, &auth); err != nil {
		return fmt.Errorf("解析授权记录失败：%v", err)
	}
	if auth.Status == AUTH_REVOKED {
		return fmt.Errorf("对[%s]的授权已处于撤销状态", orgRoleName(targetOrg))
	}

	_, txTimeStr, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return err
	}
	txID := ctx.GetStub().GetTxID()

	auth.Status = AUTH_REVOKED
	auth.RevokeTime = txTimeStr
	auth.UpdateTime = txTimeStr
	auth.LastTxID = txID

	authBytes, err := json.Marshal(auth)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(authKey, authBytes); err != nil {
		return err
	}

	updatedOrgs := make([]string, 0, len(record.AuthorizedHospitals))
	for _, org := range record.AuthorizedHospitals {
		if org != targetOrg {
			updatedOrgs = append(updatedOrgs, org)
		}
	}
	record.AuthorizedHospitals = updatedOrgs
	record.HospitalBAuthStatus = AUTH_REVOKED
	record.HospitalBExpiresAt = ""
	record.UpdateTime = txTimeStr
	record.LastTxID = txID
	recBytes, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(recordKey, recBytes); err != nil {
		return err
	}

	detail := fmt.Sprintf("患者[%s(%s)]撤销了[%s(%s)]对病历[%s]的调阅权限",
		patientMasked, patientID, orgRoleName(targetOrg), targetOrg, recordID)
	return s.writeAuditLog(ctx, recordID, patientID, ACTION_REVOKE_ACCESS, patientID, patientMasked, RESULT_SUCCESS, detail)
}

// evaluateAccess 只读内部验权辅助（校验未授权、已撤权、已过期与有效授权）
func (s *SmartContract) evaluateAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	targetOrg string,
) (*AccessCheckResult, error) {
	record, _, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return nil, err
	}

	txNow, _, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return nil, err
	}
	txID := ctx.GetStub().GetTxID()

	authKey, err := ctx.GetStub().CreateCompositeKey(DOC_AUTHORIZATION, []string{recordID, targetOrg})
	if err != nil {
		return nil, fmt.Errorf("创建授权复合键失败：%v", err)
	}
	authBytes, err := ctx.GetStub().GetState(authKey)
	if err != nil {
		return nil, fmt.Errorf("查询链上授权状态失败：%v", err)
	}

	if authBytes == nil {
		reason := fmt.Sprintf("调阅被拦截：患者[%s]尚未向医院乙授予病历[%s]的访问权限", record.PatientMasked, recordID)
		return &AccessCheckResult{
			Allowed:    false,
			AuthStatus: AUTH_NONE,
			Reason:     reason,
			TxID:       txID,
			Record:     nil,
		}, nil
	}

	var auth Authorization
	if err := json.Unmarshal(authBytes, &auth); err != nil {
		return nil, fmt.Errorf("解析链上授权数据失败：%v", err)
	}

	if auth.Status == AUTH_REVOKED {
		reason := fmt.Sprintf("调阅被拦截：患者[%s]已于 %s 撤销医院乙对病历[%s]的访问授权",
			record.PatientMasked, formatCNTime(auth.RevokeTime), recordID)
		return &AccessCheckResult{
			Allowed:    false,
			AuthStatus: AUTH_REVOKED,
			Reason:     reason,
			TxID:       txID,
			Record:     nil,
		}, nil
	}

	if auth.Status != AUTH_GRANTED {
		reason := fmt.Sprintf("调阅被拦截：病历[%s]当前对医院乙无有效授权（状态：%s）", recordID, auth.Status)
		return &AccessCheckResult{
			Allowed:    false,
			AuthStatus: auth.Status,
			Reason:     reason,
			TxID:       txID,
			Record:     nil,
		}, nil
	}

	if auth.ExpiresAt != "" {
		exp, parseErr := time.Parse(time.RFC3339, auth.ExpiresAt)
		if parseErr == nil && !txNow.Before(exp) {
			reason := fmt.Sprintf("调阅被拦截：患者[%s]授予医院乙的病历[%s]访问权限已于 %s 过期",
				record.PatientMasked, recordID, formatCNTime(auth.ExpiresAt))
			return &AccessCheckResult{
				Allowed:    false,
				AuthStatus: AUTH_EXPIRED,
				ExpiresAt:  auth.ExpiresAt,
				Reason:     reason,
				TxID:       txID,
				Record:     nil,
			}, nil
		}
	}

	applyLiveAuthStatus(record, txNow)
	return &AccessCheckResult{
		Allowed:    true,
		AuthStatus: AUTH_GRANTED,
		ExpiresAt:  auth.ExpiresAt,
		Reason:     "链上授权有效，允许进入链下解密与哈希完整性校验",
		TxID:       txID,
		Record:     record,
	}, nil
}

// CheckAccess 只读链上授权核验（供医院乙 EvaluateTransaction 预检，不写入审计日志）
func (s *SmartContract) CheckAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
) (*AccessCheckResult, error) {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return nil, err
	}
	if clientMSPID != HOSPITAL_B_MSPID {
		return nil, fmt.Errorf("权限拒绝：仅医院乙（%s）可调用跨院调阅预检接口", HOSPITAL_B_MSPID)
	}
	return s.evaluateAccess(ctx, recordID, clientMSPID)
}

// VerifyAndLogAccess 医院乙跨院调阅原子复核与审计记账（仅 Org3MSP 医院乙可调用）
// 未授权、已撤权或已过期时返回 Allowed=false 且不抛链码 error，从而将 ACCESS_DENIED 不可篡改地写入账本
func (s *SmartContract) VerifyAndLogAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	doctorID string,
	doctorName string,
) (*AccessCheckResult, error) {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return nil, err
	}
	if clientMSPID != HOSPITAL_B_MSPID {
		return nil, fmt.Errorf("权限拒绝：仅医院乙（%s）可调用跨院调阅验权接口", HOSPITAL_B_MSPID)
	}
	doctorID = strings.TrimSpace(doctorID)
	doctorName = strings.TrimSpace(doctorName)
	if doctorID == "" || doctorName == "" {
		return nil, fmt.Errorf("调阅医生账号与姓名不能为空")
	}

	record, _, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return nil, err
	}

	res, err := s.evaluateAccess(ctx, recordID, clientMSPID)
	if err != nil {
		return nil, err
	}

	if !res.Allowed {
		if err := s.writeAuditLog(ctx, recordID, record.PatientID, ACTION_ACCESS_DENIED, doctorID, doctorName, RESULT_DENIED, res.Reason); err != nil {
			return nil, err
		}
		return res, nil
	}

	detail := fmt.Sprintf("医院乙医生[%s(%s)]跨院调阅病历[%s]，链上有效授权与链下完整性核验通过，有效期至 %s",
		doctorName, doctorID, recordID, formatCNTime(res.ExpiresAt))
	if err := s.writeAuditLog(ctx, recordID, record.PatientID, ACTION_ACCESS_VIEW, doctorID, doctorName, RESULT_SUCCESS, detail); err != nil {
		return nil, err
	}
	return res, nil
}

// LogDeniedAccess 医院乙预检未通过时专用拦截记账：仅在提交瞬间仍无权限时写入 ACCESS_DENIED；
// 若并发窗口内患者刚好授权（Allowed=true），则不写入任何审计日志，交由后端无缝转入解密校验与 VerifyAndLogAccess
func (s *SmartContract) LogDeniedAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	doctorID string,
	doctorName string,
) (*AccessCheckResult, error) {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return nil, err
	}
	if clientMSPID != HOSPITAL_B_MSPID {
		return nil, fmt.Errorf("权限拒绝：仅医院乙（%s）可调用跨院拦截记账接口", HOSPITAL_B_MSPID)
	}
	doctorID = strings.TrimSpace(doctorID)
	doctorName = strings.TrimSpace(doctorName)
	if doctorID == "" || doctorName == "" {
		return nil, fmt.Errorf("调阅医生账号与姓名不能为空")
	}

	record, _, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return nil, err
	}

	res, err := s.evaluateAccess(ctx, recordID, clientMSPID)
	if err != nil {
		return nil, err
	}
	if !res.Allowed {
		if err := s.writeAuditLog(ctx, recordID, record.PatientID, ACTION_ACCESS_DENIED, doctorID, doctorName, RESULT_DENIED, res.Reason); err != nil {
			return nil, err
		}
	}
	return res, nil
}

// QueryTamperAlert 只读查询同一病历与异常哈希是否已有链上告警存证，存在则返回既有 TxID
func (s *SmartContract) QueryTamperAlert(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	actualHash string,
) (string, error) {
	actualHash = strings.ToLower(strings.TrimSpace(actualHash))
	if strings.TrimSpace(recordID) == "" || !isValidHexSHA256(actualHash) {
		return "", nil
	}
	dedupKey, err := ctx.GetStub().CreateCompositeKey(DOC_TAMPER_DEDUP, []string{strings.TrimSpace(recordID), actualHash})
	if err != nil {
		return "", fmt.Errorf("创建告警去重键失败：%v", err)
	}
	existing, err := ctx.GetStub().GetState(dedupKey)
	if err != nil {
		return "", fmt.Errorf("查询告警去重状态失败：%v", err)
	}
	return strings.TrimSpace(string(existing)), nil
}

// ReportTamperAlert 链下 SQLite 数据完整性校验失败时上链存证篡改告警（严格核验组织身份、病历存在及哈希真实性，并按病历+异常哈希去重）
func (s *SmartContract) ReportTamperAlert(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	operatorID string,
	operatorName string,
	expectedHash string,
	actualHash string,
	corruptedRaw bool,
) (string, error) {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return "", err
	}
	if !isValidOrgMSP(clientMSPID) {
		return "", fmt.Errorf("权限拒绝：未授权的组织身份 %s 无法上报篡改告警", clientMSPID)
	}

	operatorID = strings.TrimSpace(operatorID)
	operatorName = strings.TrimSpace(operatorName)
	expectedHash = strings.ToLower(strings.TrimSpace(expectedHash))
	actualHash = strings.ToLower(strings.TrimSpace(actualHash))
	if operatorID == "" || operatorName == "" {
		return "", fmt.Errorf("告警上报操作人信息不能为空")
	}
	if !isValidHexSHA256(expectedHash) || !isValidHexSHA256(actualHash) {
		return "", fmt.Errorf("告警哈希参数必须为合法的 64 位十六进制 SHA-256")
	}

	record, _, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(expectedHash, record.ContentHash) {
		return "", fmt.Errorf("告警校验失败：提交的期望哈希与链上存证哈希不一致")
	}
	if strings.EqualFold(actualHash, record.ContentHash) {
		return "", fmt.Errorf("告警校验失败：实算哈希与链上存证哈希一致，不允许提交虚假篡改告警")
	}

	dedupKey, err := ctx.GetStub().CreateCompositeKey(DOC_TAMPER_DEDUP, []string{record.ID, actualHash})
	if err != nil {
		return "", fmt.Errorf("创建告警去重键失败：%v", err)
	}
	if existing, gErr := ctx.GetStub().GetState(dedupKey); gErr == nil && len(existing) > 0 {
		return strings.TrimSpace(string(existing)), nil
	}

	var detail string
	if corruptedRaw {
		detail = fmt.Sprintf("严重安全告警：病历[%s]链下SQLite密文认证失败（AES-256-GCM 解密失败，无法还原明文）！链上原始明文哈希=%s，异常密文留证摘要=%s",
			recordID, record.ContentHash, actualHash)
	} else {
		detail = fmt.Sprintf("严重安全告警：病历[%s]链下SQLite解密明文完整性校验失败！链上存证哈希=%s，解密明文重算SHA-256=%s",
			recordID, record.ContentHash, actualHash)
	}
	if err := s.writeAuditLog(ctx, recordID, record.PatientID, ACTION_TAMPER_DETECTED, operatorID, operatorName, RESULT_ALERT, detail); err != nil {
		return "", err
	}
	txID := ctx.GetStub().GetTxID()
	if err := ctx.GetStub().PutState(dedupKey, []byte(txID)); err != nil {
		return "", fmt.Errorf("保存告警去重索引失败：%v", err)
	}
	return txID, nil
}

// QueryMedicalRecord 查询单条链上脱敏病历元数据（动态计算授权过期状态）
func (s *SmartContract) QueryMedicalRecord(ctx contractapi.TransactionContextInterface, id string) (*MedicalRecord, error) {
	record, _, err := s.getRecordInternal(ctx, id)
	if err != nil {
		return nil, err
	}
	txNow, _, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return nil, err
	}
	applyLiveAuthStatus(record, txNow)
	return record, nil
}

// QueryAuthorization 查询指定病历对目标机构的实时授权状态
func (s *SmartContract) QueryAuthorization(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	targetOrg string,
) (*Authorization, error) {
	if targetOrg == "" {
		targetOrg = HOSPITAL_B_MSPID
	}
	authKey, err := ctx.GetStub().CreateCompositeKey(DOC_AUTHORIZATION, []string{recordID, targetOrg})
	if err != nil {
		return nil, err
	}
	bytes, err := ctx.GetStub().GetState(authKey)
	if err != nil {
		return nil, err
	}
	if bytes == nil {
		return &Authorization{
			RecordID:   recordID,
			TargetOrg:  targetOrg,
			TargetName: orgRoleName(targetOrg),
			Status:     AUTH_NONE,
		}, nil
	}
	var auth Authorization
	if err := json.Unmarshal(bytes, &auth); err != nil {
		return nil, err
	}
	if auth.Status == AUTH_GRANTED && auth.ExpiresAt != "" {
		txNow, _, _, err := s.getDeterministicTxTime(ctx)
		if err == nil {
			if exp, parseErr := time.Parse(time.RFC3339, auth.ExpiresAt); parseErr == nil && !txNow.Before(exp) {
				auth.Status = AUTH_EXPIRED
			}
		}
	}
	return &auth, nil
}

// QueryMedicalRecordList 分页查询链上脱敏病历元数据列表（支持按患者ID、医院乙实时授权状态过滤，按创建时间倒序）
func (s *SmartContract) QueryMedicalRecordList(
	ctx contractapi.TransactionContextInterface,
	pageSize int32,
	bookmark string,
	patientID string,
	authFilter string,
) (*QueryResult, error) {
	txNow, _, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return nil, err
	}

	iterator, err := ctx.GetStub().GetStateByPartialCompositeKey(DOC_MEDICAL_RECORD, []string{})
	if err != nil {
		return nil, fmt.Errorf("查询链上病历列表失败：%v", err)
	}
	defer iterator.Close()

	matched := make([]MedicalRecord, 0)
	for iterator.HasNext() {
		resp, err := iterator.Next()
		if err != nil {
			return nil, fmt.Errorf("读取病历迭代项失败：%v", err)
		}
		var rec MedicalRecord
		if err := json.Unmarshal(resp.Value, &rec); err != nil {
			return nil, fmt.Errorf("解析病历失败：%v", err)
		}
		applyLiveAuthStatus(&rec, txNow)

		if patientID != "" && rec.PatientID != patientID {
			continue
		}

		switch authFilter {
		case AUTH_GRANTED:
			if rec.HospitalBAuthStatus != AUTH_GRANTED {
				continue
			}
		case AUTH_EXPIRED:
			if rec.HospitalBAuthStatus != AUTH_EXPIRED {
				continue
			}
		case "UNGRANTED":
			if rec.HospitalBAuthStatus == AUTH_GRANTED {
				continue
			}
		}

		matched = append(matched, rec)
	}

	sort.Slice(matched, func(i, j int) bool {
		if matched[i].CreateTime == matched[j].CreateTime {
			return matched[i].ID > matched[j].ID
		}
		return matched[i].CreateTime > matched[j].CreateTime
	})

	total := len(matched)
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	offset := 0
	if trimmed := strings.TrimSpace(bookmark); trimmed != "" {
		if parsed, convErr := strconv.Atoi(trimmed); convErr == nil && parsed >= 0 {
			offset = parsed
		}
	}
	if offset > total {
		offset = total
	}
	end := offset + int(pageSize)
	if end > total {
		end = total
	}

	nextBookmark := ""
	if end < total {
		nextBookmark = strconv.Itoa(end)
	}

	page := matched[offset:end]
	records := make([]interface{}, 0, len(page))
	for _, r := range page {
		records = append(records, r)
	}

	return &QueryResult{
		Records:             records,
		RecordsCount:        int32(total),
		Bookmark:            nextBookmark,
		FetchedRecordsCount: int32(len(records)),
	}, nil
}

// QueryAuditLogs 查询链上操作审计日志列表（按时间倒序排列，支持按病历ID、操作类型和患者编码筛选）
func (s *SmartContract) QueryAuditLogs(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	actionFilter string,
	patientIDFilter string,
) ([]AuditLog, error) {
	iterator, err := ctx.GetStub().GetStateByPartialCompositeKey(DOC_AUDIT_LOG, []string{})
	if err != nil {
		return nil, fmt.Errorf("查询链上审计日志失败：%v", err)
	}
	defer iterator.Close()

	patientIDFilter = strings.TrimSpace(patientIDFilter)
	recordOwnerCache := make(map[string]string)

	logs := make([]AuditLog, 0)
	for iterator.HasNext() {
		resp, err := iterator.Next()
		if err != nil {
			return nil, fmt.Errorf("遍历审计日志失败：%v", err)
		}
		var item AuditLog
		if err := json.Unmarshal(resp.Value, &item); err != nil {
			return nil, fmt.Errorf("解析审计日志失败：%v", err)
		}
		if recordID != "" && !strings.Contains(strings.ToLower(item.RecordID), strings.ToLower(recordID)) {
			continue
		}
		if actionFilter != "" && item.Action != actionFilter {
			continue
		}
		if patientIDFilter != "" {
			ownerID := strings.TrimSpace(item.PatientID)
			if ownerID == "" && item.RecordID != "" {
				if cached, ok := recordOwnerCache[item.RecordID]; ok {
					ownerID = cached
				} else if rec, _, rErr := s.getRecordInternal(ctx, item.RecordID); rErr == nil && rec != nil {
					ownerID = rec.PatientID
					recordOwnerCache[item.RecordID] = ownerID
				}
			}
			if ownerID != patientIDFilter {
				continue
			}
		}
		logs = append(logs, item)
	}

	sort.Slice(logs, func(i, j int) bool {
		if logs[i].SortNano == logs[j].SortNano {
			return logs[i].TxID > logs[j].TxID
		}
		return logs[i].SortNano > logs[j].SortNano
	})

	return logs, nil
}

// Hello 链码连通性健康检查（供 network/install.sh 验证使用）
func (s *SmartContract) Hello(ctx contractapi.TransactionContextInterface) (string, error) {
	return "hello", nil
}

// InitLedger 初始化电子病历联盟链账本
func (s *SmartContract) InitLedger(ctx contractapi.TransactionContextInterface) error {
	log.Println("EMR Sharing Chaincode InitLedger Success")
	return nil
}

func main() {
	chaincode, err := contractapi.NewChaincode(&SmartContract{})
	if err != nil {
		log.Panicf("创建电子病历智能合约失败：%v", err)
	}

	if err := chaincode.Start(); err != nil {
		log.Panicf("启动电子病历智能合约失败：%v", err)
	}
}
