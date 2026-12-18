# 基于 Hyperledger Fabric 的跨医院电子病历授权共享系统

本项目是一个基于 **Hyperledger Fabric 2.5 + Go (Gin + SQLite) + Vue 3 (Ant Design Vue)** 实现的跨医院电子病历授权共享系统，采用 **「链上哈希存证与动态授权控制 + 链下 SQLite 加密存储」** 的协同架构，完整实现了病历登记、患者授权、撤销授权、跨院调阅与链下防篡改完整性校验。

---

## 系统架构设计

### 1. 三组织联盟链网络（`network/`）

联盟链由三个组织、六个 Peer 节点与三个 Raft 排序节点共同维护：

| 联盟链组织 | MSP ID | Peer 节点 | 核心职责 |
| :--- | :--- | :--- | :--- |
| **医院甲** | `Org1MSP` | `peer0.org1` / `peer1.org1` | 患者就诊病历录入，计算原文 SHA-256 哈希写入链上，加密正文写入 SQLite |
| **患者端** | `Org2MSP` | `peer0.org2` / `peer1.org2` | 查看本人名下电子病历，自主向跨院医疗机构（医院乙）授予或撤销调阅权限 |
| **医院乙** | `Org3MSP` | `peer0.org3` / `peer1.org3` | 检索跨院病历索引，经智能合约实时核验有效授权并完成链下解密哈希比对后查看正文 |

### 2. 链上与链下协同机制

- **智能合约（`chaincode/chaincode.go`）**：
  - `CreateMedicalRecord`：仅允许医院甲（`Org1MSP`）调用，保存病历脱敏元数据与完整病历原文的 64 位 SHA-256 哈希，记录 `REGISTER_RECORD` 审计日志。
  - `GrantAccess` / `RevokeAccess`：仅允许患者端（`Org2MSP`）对本人名下病历执行授权与撤销授权，记录 `GRANT_ACCESS` / `REVOKE_ACCESS` 审计日志。
  - `VerifyAndLogAccess`：医院乙（`Org3MSP`）跨院调阅时调用，链上实时校验授权状态；若未授权或已被撤权，在账本中写入不可篡改的 `ACCESS_DENIED` 拦截审计记录并拒绝放行；若授权有效则写入 `ACCESS_VIEW` 审计日志并返回链上存证哈希。
  - `ReportTamperAlert` / `QueryAuditLogs`：当链下数据哈希比对不一致时将 `TAMPER_DETECTED` 篡改告警写入链上，支持全流程操作日志追溯。

- **Go 后端与 SQLite 加密存储（`application/server/`）**：
  - 本地 SQLite 数据库文件（`application/server/data/emr.db`）包含 `users`（多角色用户账号表）与 `medical_records`（加密病历正文表）。
  - **录入流程**：对完整病历正文计算 `SHA-256` 哈希上链，同时使用 `AES-256-CTR` 结合随机 IV 将完整正文加密后存入 SQLite（链上绝不保存明文病历正文）。
  - **调阅与防篡改流程**：先调用链码核验有效授权 → 验权通过后从 SQLite 读取密文解密 → 对解密结果重新计算 `SHA-256` 并与链上存证哈希比对；一旦不一致，立即阻断病历展示、将篡改告警上链并返回 `4091` 篡改详情供前端弹出高危安全告警。

- **Vue 3 前端（`application/web/`）**：
  - 沿用清爽卡片式工作台与右侧悬浮**实时区块浏览器**。
  - 提供 **医院甲工作站**、**患者个人授权中心**、**医院乙跨院调阅终端**、**链上全流程审计日志** 四个核心视图，内置 SQLite 账号登录/切换/注册栏以及**越权拦截弹窗**与**高危数据篡改告警弹窗**。

---

## 预置演示账号（SQLite `users` 表自动初始化，默认密码均为 `123456`）

| 角色端 | 用户名 | 姓名与职称 | 所属组织 MSP |
| :--- | :--- | :--- | :--- |
| 医院甲 | `doc_chen` / `doc_lin` | 陈建国 主任医师 / 林晓雯 主治医师 | `Org1MSP` |
| 患者端 | `patient_zhang` / `patient_wang` | 张伟 / 王芳 | `Org2MSP` |
| 医院乙 | `doc_zhao` / `doc_su` | 赵明远 主任医师 / 苏晴 副主任医师 | `Org3MSP` |

---

## 本地开发与调试指南

完整本地开发、启动及 SQLite 篡改模拟验证步骤请参考：[本地开发指南（dev.md）](dev.md)

---

## 三组核心安全场景运行实测截图

### 1. 正常授权跨院调阅（链上有效授权 + SQLite 解密重算 SHA-256 一致）

![正常授权跨院调阅](docs/screenshots/scenario1_authorized_view.png)

### 2. 患者撤销授权后访问被智能合约实时拦截（同步记录链上拦截审计）

![撤权后被拦截](docs/screenshots/scenario2_revoked_intercepted.png)

### 3. 手动篡改 SQLite 病历后弹出高危篡改安全告警（对比链上/链下哈希不一致）

![SQLite篡改告警弹窗](docs/screenshots/scenario3_sqlite_tamper_alert.png)

### 4. 联盟链全流程不可篡改操作审计日志

![全流程链上审计日志](docs/screenshots/scenario4_audit_logs.png)

---

## 核心 API 接口一览

```text
/api/auth
  POST /login                      # SQLite 用户账号登录
  POST /register                   # SQLite 新账号注册
  GET  /users                      # 按角色查询账号列表

/api/hospital-a (Org1MSP)
  POST /records                    # 录入病历（原文算 SHA-256 上链 + AES-256-CTR 加密入 SQLite）
  GET  /records                    # 查询链上病历元数据列表
  GET  /records/:id                # 查看本院病历原文（含哈希完整性校验）
  GET  /blocks                     # 分页查询区块浏览器数据

/api/patient (Org2MSP)
  GET  /records                    # 查询患者本人名下病历与跨院授权状态
  GET  /records/:id                # 患者查看本人完整病历原文
  POST /records/:id/grant          # 授权医院乙调阅指定病历
  POST /records/:id/revoke         # 撤销医院乙的病历调阅授权
  GET  /blocks                     # 分页查询区块浏览器数据

/api/hospital-b (Org3MSP)
  GET  /records                    # 检索联盟链跨院病历索引列表
  POST /records/:id/access         # 跨院调阅：链上验权 -> SQLite 解密 -> SHA-256 重算比对
  GET  /blocks                     # 分页查询区块浏览器数据

/api/audit
  GET  /logs                       # 查询链上全流程操作审计日志
  GET  /blocks                     # 分页查询区块浏览器数据
```
