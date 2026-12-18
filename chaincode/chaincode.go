package main

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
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
	DOC_MEDICAL_RECORD = "EMR_RECORD" // 病历链上元数据与存证哈希
	DOC_AUTHORIZATION  = "EMR_AUTH"   // 患者跨院授权关系
	DOC_AUDIT_LOG      = "EMR_AUDIT"  // 链上全流程操作审计日志
)

// 三个联盟链组织 MSP ID 映射
const (
	HOSPITAL_A_MSPID = "Org1MSP" // 医院甲（病历录入与存证方）
	PATIENT_MSPID    = "Org2MSP" // 患者端（数据主权方：授权与撤销授权）
	HOSPITAL_B_MSPID = "Org3MSP" // 医院乙（跨院病历调阅申请方）
)

// 授权状态常量
const (
	AUTH_GRANTED = "GRANTED" // 已授权
	AUTH_REVOKED = "REVOKED" // 已撤销
)

// 审计日志操作类型常量
const (
	ACTION_REGISTER_RECORD = "REGISTER_RECORD" // 医院甲登记病历
	ACTION_GRANT_ACCESS    = "GRANT_ACCESS"    // 患者授予权限
	ACTION_REVOKE_ACCESS   = "REVOKE_ACCESS"   // 患者撤销权限
	ACTION_ACCESS_VIEW     = "ACCESS_VIEW"     // 医院乙获权查看
	ACTION_ACCESS_DENIED   = "ACCESS_DENIED"   // 越权/撤权后访问拦截
	ACTION_TAMPER_DETECTED = "TAMPER_DETECTED" // 链下数据篡改告警
)

// 审计结果状态常量
const (
	RESULT_SUCCESS = "SUCCESS"
	RESULT_DENIED  = "DENIED"
	RESULT_ALERT   = "ALERT"
)

// MedicalRecord 链上病历元数据（完整病历正文经 AES 加密后存于链下 SQLite，链上仅存摘要与原文 SHA-256 哈希）
type MedicalRecord struct {
	ID                  string   `json:"id"`                  // 病历唯一ID
	PatientID           string   `json:"patientId"`           // 患者账号ID
	PatientName         string   `json:"patientName"`         // 患者姓名
	Department          string   `json:"department"`          // 就诊科室
	DiagnosisTitle      string   `json:"diagnosisTitle"`      // 诊断摘要标题
	ContentHash         string   `json:"contentHash"`         // 完整病历原文 SHA-256 哈希（64位十六进制）
	SourceHospital      string   `json:"sourceHospital"`      // 来源医院名称
	SourceOrgMSP        string   `json:"sourceOrgMsp"`        // 来源医院 MSP ID
	DoctorID            string   `json:"doctorId"`            // 录入医生账号
	DoctorName          string   `json:"doctorName"`          // 录入医生姓名
	AuthorizedHospitals []string `json:"authorizedHospitals"` // 当前已获有效授权的医院 MSP 列表
	LastTxID            string   `json:"lastTxId"`            // 最近一次链上交易ID
	CreateTime          string   `json:"createTime"`          // 创建时间 (RFC3339)
	UpdateTime          string   `json:"updateTime"`          // 更新时间 (RFC3339)
}

// Authorization 跨院病历授权状态
type Authorization struct {
	RecordID   string `json:"recordId"`   // 病历ID
	PatientID  string `json:"patientId"`  // 患者账号ID
	TargetOrg  string `json:"targetOrg"`  // 目标医院 MSP ID（如 Org3MSP）
	TargetName string `json:"targetName"` // 目标医院名称（如 医院乙）
	Status     string `json:"status"`     // GRANTED / REVOKED
	GrantTime  string `json:"grantTime"`  // 最近授权时间
	RevokeTime string `json:"revokeTime"` // 最近撤权时间
	UpdateTime string `json:"updateTime"` // 状态更新时间
	LastTxID   string `json:"lastTxId"`   // 交易ID
}

