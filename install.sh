#!/bin/bash

# 设置错误时立即退出
set -e

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info() {
    echo -e "${BLUE}[INFO]${NC} $1"
}

log_success() {
    echo -e "${GREEN}[SUCCESS]${NC} $1"
}

log_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

check_command() {
    if ! command -v "$1" &> /dev/null; then
        log_error "$1 命令未找到，请确保已安装必要的依赖"
        exit 1
    fi
}

log_info "检查必要的依赖..."
check_command docker
if command -v docker-compose &> /dev/null; then
    DOCKER_COMPOSE="docker-compose"
elif docker compose version &> /dev/null; then
    DOCKER_COMPOSE="docker compose"
else
    log_error "docker-compose 或 docker compose 命令未找到，请确保已安装必要的依赖"
    exit 1
fi

echo -e "\n${GREEN}==============================================${NC}"
echo -e "${GREEN}   跨医院电子病历授权共享系统 一键安装脚本${NC}"
echo -e "${GREEN}==============================================${NC}\n"

echo -e "${BLUE}镜像加速说明：${NC}"
echo -e "1. Hyperledger Fabric 2.5 基础镜像默认从 Docker Hub 下载"
echo -e "2. 若下载速度较慢，可选择使用镜像加速拉取 5 个 Fabric 基础镜像"
echo -e "3. 前后端业务容器将基于本仓库最新源码在本地自动构建\n"

read -p "$(echo -e ${YELLOW}"是否使用镜像加速拉取 Fabric 基础镜像？[y/N] "${NC})" use_mirror
if [[ $use_mirror == [yY] ]]; then
    log_info "将使用镜像加速拉取 Hyperledger Fabric 2.5 基础镜像..."
    docker pull registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-orderer:2.5.10 && docker tag registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-orderer:2.5.10 hyperledger/fabric-orderer:2.5.10
    docker pull registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-baseos:2.5 && docker tag registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-baseos:2.5 hyperledger/fabric-baseos:2.5
    docker pull registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-tools:2.5.10 && docker tag registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-tools:2.5.10 hyperledger/fabric-tools:2.5.10
    docker pull registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-ccenv:2.5 && docker tag registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-ccenv:2.5 hyperledger/fabric-ccenv:2.5
    docker pull registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-peer:2.5.10 && docker tag registry.cn-hangzhou.aliyuncs.com/hubmirrorbytogettoyou/hyperledger.fabric-peer:2.5.10 hyperledger/fabric-peer:2.5.10
else
    log_info "跳过镜像加速，直接使用本地缓存或 Docker Hub 镜像..."
fi

# 1. 部署区块链网络与安装电子病历链码
log_info "开始部署 Hyperledger Fabric 三组织六节点联盟链网络..."
cd network
if [ ! -f "./install.sh" ]; then
    log_error "network/install.sh 文件不存在！"
    exit 1
fi
./install.sh
log_success "区块链网络与电子病历链码部署完成"
cd ..

# 2. 基于最新源码本地构建并启动前后端容器
log_info "开始基于本地源码构建并启动前后端应用服务..."
cd application
if [ ! -f "docker-compose.yml" ]; then
    log_error "application/docker-compose.yml 文件不存在！"
    exit 1
fi
$DOCKER_COMPOSE up -d --build
log_success "应用容器启动完成，等待后端接口就绪..."

READY=0
for i in $(seq 1 30); do
    if curl -fsS http://127.0.0.1:8000/api/health 2>/dev/null | grep -q '"ok"'; then
        READY=1
        break
    fi
    sleep 1
done

if [ "$READY" -eq 1 ]; then
    log_success "前后端与区块链网关已全部就绪！浏览器访问：http://localhost:8000"
else
    log_error "服务在 30 秒内未通过健康检查，请执行 docker compose logs 排查"
    exit 1
fi

echo -e "\n${GREEN}==============================================${NC}"
echo -e "${GREEN}   安装部署完成！访问 http://localhost:8000${NC}"
echo -e "${GREEN}==============================================${NC}\n"
