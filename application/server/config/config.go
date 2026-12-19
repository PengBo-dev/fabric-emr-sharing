package config

import (
	"application/pkg/crypto"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config 全局配置
type Config struct {
	Server   ServerConfig   `yaml:"server"`
	Security SecurityConfig `yaml:"security"`
	Fabric   FabricConfig   `yaml:"fabric"`
}

// ServerConfig 服务器与本地数据库配置
type ServerConfig struct {
	Port       int    `yaml:"port"`
	SQLitePath string `yaml:"sqlitePath"`
}

// SecurityConfig 链下病历加密与 JWT 认证配置
type SecurityConfig struct {
	AESKey         string `yaml:"aesKey"`
	JWTSecret      string `yaml:"jwtSecret"`
	AESKeyBytes    []byte `yaml:"-"`
	JWTSecretBytes []byte `yaml:"-"`
}

// FabricConfig Fabric 区块链连接配置
type FabricConfig struct {
	ChannelName   string                        `yaml:"channelName"`
	ChaincodeName string                        `yaml:"chaincodeName"`
	Organizations map[string]OrganizationConfig `yaml:"organizations"`
}

// OrganizationConfig 联盟链组织配置
type OrganizationConfig struct {
	MSPID        string `yaml:"mspID"`
	CertPath     string `yaml:"certPath"`
	KeyPath      string `yaml:"keyPath"`
	TLSCertPath  string `yaml:"tlsCertPath"`
	PeerEndpoint string `yaml:"peerEndpoint"`
	GatewayPeer  string `yaml:"gatewayPeer"`
}

var GlobalConfig Config

// InitConfig 初始化配置并解析安全密钥（环境变量优先，其次配置项，否则自动持久化至数据目录）
func InitConfig() error {
	data, err := os.ReadFile("config/config.yaml")
	if err != nil {
		return fmt.Errorf("读取配置文件失败：%v", err)
	}

	if err := yaml.Unmarshal(data, &GlobalConfig); err != nil {
		return fmt.Errorf("解析配置文件失败：%v", err)
	}

	if GlobalConfig.Server.SQLitePath == "" {
		GlobalConfig.Server.SQLitePath = "data/emr.db"
	}

	dataDir := filepath.Dir(GlobalConfig.Server.SQLitePath)
	aesKey, err := crypto.LoadOrCreateSecret("EMR_AES_KEY", GlobalConfig.Security.AESKey, filepath.Join(dataDir, ".aes.key"), 32)
	if err != nil {
		return fmt.Errorf("初始化 AES-256 密钥失败：%v", err)
	}
	jwtSecret, err := crypto.LoadOrCreateSecret("EMR_JWT_SECRET", GlobalConfig.Security.JWTSecret, filepath.Join(dataDir, ".jwt.key"), 32)
	if err != nil {
		return fmt.Errorf("初始化 JWT 签名密钥失败：%v", err)
	}

	GlobalConfig.Security.AESKeyBytes = aesKey
	GlobalConfig.Security.JWTSecretBytes = jwtSecret
	return nil
}