// AuditLog 链上操作审计日志
type AuditLog struct {
	LogID        string `json:"logId"`        // 日志唯一ID
	TxID         string `json:"txId"`         // 区块链交易哈希ID
	RecordID     string `json:"recordId"`     // 关联病历ID
	Action       string `json:"action"`       // 操作类型
	OperatorOrg  string `json:"operatorOrg"`  // 操作组织 MSP ID
	OperatorRole string `json:"operatorRole"` // 操作组织角色名称
	OperatorID   string `json:"operatorId"`   // 操作人账号
	OperatorName string `json:"operatorName"` // 操作人姓名
	Result       string `json:"result"`       // SUCCESS / DENIED / ALERT
	Detail       string `json:"detail"`       // 审计详情说明
	Timestamp    string `json:"timestamp"`    // 确定性交易时间 (RFC3339)
	SortNano     int64  `json:"sortNano"`     // 排序纳秒时间戳
}

// AccessCheckResult 跨院调阅链上验权返回结构
type AccessCheckResult struct {
	Allowed    bool           `json:"allowed"`    // 是否允许调阅
	AuthStatus string         `json:"authStatus"` // GRANTED / REVOKED / NONE
	Reason     string         `json:"reason"`     // 通过或拦截原因
	TxID       string         `json:"txId"`       // 本次审计上链交易ID
	Record     *MedicalRecord `json:"record"`     // 验权通过时返回链上病历元数据与存证哈希
}

// QueryResult 通用列表查询结果
type QueryResult struct {
	Records             []interface{} `json:"records"`
	RecordsCount        int32         `json:"recordsCount"`
	Bookmark            string        `json:"bookmark"`
	FetchedRecordsCount int32         `json:"fetchedRecordsCount"`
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
func (s *SmartContract) getDeterministicTxTime(ctx contractapi.TransactionContextInterface) (string, int64, error) {
	ts, err := ctx.GetStub().GetTxTimestamp()
	if err != nil {
		return "", 0, fmt.Errorf("获取交易时间戳失败：%v", err)
	}
	t := time.Unix(ts.Seconds, int64(ts.Nanos)).UTC()
	return t.Format(time.RFC3339), t.UnixNano(), nil
}

// 写入链上审计日志
func (s *SmartContract) writeAuditLog(
	ctx contractapi.TransactionContextInterface,
	recordID, action, operatorID, operatorName, result, detail string,
) error {
	mspID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return err
	}
	txTimeStr, txNano, err := s.getDeterministicTxTime(ctx)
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

// CreateMedicalRecord 医院甲登记病历元数据与原文哈希（仅 Org1MSP 医院甲可调用）
func (s *SmartContract) CreateMedicalRecord(
	ctx contractapi.TransactionContextInterface,
	id string,
	patientID string,
	patientName string,
	department string,
	diagnosisTitle string,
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

	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("病历ID不能为空")
	}
	if strings.TrimSpace(patientID) == "" || strings.TrimSpace(patientName) == "" {
		return fmt.Errorf("患者账号与姓名不能为空")
	}
	if strings.TrimSpace(department) == "" || strings.TrimSpace(diagnosisTitle) == "" {
		return fmt.Errorf("就诊科室与诊断摘要不能为空")
	}
	if len(strings.TrimSpace(contentHash)) != 64 {
		return fmt.Errorf("病历原文 SHA-256 哈希长度必须为 64 位十六进制字符")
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

	txTimeStr, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return err
	}
	txID := ctx.GetStub().GetTxID()

	record := MedicalRecord{
		ID:                  id,
		PatientID:           patientID,
		PatientName:         patientName,
		Department:          department,
		DiagnosisTitle:      diagnosisTitle,
		ContentHash:         strings.ToLower(strings.TrimSpace(contentHash)),
		SourceHospital:      "医院甲",
		SourceOrgMSP:        HOSPITAL_A_MSPID,
		DoctorID:            doctorID,
		DoctorName:          doctorName,
		AuthorizedHospitals: []string{},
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

	detail := fmt.Sprintf("医院甲医生[%s]为患者[%s(%s)]登记病历，科室：%s，原文SHA-256：%s",
		doctorName, patientName, patientID, department, record.ContentHash)
	return s.writeAuditLog(ctx, id, ACTION_REGISTER_RECORD, doctorID, doctorName, RESULT_SUCCESS, detail)
}

// GrantAccess 患者授予目标医院病历查看权限（仅 Org2MSP 患者端可调用）
func (s *SmartContract) GrantAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	patientID string,
	patientName string,
	targetOrg string,
) error {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return err
	}
	if clientMSPID != PATIENT_MSPID {
		return fmt.Errorf("权限拒绝：仅患者端（%s）可执行病历授权操作", PATIENT_MSPID)
	}
	if targetOrg == "" {
		targetOrg = HOSPITAL_B_MSPID
	}

	record, recordKey, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return err
	}
	if record.PatientID != patientID {
		return fmt.Errorf("权限拒绝：您只能对本人名下的病历进行授权（病历归属：%s，当前操作人：%s）", record.PatientID, patientID)
	}

	txTimeStr, _, err := s.getDeterministicTxTime(ctx)
	if err != nil {
		return err
	}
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
	auth.UpdateTime = txTimeStr
	auth.LastTxID = txID

	authBytes, err := json.Marshal(auth)
	if err != nil {
		return fmt.Errorf("序列化授权记录失败：%v", err)
	}
	if err := ctx.GetStub().PutState(authKey, authBytes); err != nil {
		return fmt.Errorf("保存授权记录失败：%v", err)
	}

	// 同步更新病历上的已授权机构列表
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
	record.UpdateTime = txTimeStr
	record.LastTxID = txID
	recBytes, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if err := ctx.GetStub().PutState(recordKey, recBytes); err != nil {
		return err
	}

	detail := fmt.Sprintf("患者[%s(%s)]授权[%s(%s)]调阅病历[%s]",
		patientName, patientID, orgRoleName(targetOrg), targetOrg, recordID)
	return s.writeAuditLog(ctx, recordID, ACTION_GRANT_ACCESS, patientID, patientName, RESULT_SUCCESS, detail)
}

