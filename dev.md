# 开发、部署与安全场景实测指南

本项目支持 **Docker 一键本地构建部署（推荐，访问 `http://localhost:8000`）** 与 **本地源码热调试（访问 `http://localhost:5173`）** 两种运行方式。

---

## 1. 环境要求

- **Docker Engine `28.5.2`**（Hyperledger Fabric 2.5 切勿升级至 Docker 29，否则安装链码可能出现 `docker.sock: write: broken pipe`）与 Docker Compose v2/v5
- **Go 1.23+**（本地运行或跑单测需安装 `gcc` 开启 CGO 支持 `go-sqlite3`）
- **Node.js 20+**（含 npm 10+）
- **SQLite3 CLI**（用于手工篡改 `emr.db` 验证防篡改告警）

---

## 2. 方式一：Docker 一键构建部署（推荐）

```bash
chmod +x install.sh uninstall.sh network/install.sh network/uninstall.sh
./install.sh
```

- 首次若国内直连 Docker Hub 较慢，在提示镜像加速时输入 `y` 拉取 5 个 Fabric 2.5 基础镜像；已有本地缓存时输入 `n`。
- 脚本将自动启动三组织六节点 Fabric 网络、打包安装 `chaincode/chaincode.go`，并执行 `docker compose up -d --build` 从本地源码构建前后端镜像。
- 启动完成后浏览器访问：`http://localhost:8000`。
- 若使用 **WSL 2** 且终端关闭导致休眠，重新唤醒后执行：
  ```bash
  cd ~/fabric-emr-sharing/network && docker compose up -d
  cd ~/fabric-emr-sharing/application && docker compose up -d
  ```

---

## 3. 方式二：本地源码开发与热调试

### 第一步：启动区块链网络并部署链码

```bash
cd network
./install.sh
```

### 第二步：启动 Go 后端服务（端口 `8888`）

```bash
cd application/server
CGO_ENABLED=1 go test -v -mod=vendor ./...
CGO_ENABLED=1 go run -mod=vendor main.go
```

首次启动会在 `application/server/data/` 下自动初始化 `emr.db`、`.aes.key`（0600）、`.jwt.key`（0600）与 `blocks/blocks.db`；也可通过环境变量 `EMR_AES_KEY` / `EMR_JWT_SECRET` 显式注入 32 字节（或 64 位十六进制）密钥。

### 第三步：启动 Vue 3 前端（端口 `5173`）

```bash
cd application/web
npm ci
npm run build   # 含 vue-tsc --noEmit 类型检查
npm run dev
```

浏览器访问：`http://localhost:5173`。

---

## 4. 四组核心安全与隐私场景验证步骤

1. **场景一：建档加密、链上脱敏与正常授权调阅**
   - 进入 **医院甲端**（自动登录 `doc_chen` 获取 JWT），点击「录入新病历」→「一键填充模拟临床病历」→ 提交。
   - 进入 **医院乙端**（自动登录 `doc_zhao`），核对列表中患者显示为脱敏 `张*`、诊断摘要显示 `须患者授权后调阅解密`。
   - 进入 **患者个人端**（自动登录 `patient_zhang`），点击 **「授权医院乙」**，选择 `24 小时` 上链授权。
   - 回到 **医院乙端** 点击 **「调阅病历正文」**，弹出绿色详情窗，展示 `AES-256-GCM` 解密后的完整病历正文与一致的 SHA-256 哈希。

2. **场景二：患者一键撤权后被智能合约拦截**
   - 在 **患者个人端** 对该病历点击 **「撤销医院乙授权」**。
   - 在 **医院乙端** 再次点击 **「调阅病历正文」**，返回 HTTP `403` 并弹出 `REVOKED` 拦截窗，同时将 `ACCESS_DENIED` 写入链上审计日志。

3. **场景三：限时授权到期自动拦截**
   - 在 **患者个人端** 对另一条病历点击 **「授权医院乙」**，选择 **「1 分钟（用于快速验证授权到期自动拦截）」**。
   - 等待 1 分钟后刷新 **医院乙端**，状态自动变为 `授权已过期`；点击 **「调阅病历正文」** 返回 HTTP `403` 并弹出 `EXPIRED` 拦截窗，链上写入过期拦截审计。

4. **场景四：手动篡改 SQLite 密文触发高危告警（且不误记 `ACCESS_VIEW`）**
   - 对一条处于有效授权中的病历，执行以下 SQLite 篡改命令：
     - **Docker 部署路径**：
       ```bash
       sudo sqlite3 network/data/application/emr.db "UPDATE medical_records SET encrypted_content = '0000' || substr(encrypted_content, 5) WHERE record_id = '<你的病历ID>';"
       ```
     - **本地开发路径**：
       ```bash
       sqlite3 application/server/data/emr.db "UPDATE medical_records SET encrypted_content = '0000' || substr(encrypted_content, 5) WHERE record_id = '<你的病历ID>';"
       ```
   - 在 **医院乙端** 点击 **「调阅病历正文」**，后端检测 `AES-256-GCM` 认证标签失败与 SHA-256 不一致，返回 HTTP `409`（业务码 `4091`），前端弹出红色 **「高危安全告警」** 弹窗，并排展示链上原始哈希、本地重算哈希与告警存证 `TxID`；前往 **链上审计日志** 可确认该病历仅记入 `TAMPER_DETECTED`、未产生矛盾的 `ACCESS_VIEW` 记录。
