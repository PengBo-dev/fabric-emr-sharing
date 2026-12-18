package api

import (
	"application/pkg/sqlite"
	"application/service"
	"application/utils"
	"strconv"

	"github.com/gin-gonic/gin"
)

type EMRHandler struct {
	emrService *service.EMRService
}

func NewEMRHandler() *EMRHandler {
	return &EMRHandler{
		emrService: &service.EMRService{},
	}
}

// handleServiceError 统一区分链上越权拦截(403)、链下数据篡改告警(409/4091)与常规错误(500)
func handleServiceError(c *gin.Context, err error) {
	if denied, ok := service.AsAccessDenied(err); ok {
		utils.Forbidden(c, denied.Reason, denied)
		return
	}
	if tampered, ok := service.AsDataTampered(err); ok {
		utils.TamperDetected(c, tampered.Reason, tampered)
		return
	}
	utils.ServerError(c, err.Error())
}

// Login 用户账号登录（校验 SQLite users 表）
func (h *EMRHandler) Login(c *gin.Context) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "登录请求参数格式错误")
		return
	}
	user, err := sqlite.AuthenticateUser(req.Username, req.Password, req.Role)
	if err != nil {
		utils.Unauthorized(c, err.Error())
		return
	}
	utils.SuccessWithMessage(c, "登录成功", user)
}

// Register 注册新用户账号（存入 SQLite users 表）
func (h *EMRHandler) Register(c *gin.Context) {
	var req struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		RealName   string `json:"realName"`
		Role       string `json:"role"`
		Department string `json:"department"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "注册参数格式错误")
		return
	}
	user, err := sqlite.RegisterUser(req.Username, req.Password, req.RealName, req.Role, req.Department)
	if err != nil {
		utils.BadRequest(c, err.Error())
		return
	}
	utils.SuccessWithMessage(c, "账号注册成功", user)
}

// ListUsers 获取指定角色账号列表（用于前端患者下拉框与快速演示切换）
func (h *EMRHandler) ListUsers(c *gin.Context) {
	role := c.DefaultQuery("role", "")
	users, err := sqlite.ListUsers(role)
	if err != nil {
		utils.ServerError(c, "查询用户列表失败："+err.Error())
		return
	}
	utils.Success(c, users)
}

// ==================== 医院甲（Org1MSP） ====================

// HospitalACreateRecord 医院甲录入电子病历（计算原文哈希上链 + AES-256-CTR 加密入 SQLite）
func (h *EMRHandler) HospitalACreateRecord(c *gin.Context) {
	var req service.CreateRecordInput
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "病历录入数据格式错误")
		return
	}
	res, err := h.emrService.CreateMedicalRecord(req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.SuccessWithMessage(c, "病历哈希上链并加密存入 SQLite 成功", res)
}

// HospitalAListRecords 医院甲查询链上病历列表
func (h *EMRHandler) HospitalAListRecords(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	bookmark := c.DefaultQuery("bookmark", "")
	patientID := c.DefaultQuery("patientId", "")
	authFilter := c.DefaultQuery("authFilter", "")

	res, err := h.emrService.QueryRecordList(service.ORG_HOSPITAL_A, int32(pageSize), bookmark, patientID, authFilter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, res)
}

// HospitalAViewRecord 医院甲查看本院病历原文（同样执行链下解密与链上哈希比对）
func (h *EMRHandler) HospitalAViewRecord(c *gin.Context) {
	id := c.Param("id")
	operatorID := c.DefaultQuery("doctorId", "doc_chen")
	operatorName := c.DefaultQuery("doctorName", "陈建国 主任医师")

	detail, err := h.emrService.ViewOwnRecord(service.ORG_HOSPITAL_A, id, "", operatorID, operatorName)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, detail)
}

// HospitalABlockList 医院甲区块浏览器
func (h *EMRHandler) HospitalABlockList(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	pageNum, _ := strconv.Atoi(c.DefaultQuery("pageNum", "1"))
	res, err := h.emrService.QueryBlockList(service.ORG_HOSPITAL_A, pageSize, pageNum)
	if err != nil {
		utils.ServerError(c, err.Error())
		return
	}
	utils.Success(c, res)
}

// ==================== 患者端（Org2MSP） ====================

// PatientListRecords 患者查询名下病历及授权状态
func (h *EMRHandler) PatientListRecords(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	bookmark := c.DefaultQuery("bookmark", "")
	patientID := c.DefaultQuery("patientId", "")
	authFilter := c.DefaultQuery("authFilter", "")

	res, err := h.emrService.QueryRecordList(service.ORG_PATIENT, int32(pageSize), bookmark, patientID, authFilter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, res)
}

// PatientViewRecord 患者查看本人完整病历详情
func (h *EMRHandler) PatientViewRecord(c *gin.Context) {
	id := c.Param("id")
	patientID := c.DefaultQuery("patientId", "")
	patientName := c.DefaultQuery("patientName", patientID)

	detail, err := h.emrService.ViewOwnRecord(service.ORG_PATIENT, id, patientID, patientID, patientName)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, detail)
}

// PatientGrantAccess 患者授权医院乙访问指定病历
func (h *EMRHandler) PatientGrantAccess(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		PatientID   string `json:"patientId"`
		PatientName string `json:"patientName"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.PatientID == "" {
		utils.BadRequest(c, "患者身份信息不能为空")
		return
	}
	if err := h.emrService.GrantHospitalBAccess(id, req.PatientID, req.PatientName); err != nil {
		handleServiceError(c, err)
		return
	}
	utils.SuccessWithMessage(c, "已成功向医院乙授予病历调阅权限（已上链）", nil)
}

