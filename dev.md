# 本地开发与三组场景自测指南

本项目采用本地源码开发调试模式运行（区块链网络运行于 Docker/WSL2，Go 后端与 Vue 3 前端在本地直接编译热调，无需重复执行根目录的一键镜像脚本 `./install.sh`）。

## 1. 本地开发环境要求

- **Go**：1.23+（需开启 CGO 以支持 SQLite 驱动 `go-sqlite3`）
- **Node.js**：18+（含 npm 9+）
- **Docker & Docker Compose**：用于运行 Hyperledger Fabric 2.5 三组织六节点联盟链网络
- **SQLite3 CLI**（可选）：用于手工修改 `emr.db` 验证篡改告警实验

---

## 2. 启动步骤

### 第一步：启动区块链网络与部署电子病历链码

进入 `network` 目录启动三组织六节点网络并安装 `chaincode/chaincode.go`：

```bash
cd network
chmod +x *.sh
./install.sh
```

> 若在 Windows + WSL2 环境下开发，建议将 `network` 与 `chaincode` 放在 WSL 原生目录运行，并将生成的 `network/crypto-config` 同步回本地项目 `network/crypto-config`，同时保持一个 WSL 终端打开以防止 WSL2 空闲休眠。

### 第二步：启动 Go 后端服务（端口 `8888`）

```bash
cd application/server
go run -mod=vendor main.go
```

首次启动会自动在 `application/server/data/emr.db` 初始化 SQLite 表结构（`users` 与 `medical_records`）并写入预置测试账号。

### 第三步：启动 Vue 3 前端开发服务（端口 `5173`）

```bash
cd application/web
npm install
npm run dev
```

浏览器访问：`http://localhost:5173`

---

## 3. 三组核心安全场景自测步骤

1. **场景一：正常授权跨院查看**
   - 进入 **医院甲端**（默认登录 `doc_chen`），点击「录入新病历」→「一键填充模拟临床病历」→ 提交上链。
   - 进入 **患者个人端**（默认登录 `patient_zhang`），找到刚登记的病历，点击 **「授权医院乙」**。
   - 进入 **医院乙端**（默认登录 `doc_zhao`），点击该病历的 **「调阅病历正文」**，验证弹出绿色校验通过详情窗并展示解密后的完整病历正文。

2. **场景二：患者撤销授权后访问被拦截**
   - 回到 **患者个人端**，对该病历点击 **「撤销医院乙授权」**。
   - 回到 **医院乙端**，再次点击 **「调阅病历正文」**，验证被智能合约实时拦截（HTTP 403），且在 **链上审计日志** 页面可查到 `越权拦截 (ACCESS_DENIED)` 记录。

3. **场景三：手动篡改 SQLite 数据触发高危篡改告警弹窗**
   - 在 **患者个人端** 重新对该病历授权医院乙（或对另一条已授权病历操作）。
   - 使用 SQLite 命令行手动篡改 `application/server/data/emr.db` 中该病历的加密正文：
     ```bash
     sqlite3 application/server/data/emr.db "UPDATE medical_records SET encrypted_content = '0000' || substr(encrypted_content, 5) WHERE record_id = '<你的病历ID>';"
     ```
   - 在 **医院乙端** 点击该病历的 **「调阅病历正文」**，后端解密后重算 SHA-256 与链上存证哈希比对不一致，前端立即弹出红色 **「高危安全告警：检测到电子病历数据被篡改！」** 弹窗，并排展示链上原始哈希与当前重算哈希。
