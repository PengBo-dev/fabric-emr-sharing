package api

import (
	"application/config"
	"application/pkg/auth"
	"application/pkg/sqlite"
	"application/service"
	"application/utils"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const tokenTTL = 24 * time.Hour

type EMRHandler struct {
	emrService *service.EMRService
}

func NewEMRHandler() *EMRHandler {
	return &EMRHandler{
		emrService: service.NewEMRService(),
	}
}

func roleToOrgKey(role string) string {
	switch role {
	case "PATIENT":
		return service.ORG_PATIENT
	case "HOSPITAL_B":
		return service.ORG_HOSPITAL_B
	default:
		return service.ORG_HOSPITAL_A
	}
}

func claimsPatientIdentifier(claims *auth.Claims) string {
	if claims == nil {
		return ""
	}
	if code := strings.TrimSpace(claims.PatientCode); code != "" {
		return code
	}
	return strings.TrimSpace(claims.Username)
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

func issueUserToken(u *sqlite.User) (string, error) {
	return auth.GenerateToken(auth.Claims{
		Username:    u.Username,
		RealName:    u.RealName,
		Role:        u.Role,
		OrgMSP:      u.OrgMSP,
		Department:  u.Department,
		PatientCode: u.PatientCode,
	}, config.GlobalConfig.Security.JWTSecretBytes, tokenTTL)
}

// Health 健康检查接口
func (h *EMRHandler) Health(c *gin.Context) {
	utils.Success(c, gin.H{"status": "ok"})
}

// Login 用户账号登录（校验 SQLite users 表并签发 HS256 JWT）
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
	token, err := issueUserToken(user)
	if err != nil {
		utils.ServerError(c, "签发登录凭证失败："+err.Error())
		return
	}
	utils.SuccessWithMessage(c, "登录成功", gin.H{
		"token": token,
		"user":  user,
	})
}

// Register 患者自助注册（仅开放 PATIENT 角色，禁止注册医生角色）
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
	role := strings.TrimSpace(req.Role)
	if role == "" {
		role = "PATIENT"
	}
	if role != "PATIENT" {
		utils.Forbidden(c, "仅患者支持自助注册，医生账号由所属医院管理员统一分配", nil)
		return
	}
	user, err := sqlite.RegisterUser(req.Username, req.Password, req.RealName, role, req.Department)
	if err != nil {
		utils.BadRequest(c, err.Error())
		return
	}
	token, err := issueUserToken(user)
	if err != nil {
		utils.ServerError(c, "签发登录凭证失败："+err.Error())
		return
	}
	utils.SuccessWithMessage(c, "患者账号注册成功", gin.H{
		"token": token,
		"user":  user,
	})
}

// Me 获取当前已认证用户信息
func (h *EMRHandler) Me(c *gin.Context) {
	claims := auth.GetClaims(c)
	user, err := sqlite.GetUserByUsername(claims.Username)
	if err != nil {
		utils.Unauthorized(c, "当前登录账号不存在")
		return
	}
	utils.Success(c, user)
}

// ListPatients 仅医院甲登录后可拉取患者列表用于建档选择
func (h *EMRHandler) ListPatients(c *gin.Context) {
	users, err := sqlite.ListUsers("PATIENT")
	if err != nil {
		utils.ServerError(c, "查询患者列表失败："+err.Error())
		return
	}
	utils.Success(c, users)
}

// ==================== 医院甲（Org1MSP） ====================

// HospitalACreateRecord 医院甲录入电子病历（载荷 AES-256-GCM 加密入 SQLite + 脱敏索引与哈希上链）
func (h *EMRHandler) HospitalACreateRecord(c *gin.Context) {
	claims := auth.GetClaims(c)
	var req service.CreateRecordInput
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "病历录入数据格式错误")
		return
	}
	req.DoctorID = claims.Username
	req.DoctorName = claims.RealName

	res, err := h.emrService.CreateMedicalRecord(req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.SuccessWithMessage(c, "病历已加密存入 SQLite 并完成脱敏哈希上链", res)
}

// HospitalAListRecords 医院甲分页查询链上病历列表
func (h *EMRHandler) HospitalAListRecords(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	bookmark := c.DefaultQuery("bookmark", "")
	patientID := c.DefaultQuery("patientId", "")
	authFilter := c.DefaultQuery("authFilter", "")

	res, err := h.emrService.QueryRecordList(service.ORG_HOSPITAL_A, "HOSPITAL_A", int32(pageSize), bookmark, patientID, authFilter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, res)
}