// RevokeAccess 患者撤销目标医院的病历查看权限（仅 Org2MSP 患者端可调用）
func (s *SmartContract) RevokeAccess(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	patientID string,
	patientName string,
	targetOrg string,
) error {
	clientMSPID, err := s.getClientIdentityMSPID(ctx)
	if err != nil {
		return err
	}
	if clientMSPID != PATIENT_MSPID {
		return fmt.Errorf("权限拒绝：仅患者端（%s）可执行撤销授权操作", PATIENT_MSPID)
	}
	if targetOrg == "" {
		targetOrg = HOSPITAL_B_MSPID
	}

	record, recordKey, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return err
	}
	if record.PatientID != patientID {
		return fmt.Errorf("权限拒绝：您只能撤销本人名下病历的授权")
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

	txTimeStr, _, err := s.getDeterministicTxTime(ctx)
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

	// 从病历已授权机构列表中移除
	updatedOrgs := make([]string, 0, len(record.AuthorizedHospitals))
	for _, org := range record.AuthorizedHospitals {
		if org != targetOrg {
			updatedOrgs = append(updatedOrgs, org)
		}
	}
	record.AuthorizedHospitals = updatedOrgs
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
		patientName, patientID, orgRoleName(targetOrg), targetOrg, recordID)
	return s.writeAuditLog(ctx, recordID, ACTION_REVOKE_ACCESS, patientID, patientName, RESULT_SUCCESS, detail)
}

// VerifyAndLogAccess 医院乙跨院调阅病历时的链上实时验权与审计记账（仅 Org3MSP 医院乙可调用）
// 注意：未授权或已撤权时返回 Allowed=false 且不抛链码 error，从而将 ACCESS_DENIED 拦截日志不可篡改地写入区块账本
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

	record, _, err := s.getRecordInternal(ctx, recordID)
	if err != nil {
		return nil, err
	}

	txID := ctx.GetStub().GetTxID()
	authKey, err := ctx.GetStub().CreateCompositeKey(DOC_AUTHORIZATION, []string{recordID, clientMSPID})
	if err != nil {
		return nil, fmt.Errorf("创建授权复合键失败：%v", err)
	}
	authBytes, err := ctx.GetStub().GetState(authKey)
	if err != nil {
		return nil, fmt.Errorf("查询链上授权状态失败：%v", err)
	}

	if authBytes == nil {
		reason := fmt.Sprintf("调阅被拦截：患者[%s]尚未向医院乙授予病历[%s]的访问权限", record.PatientName, recordID)
		if err := s.writeAuditLog(ctx, recordID, ACTION_ACCESS_DENIED, doctorID, doctorName, RESULT_DENIED, reason); err != nil {
			return nil, err
		}
		return &AccessCheckResult{
			Allowed:    false,
			AuthStatus: "NONE",
			Reason:     reason,
			TxID:       txID,
			Record:     nil,
		}, nil
	}

	var auth Authorization
	if err := json.Unmarshal(authBytes, &auth); err != nil {
		return nil, fmt.Errorf("解析链上授权数据失败：%v", err)
	}

	if auth.Status != AUTH_GRANTED {
		reason := fmt.Sprintf("调阅被拦截：患者[%s]已于 %s 撤销医院乙对病历[%s]的访问授权",
			record.PatientName, auth.RevokeTime, recordID)
		if err := s.writeAuditLog(ctx, recordID, ACTION_ACCESS_DENIED, doctorID, doctorName, RESULT_DENIED, reason); err != nil {
			return nil, err
		}
		return &AccessCheckResult{
			Allowed:    false,
			AuthStatus: auth.Status,
			Reason:     reason,
			TxID:       txID,
			Record:     nil,
		}, nil
	}

	detail := fmt.Sprintf("医院乙医生[%s(%s)]跨院调阅病历[%s]，链上有效授权核验通过", doctorName, doctorID, recordID)
	if err := s.writeAuditLog(ctx, recordID, ACTION_ACCESS_VIEW, doctorID, doctorName, RESULT_SUCCESS, detail); err != nil {
		return nil, err
	}

	return &AccessCheckResult{
		Allowed:    true,
		AuthStatus: AUTH_GRANTED,
		Reason:     "链上授权有效，允许调阅",
		TxID:       txID,
		Record:     record,
	}, nil
}

