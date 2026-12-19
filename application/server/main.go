package main

import (
	"application/api"
	"application/config"
	"application/pkg/auth"
	"application/pkg/fabric"
	"application/pkg/sqlite"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
)

func main() {
	// 1. 初始化配置与安全密钥
	if err := config.InitConfig(); err != nil {
		log.Fatalf("初始化配置失败：%v", err)
	}

	// 2. 初始化本地 SQLite 数据库（存放用户账号与 AES-256-GCM 加密病历载荷）
	if err := sqlite.InitSQLite(config.GlobalConfig.Server.SQLitePath); err != nil {
		log.Fatalf("初始化 SQLite 数据库失败：%v", err)
	}

	// 3. 初始化 Fabric 联盟链客户端（连接医院甲 Org1、患者端 Org2、医院乙 Org3）
	if err := fabric.InitFabric(); err != nil {
		log.Fatalf("初始化 Fabric 客户端失败：%v", err)
	}

	// 4. 创建 Gin 路由与 JWT + RBAC 鉴权中间件
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	handler := api.NewEMRHandler()
	requireAuth := auth.RequireAuth(config.GlobalConfig.Security.JWTSecretBytes)

	apiGroup := r.Group("/api")
	apiGroup.GET("/health", handler.Health)

	// 用户账号认证接口（基于 SQLite users 表 + HS256 JWT）
	authGroup := apiGroup.Group("/auth")
	{
		authGroup.POST("/login", handler.Login)
		authGroup.POST("/register", handler.Register)
		authGroup.GET("/me", requireAuth, handler.Me)
		authGroup.GET("/users", requireAuth, auth.RequireRole("HOSPITAL_A"), handler.ListPatients)
		authGroup.GET("/patients", requireAuth, auth.RequireRole("HOSPITAL_A"), handler.ListPatients)
	}

	// 医院甲接口（Org1MSP：病历录入存证与查询）
	hospitalA := apiGroup.Group("/hospital-a", requireAuth, auth.RequireRole("HOSPITAL_A"))
	{
		hospitalA.POST("/records", handler.HospitalACreateRecord)
		hospitalA.GET("/records", handler.HospitalAListRecords)
		hospitalA.GET("/records/:id", handler.HospitalAViewRecord)
		hospitalA.GET("/blocks", handler.HospitalABlockList)
	}

	// 患者端接口（Org2MSP：本人病历查看、限时授权与撤权）
	patient := apiGroup.Group("/patient", requireAuth, auth.RequireRole("PATIENT"))
	{
		patient.GET("/records", handler.PatientListRecords)
		patient.GET("/records/:id", handler.PatientViewRecord)
		patient.POST("/records/:id/grant", handler.PatientGrantAccess)
		patient.POST("/records/:id/revoke", handler.PatientRevokeAccess)
		patient.GET("/blocks", handler.PatientBlockList)
	}

	// 医院乙接口（Org3MSP：检索脱敏索引、三步原子验权与链下解密比对）
	hospitalB := apiGroup.Group("/hospital-b", requireAuth, auth.RequireRole("HOSPITAL_B"))
	{
		hospitalB.GET("/records", handler.HospitalBListRecords)
		hospitalB.POST("/records/:id/access", handler.HospitalBAccessRecord)
		hospitalB.GET("/blocks", handler.HospitalBBlockList)
	}

	// 全流程链上审计日志接口（三角色登录后均可审计查阅）
	audit := apiGroup.Group("/audit", requireAuth, auth.RequireRole("HOSPITAL_A", "PATIENT", "HOSPITAL_B"))
	{
		audit.GET("/logs", handler.QueryAuditLogs)
		audit.GET("/blocks", handler.AuditBlockList)
	}

	addr := fmt.Sprintf(":%d", config.GlobalConfig.Server.Port)
	log.Printf("跨医院电子病历授权共享后端服务已启动，监听端口 %s，SQLite 数据库：%s", addr, config.GlobalConfig.Server.SQLitePath)
	if err := r.Run(addr); err != nil {
		log.Fatalf("启动服务器失败：%v", err)
	}
}