// HospitalAViewRecord 医院甲查看本院病历原文（执行链下解密与链上哈希比对）
func (h *EMRHandler) HospitalAViewRecord(c *gin.Context) {
	claims := auth.GetClaims(c)
	id := c.Param("id")

	detail, err := h.emrService.ViewOwnRecord(service.ORG_HOSPITAL_A, id, "", claims.Username, claims.RealName)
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

// PatientListRecords 患者查询本人名下病历及授权状态（强制绑定 JWT 中的患者随机编码）
func (h *EMRHandler) PatientListRecords(c *gin.Context) {
	claims := auth.GetClaims(c)
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	bookmark := c.DefaultQuery("bookmark", "")
	authFilter := c.DefaultQuery("authFilter", "")

	res, err := h.emrService.QueryRecordList(service.ORG_PATIENT, "PATIENT", int32(pageSize), bookmark, claimsPatientIdentifier(claims), authFilter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, res)
}

// PatientViewRecord 患者查看本人完整病历详情（强制校验归属）
func (h *EMRHandler) PatientViewRecord(c *gin.Context) {
	claims := auth.GetClaims(c)
	id := c.Param("id")
	patientIdent := claimsPatientIdentifier(claims)

	detail, err := h.emrService.ViewOwnRecord(service.ORG_PATIENT, id, patientIdent, patientIdent, claims.RealName)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, detail)
}

// PatientGrantAccess 患者向医院乙授予限时病历访问权限
func (h *EMRHandler) PatientGrantAccess(c *gin.Context) {
	claims := auth.GetClaims(c)
	id := c.Param("id")
	var req struct {
		DurationMinutes int64 `json:"durationMinutes"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.DurationMinutes <= 0 {
		req.DurationMinutes = 1440
	}

	if err := h.emrService.GrantHospitalBAccess(id, claimsPatientIdentifier(claims), claims.RealName, req.DurationMinutes); err != nil {
		handleServiceError(c, err)
		return
	}
	utils.SuccessWithMessage(c, "已成功向医院乙授予限时病历调阅权限（已上链）", nil)
}

// PatientRevokeAccess 患者撤销医院乙对指定病历的访问权限
func (h *EMRHandler) PatientRevokeAccess(c *gin.Context) {
	claims := auth.GetClaims(c)
	id := c.Param("id")

	if err := h.emrService.RevokeHospitalBAccess(id, claimsPatientIdentifier(claims), claims.RealName); err != nil {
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

// HospitalBListRecords 医院乙查询链上脱敏病历索引列表
func (h *EMRHandler) HospitalBListRecords(c *gin.Context) {
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	bookmark := c.DefaultQuery("bookmark", "")
	patientID := c.DefaultQuery("patientId", "")
	authFilter := c.DefaultQuery("authFilter", "")

	res, err := h.emrService.QueryRecordList(service.ORG_HOSPITAL_B, "HOSPITAL_B", int32(pageSize), bookmark, patientID, authFilter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, res)
}

// HospitalBAccessRecord 医院乙跨院调阅病历：只读预检 -> 链下解密校验 -> 链上原子复核记账
func (h *EMRHandler) HospitalBAccessRecord(c *gin.Context) {
	claims := auth.GetClaims(c)
	id := c.Param("id")

	detail, err := h.emrService.AccessRecordFromHospitalB(id, claims.Username, claims.RealName)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.SuccessWithMessage(c, "链上授权核验与链下完整性校验通过", detail)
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

// QueryAuditLogs 按登录角色所属组织查询链上操作审计日志（患者角色强制仅返回本人病历相关记录）
func (h *EMRHandler) QueryAuditLogs(c *gin.Context) {
	claims := auth.GetClaims(c)
	recordID := c.DefaultQuery("recordId", "")
	action := c.DefaultQuery("action", "")
	orgKey := roleToOrgKey(claims.Role)
	patientFilter := ""
	if claims.Role == "PATIENT" {
		patientFilter = claimsPatientIdentifier(claims)
	}

	logs, err := h.emrService.QueryAuditLogs(orgKey, recordID, action, patientFilter)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	utils.Success(c, logs)
}

// AuditBlockList 审计日志页区块浏览器（按登录角色对应组织视角查询）
func (h *EMRHandler) AuditBlockList(c *gin.Context) {
	claims := auth.GetClaims(c)
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "10"))
	pageNum, _ := strconv.Atoi(c.DefaultQuery("pageNum", "1"))
	res, err := h.emrService.QueryBlockList(roleToOrgKey(claims.Role), pageSize, pageNum)
	if err != nil {
		utils.ServerError(c, err.Error())
		return
	}
	utils.Success(c, res)
}
