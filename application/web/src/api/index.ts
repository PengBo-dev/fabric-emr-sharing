import request from '../utils/request';
import type {
  AuditLogItem,
  AuthResponse,
  BlockQueryResult,
  MedicalRecordPageResult,
  UserAccount,
  VerifiedRecordDetail,
} from '../types';

// 用户认证接口（SQLite users 表 + HS256 JWT）
export const authApi = {
  login: (data: { username: string; password: string; role?: string }) =>
    request.post<never, AuthResponse>('/auth/login', data),

  register: (data: {
    username: string;
    password: string;
    realName: string;
    role: 'PATIENT';
  }) => request.post<never, AuthResponse>('/auth/register', data),

  me: () => request.get<never, UserAccount>('/auth/me'),

  listPatients: () => request.get<never, UserAccount[]>('/auth/patients'),
};

// 医院甲接口（Org1MSP：病历登记上链 + SQLite AES-256-GCM 加密存储）
export const hospitalAApi = {
  createRecord: (data: {
    id?: string;
    patientId: string;
    department: string;
    diagnosisTitle: string;
    content: string;
  }) => request.post<never, { id: string; contentHash: string; cipherAlgo: string }>('/hospital-a/records', data),

  listRecords: (params: { pageSize?: number; bookmark?: string; patientId?: string; authFilter?: string }) =>
    request.get<never, MedicalRecordPageResult>('/hospital-a/records', { params }),

  viewRecord: (id: string) =>
    request.get<never, VerifiedRecordDetail>(`/hospital-a/records/${id}`),

  getBlockList: (params: { pageSize?: number; pageNum?: number }) =>
    request.get<never, BlockQueryResult>('/hospital-a/blocks', { params }),
};

// 患者端接口（Org2MSP：本人病历查看、限时授权与撤权）
export const patientApi = {
  listRecords: (params: { pageSize?: number; bookmark?: string; authFilter?: string }) =>
    request.get<never, MedicalRecordPageResult>('/patient/records', { params }),

  viewRecord: (id: string) =>
    request.get<never, VerifiedRecordDetail>(`/patient/records/${id}`),

  grantAccess: (id: string, data: { durationMinutes: number }) =>
    request.post<never, void>(`/patient/records/${id}/grant`, data),

  revokeAccess: (id: string) =>
    request.post<never, void>(`/patient/records/${id}/revoke`),

  getBlockList: (params: { pageSize?: number; pageNum?: number }) =>
    request.get<never, BlockQueryResult>('/patient/blocks', { params }),
};

// 医院乙接口（Org3MSP：脱敏索引检索、三步原子验权与链下解密比对）
export const hospitalBApi = {
  listRecords: (params: { pageSize?: number; bookmark?: string; patientId?: string; authFilter?: string }) =>
    request.get<never, MedicalRecordPageResult>('/hospital-b/records', { params }),

  accessRecord: (id: string) =>
    request.post<never, VerifiedRecordDetail>(`/hospital-b/records/${id}/access`),

  getBlockList: (params: { pageSize?: number; pageNum?: number }) =>
    request.get<never, BlockQueryResult>('/hospital-b/blocks', { params }),
};

// 链上全流程审计日志接口
export const auditApi = {
  listLogs: (params?: { recordId?: string; action?: string }) =>
    request.get<never, AuditLogItem[]>('/audit/logs', { params }),

  getBlockList: (params: { pageSize?: number; pageNum?: number }) =>
    request.get<never, BlockQueryResult>('/audit/blocks', { params }),
};
