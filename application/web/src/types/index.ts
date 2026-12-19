// API 响应基础结构
export interface ApiResponse<T> {
  code: number;
  message: string;
  data: T;
}

// 区块数据类型
export interface BlockData {
  block_num: number;
  block_hash: string;
  data_hash: string;
  prev_hash: string;
  tx_count: number;
  save_time: string;
}

// 区块查询结果类型
export interface BlockQueryResult {
  blocks: BlockData[];
  total: number;
  page_size: number;
  page_num: number;
  has_more: boolean;
}

// 分页查询结果
export interface PageResult<T> {
  bookmark: string;
  fetchedRecordsCount: number;
  records: T[];
  recordsCount: number;
}

// SQLite 用户账号信息
export interface UserAccount {
  id: number;
  username: string;
  realName: string;
  role: 'HOSPITAL_A' | 'PATIENT' | 'HOSPITAL_B';
  orgMsp: string;
  department: string;
  patientCode?: string;
  createdAt: string;
}

// 登录或注册返回的凭证与用户信息
export interface AuthResponse {
  token: string;
  user: UserAccount;
}

export type HospitalBAuthStatus = 'NONE' | 'GRANTED' | 'REVOKED' | 'EXPIRED';

// 链上电子病历脱敏元数据（列表按角色按需补充链下解密摘要）
export interface MedicalRecordMeta {
  id: string;
  patientId: string;
  patientCode?: string;
  patientMasked: string;
  patientName: string;
  department: string;
  diagnosisTitle: string;
  contentHash: string;
  sourceHospital: string;
  sourceOrgMsp: string;
  doctorId: string;
  doctorName: string;
  authorizedHospitals: string[];
  hospitalBAuthStatus: HospitalBAuthStatus;
  hospitalBExpiresAt?: string;
  integrityOk?: boolean;
  lastTxId: string;
  createTime: string;
  updateTime: string;
}

export type MedicalRecordPageResult = PageResult<MedicalRecordMeta>;

// 解密并哈希核验通过后的完整病历详情
export interface VerifiedRecordDetail {
  verified: boolean;
  record: MedicalRecordMeta;
  content: string;
  onChainHash: string;
  calculatedHash: string;
  cipherAlgo: string;
  accessTxId?: string;
}

// 链上越权/撤权/过期拦截详情
export interface AccessDeniedPayload {
  recordId: string;
  authStatus: string;
  expiresAt?: string;
  reason: string;
  auditTxId?: string;
  deduplicated?: boolean;
}

// 链下 SQLite 篡改告警详情
export interface DataTamperedPayload {
  recordId: string;
  patientName: string;
  diagnosisTitle: string;
  sourceHospital: string;
  expectedHash: string;
  actualHash: string;
  corruptedRaw: boolean;
  auditTxId?: string;
  alertDeduplicated?: boolean;
  alertPersistError?: string;
  reason: string;
}

// 链上操作审计日志
export interface AuditLogItem {
  logId: string;
  txId: string;
  recordId: string;
  patientId?: string;
  action:
    | 'REGISTER_RECORD'
    | 'GRANT_ACCESS'
    | 'REVOKE_ACCESS'
    | 'ACCESS_VIEW'
    | 'ACCESS_DENIED'
    | 'TAMPER_DETECTED';
  operatorOrg: string;
  operatorRole: string;
  operatorId: string;
  operatorName: string;
  result: 'SUCCESS' | 'DENIED' | 'ALERT';
  detail: string;
  timestamp: string;
  sortNano: number;
}
