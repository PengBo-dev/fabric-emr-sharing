# 基于 Hyperledger Fabric 的跨医院电子病历授权共享系统

本项目基于 **Hyperledger Fabric 2.5 + Go (Gin + SQLite) + Vue 3 (Ant Design Vue)** 实现，采用 **「链上脱敏索引与限时授权控制 + 链下 SQLite AES-256-GCM 认证加密存储」** 协同架构，完整落地跨医院电子病历建档存证、患者自主限时授权与一键撤权、跨院三步原子验权调阅、链下防篡改完整性告警以及全流程不可篡改审计追踪。

> 致谢与原型说明：本工程的 Hyperledger Fabric 三组织六节点网络拓扑、区块监听器与前后端目录框架基于开源项目 [togettoyou/fabric-realty](https://github.com/togettoyou/fabric-realty)（MIT License）二次开发改造。当前课程原型由单个后端网关服务分别持有三组织 MSP 客户端证书以简化本地部署，生产环境可拆分为医院甲、患者平台与医院乙三套独立后端实例。

---

## 核心安全与架构设计

### 1. 三组织联盟链网络（`network/`）

联盟链采用 3 个 Raft 排序节点、3 个组织与 6 个 Peer 节点，通道背书策略为 `MAJORITY Endorsement`（每笔交易须至少 2/3 组织背书）：

| 联盟链组织 | MSP ID | Peer 节点 | 核心职责 |
| :--- | :--- | :--- | :--- |
| **医院甲** | `Org1MSP` | `peer0.org1` / `peer1.org1` | 录入临床病历；先以 `AES-256-GCM` 加密载荷写入 SQLite，再将脱敏索引与载荷 `SHA-256` 哈希上链（上链失败自动回滚 SQLite） |
| **患者端** | `Org2MSP` | `peer0.org2` / `peer1.org2` | 查看本人名下电子病历，按需向医院乙授予限时调阅权限（1 分钟至 30 天，确定性时间戳自动校验到期）或随时一键撤权 |
| **医院乙** | `Org3MSP` | `peer0.org3` / `peer1.org3` | 检索链上脱敏病历索引；调阅时执行三步原子流程：链上只读预检 → 链下 GCM 解密与 SHA-256 比对 → 链上原子复核并记账 |

### 2. 链上链下隐私隔离与安全加固

- **链上零敏感明文**：患者真实姓名、临床诊断摘要与完整病历正文全部封装为确定性 JSON 载荷 `RecordPayload`，经 `AES-256-GCM`（12 字节随机 Nonce）加密后仅存于本地 SQLite，链上仅存伪匿名账号 ID、脱敏姓名（如 `张*`）、科室大类、64 位载荷 `SHA-256` 哈希与授权/审计状态；医院乙在未获权调阅前无法看到患者真实姓名与诊断摘要。
- **HS256 JWT + RBAC 强鉴权**：登录与注册签发标准库 `HS256` JWT（24 小时有效），全部业务路由强制校验 `Bearer token` 与角色权限，后端严格从已验签 `token` 提取操作身份，忽略客户端传入的身份参数；患者接口强制绑定本人 `username`；注册接口仅开放患者自助注册，医生账号由医院预置。
- **密码与密钥安全**：用户密码采用 RFC 2898 `PBKDF2-HMAC-SHA256`（16 字节随机盐、100,000 次迭代）与常量时间校验；AES-256 与 JWT 密钥优先从环境变量 `EMR_AES_KEY` / `EMR_JWT_SECRET` 读取，未配置时首次启动自动生成 `0600` 权限持久化密钥文件于数据目录，源码零硬编码密钥。
- **三步原子验权与防伪造告警**：
  1. 调阅前先 `EvaluateTransaction("CheckAccess")` 只读预检（拦截 `NONE` / `REVOKED` / `EXPIRED` 并落账 `ACCESS_DENIED`）；
  2. 链下解密并核验 GCM 认证标签与 `SHA-256`；若被篡改则调用 `ReportTamperAlert` 落账 `TAMPER_DETECTED` 并返回 HTTP `409`（业务码 `4091`），**绝不误记 `ACCESS_VIEW`**；
  3. 完整性通过后再 `SubmitTransaction("VerifyAndLogAccess")` 原子复核授权并落账 `ACCESS_VIEW`，防解密窗口内的并发撤权/过期（TOCTOU）。
  4. 链码 `ReportTamperAlert` 严格校验调用方组织 `MSPID`、病历存在性、`expectedHash == onChain.ContentHash` 且 `actualHash != onChain.ContentHash`，防止伪造告警。
- **真实分页查询**：`QueryMedicalRecordList` 按确定性排序与 `pageSize` / `bookmark` 偏移切片返回分页数据与总条数。

---

## 快速启动（Docker 一键构建部署）

> 详细本地源码调试、WSL 2 启停及 SQLite 篡改模拟步骤请参考：[开发与验证指南（dev.md）](dev.md)

```bash
chmod +x install.sh uninstall.sh network/install.sh network/uninstall.sh
./install.sh
```

脚本会自动启动 Hyperledger Fabric 2.5 三组织六节点网络、安装最新 `chaincode/chaincode.go` 链码，并基于本地最新源码构建启动 Go 后端与 Vue 3 前端容器；就绪后浏览器访问 `http://localhost:8000`。

---

## 预置演示账号（默认密码均为 `123456`，PBKDF2-HMAC-SHA256 存储）

| 角色端 | 用户名 | 姓名与职称 | 所属组织 MSP |
| :--- | :--- | :--- | :--- |
| 医院甲 | `doc_chen` / `doc_lin` | 陈建国 主任医师 / 林晓雯 主治医师 | `Org1MSP` |
| 患者端 | `patient_zhang` / `patient_wang` | 张伟 / 王芳 | `Org2MSP` |
| 医院乙 | `doc_zhao` / `doc_su` | 赵明远 主任医师 / 苏晴 副主任医师 | `Org3MSP` |

---

## 系统全流程运行实测截图（1600×900）

### 1. 系统首页四端入口
![系统首页](docs/screenshots/01_home.png)

### 2. 医院甲工作站（建档加密入库与载荷哈希上链）
![医院甲工作站](docs/screenshots/02_hospital_a.png)

### 3. 医院乙未授权视角（患者姓名脱敏、诊断摘要隐私隔离）
![医院乙脱敏索引](docs/screenshots/03_hospital_b_masked.png)

### 4. 患者个人授权中心（本人解密可见与限时授权状态）
![患者授权中心](docs/screenshots/04_patient_grant.png)

### 5. 正常授权跨院调阅（链上有效授权 + AES-256-GCM 与 SHA-256 一致）
![正常授权调阅](docs/screenshots/05_authorized_view.png)

### 6. 患者一键撤权后跨院调阅被拦截（`REVOKED`，写入拦截审计）
![撤权拦截](docs/screenshots/06_revoked_intercepted.png)

### 7. 临时授权到期后跨院调阅自动拦截（`EXPIRED`，写入拦截审计）
![过期拦截](docs/screenshots/07_expired_intercepted.png)

### 8. 手动篡改 SQLite 密文触发高危安全告警（GCM 认证失败 + 哈希不匹配）
![SQLite篡改告警](docs/screenshots/08_tamper_alert.png)

### 9. 联盟链全流程不可篡改操作审计日志（脱敏记录，无矛盾调阅行）
![全流程审计日志](docs/screenshots/09_audit_logs.png)

### 10. 实时区块浏览器抽屉（区块哈希、前块哈希链与交易计数）
![实时区块浏览器](docs/screenshots/10_block_drawer.png)

---

## 核心 API 接口一览

```text
GET  /api/health                     # 健康检查（公开）

/api/auth
  POST /login                        # SQLite 密码校验并签发 HS256 JWT
  POST /register                     # 患者自助注册（仅开放 PATIENT）并签发 JWT
  GET  /me                           # 获取当前已认证用户信息（需 JWT）
  GET  /patients                     # 医院甲拉取患者列表（需 HOSPITAL_A JWT）

/api/hospital-a (需 HOSPITAL_A JWT, Org1MSP)
  POST /records                      # 录入病历（SQLite AES-256-GCM 先写 + 脱敏哈希上链 + 失败回滚）
  GET  /records                      # 分页查询病历列表（链下解密补全本院摘要）
  GET  /records/:id                  # 查看本院病历原文（含 GCM + SHA-256 校验）
  GET  /blocks                       # 分页查询区块浏览器数据

/api/patient (需 PATIENT JWT, Org2MSP)
  GET  /records                      # 查询本人名下病历与实时授权状态
  GET  /records/:id                  # 查看本人完整病历原文
  POST /records/:id/grant            # 限时授权医院乙（durationMinutes: 1..43200）
  POST /records/:id/revoke           # 一键撤销医院乙授权
  GET  /blocks                       # 分页查询区块浏览器数据

/api/hospital-b (需 HOSPITAL_B JWT, Org3MSP)
  GET  /records                      # 检索链上脱敏病历索引（不暴露姓名与诊断）
  POST /records/:id/access           # 三步原子调阅：CheckAccess -> GCM/SHA-256 核验 -> VerifyAndLogAccess
  GET  /blocks                       # 分页查询区块浏览器数据

/api/audit (需已登录 JWT)
  GET  /logs                         # 查询链上全流程脱敏操作审计日志
  GET  /blocks                       # 分页查询区块浏览器数据
```
