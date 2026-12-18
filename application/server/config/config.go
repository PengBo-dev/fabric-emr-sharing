package config

import (
	"fmt"
	"os"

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

// SecurityConfig 链下病历加密配置
type SecurityConfig struct {
	AESKey string `yaml:"aesKey"` // 32字节 AES-256 密钥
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

// InitConfig 初始化配置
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
	if len(GlobalConfig.Security.AESKey) != 32 {
		// 默认 32 字节 AES-256 密钥
		GlobalConfig.Security.AESKey = "FabricEMR2026AES256SecretKey32By"
	}

	return nil
}
