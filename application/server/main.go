package main

import (
	"application/api"
	"application/config"
	"application/pkg/fabric"
	"application/pkg/sqlite"
	"fmt"
	"log"

	"github.com/gin-gonic/gin"
)

func main() {
	// 1. 初始化配置
	if err := config.InitConfig(); err != nil {
		log.Fatalf("初始化配置失败：%v", err)
	}

	// 2. 初始化本地 SQLite 数据库（存放用户账号与加密后的完整病历正文）
	if err := sqlite.InitSQLite(config.GlobalConfig.Server.SQLitePath); err != nil {
		log.Fatalf("初始化 SQLite 数据库失败：%v", err)
	}

	// 3. 初始化 Fabric 联盟链客户端（连接医院甲 Org1、患者端 Org2、医院乙 Org3）
	if err := fabric.InitFabric(); err != nil {
		log.Fatalf("初始化 Fabric 客户端失败：%v", err)
	}

	// 4. 创建 Gin 路由
	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	handler := api.NewEMRHandler()
	apiGroup := r.Group("/api")

	// 用户账号认证接口（基于 SQLite users 表）
	auth := apiGroup.Group("/auth")
	{
		auth.POST("/login", handler.Login)
		auth.POST("/register", handler.Register)
		auth.GET("/users", handler.ListUsers)
	}

	// 医院甲接口（Org1MSP：病历录入存证与查询）
	hospitalA := apiGroup.Group("/hospital-a")
	{
		hospitalA.POST("/records", handler.HospitalACreateRecord)
		hospitalA.GET("/records", handler.HospitalAListRecords)
		hospitalA.GET("/records/:id", handler.HospitalAViewRecord)
		hospitalA.GET("/blocks", handler.HospitalABlockList)
	}

	// 患者端接口（Org2MSP：病历查看、向医院乙授权与撤权）
	patient := apiGroup.Group("/patient")
	{
		patient.GET("/records", handler.PatientListRecords)
		patient.GET("/records/:id", handler.PatientViewRecord)
		patient.POST("/records/:id/grant", handler.PatientGrantAccess)
		patient.POST("/records/:id/revoke", handler.PatientRevokeAccess)
		patient.GET("/blocks", handler.PatientBlockList)
	}

	// 医院乙接口（Org3MSP：检索病历索引、链上验权与链下解密哈希比对调阅）
	hospitalB := apiGroup.Group("/hospital-b")
	{
		hospitalB.GET("/records", handler.HospitalBListRecords)
		hospitalB.POST("/records/:id/access", handler.HospitalBAccessRecord)
		hospitalB.GET("/blocks", handler.HospitalBBlockList)
	}

	// 全流程链上审计日志接口
	audit := apiGroup.Group("/audit")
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