// PatientRevokeAccess 患者撤销医院乙对指定病历的访问权限
func (h *EMRHandler) PatientRevokeAccess(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		PatientID   string `json:"patientId"`
		PatientName string `json:"patientName"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.PatientID == "" {
		utils.BadRequest(c, "患者身份信息不能为空")
		return
	}
	if err := h.emrService.RevokeHospitalBAccess(id, req.PatientID, req.PatientName); err != nil {
		handleServiceError(c, err)
		return
	}
	utils.SuccessWithMessage(c, "已成功撤销医院乙的病历调阅权限（已上链）", nil)
}

// PatientBlockList 患者端区块浏览器
func (h *EMRHandler) PatientBlockList(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	pageNum, _ := strconv.Atoi(c.DefaultQuery("pageNum", "1"))
	res, err := h.emrService.QueryBlockList(service.ORG_PATIENT, pageSize, pageNum)
	if err != nil {
		utils.ServerError(c, err.Error())
		return
	}
	utils.Success(c, res)
}

// ==================== 医院乙（Org3MSP） ====================

// HospitalBListRecords 医院乙查询链上病历元数据索引列表
func (h *EMRHandler) HospitalBListRecords(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	bookmark := c.DefaultQuery("bookmark", "")
	patientID := c.DefaultQuery("patientId", "")
	authFilter := c.DefaultQuery("authFilter", "")

	res, err := h.emrService.QueryRecordList(service.ORG_HOSPITAL_B, int32(pageSize), bookmark, patientID, authFilter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, res)
}

// HospitalBAccessRecord 医院乙跨院调阅病历：链上验权 -> SQLite 解密 -> 原文重算 SHA-256 比对
func (h *EMRHandler) HospitalBAccessRecord(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		DoctorID   string `json:"doctorId"`
		DoctorName string `json:"doctorName"`
	}
	_ = c.ShouldBindJSON(&req)

	detail, err := h.emrService.AccessRecordFromHospitalB(id, req.DoctorID, req.DoctorName)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.SuccessWithMessage(c, "链上授权核验与链下哈希完整性校验通过", detail)
}

// HospitalBBlockList 医院乙区块浏览器
func (h *EMRHandler) HospitalBBlockList(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	pageNum, _ := strconv.Atoi(c.DefaultQuery("pageNum", "1"))
	res, err := h.emrService.QueryBlockList(service.ORG_HOSPITAL_B, pageSize, pageNum)
	if err != nil {
		utils.ServerError(c, err.Error())
		return
	}
	utils.Success(c, res)
}

// ==================== 链上审计日志 ====================

// QueryAuditLogs 查询链上操作审计日志
func (h *EMRHandler) QueryAuditLogs(c *gin.Context) {
	recordID := c.DefaultQuery("recordId", "")
	action := c.DefaultQuery("action", "")
	logs, err := h.emrService.QueryAuditLogs(recordID, action)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, logs)
}

// AuditBlockList 审计日志页区块浏览器
func (h *EMRHandler) AuditBlockList(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	pageNum, _ := strconv.Atoi(c.DefaultQuery("pageNum", "1"))
	res, err := h.emrService.QueryBlockList(service.ORG_HOSPITAL_A, pageSize, pageNum)
	if err != nil {
		utils.ServerError(c, err.Error())
		return
	}
	utils.Success(c, res)
}