// ReportTamperAlert 当后端比对链下 SQLite 解密重算哈希与链上存证哈希不一致时，将篡改告警上链存证
func (s *SmartContract) ReportTamperAlert(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	operatorID string,
	operatorName string,
	expectedHash string,
	actualHash string,
) error {
	detail := fmt.Sprintf("严重安全告警：病历[%s]链下SQLite数据哈希校验失败！链上存证哈希=%s，链下重算哈希=%s",
		recordID, expectedHash, actualHash)
	return s.writeAuditLog(ctx, recordID, ACTION_TAMPER_DETECTED, operatorID, operatorName, RESULT_ALERT, detail)
}

// QueryMedicalRecord 查询单条链上病历元数据
func (s *SmartContract) QueryMedicalRecord(ctx contractapi.TransactionContextInterface, id string) (*MedicalRecord, error) {
	record, _, err := s.getRecordInternal(ctx, id)
	if err != nil {
		return nil, err
	}
	return record, nil
}

// QueryAuthorization 查询指定病历对目标机构的授权状态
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
			Status:     "NONE",
		}, nil
	}
	var auth Authorization
	if err := json.Unmarshal(bytes, &auth); err != nil {
		return nil, err
	}
	return &auth, nil
}

// QueryMedicalRecordList 查询链上病历元数据列表（支持按患者ID、医院乙授权状态过滤，按创建时间倒序排列）
func (s *SmartContract) QueryMedicalRecordList(
	ctx contractapi.TransactionContextInterface,
	pageSize int32,
	bookmark string,
	patientID string,
	authFilter string,
) (*QueryResult, error) {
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
		if rec.AuthorizedHospitals == nil {
			rec.AuthorizedHospitals = []string{}
		}

		if patientID != "" && rec.PatientID != patientID {
			continue
		}

		hasHospitalBAuth := false
		for _, org := range rec.AuthorizedHospitals {
			if org == HOSPITAL_B_MSPID {
				hasHospitalBAuth = true
				break
			}
		}
		if authFilter == "GRANTED" && !hasHospitalBAuth {
			continue
		}
		if authFilter == "UNGRANTED" && hasHospitalBAuth {
			continue
		}

		matched = append(matched, rec)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].CreateTime > matched[j].CreateTime
	})

	records := make([]interface{}, 0, len(matched))
	for _, r := range matched {
		records = append(records, r)
	}

	return &QueryResult{
		Records:             records,
		RecordsCount:        int32(len(records)),
		Bookmark:            "",
		FetchedRecordsCount: int32(len(records)),
	}, nil
}

// QueryAuditLogs 查询链上操作审计日志列表（按时间倒序排列，支持按病历ID和操作类型筛选）
func (s *SmartContract) QueryAuditLogs(
	ctx contractapi.TransactionContextInterface,
	recordID string,
	actionFilter string,
) ([]AuditLog, error) {
	iterator, err := ctx.GetStub().GetStateByPartialCompositeKey(DOC_AUDIT_LOG, []string{})
	if err != nil {
		return nil, fmt.Errorf("查询链上审计日志失败：%v", err)
	}
	defer iterator.Close()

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
