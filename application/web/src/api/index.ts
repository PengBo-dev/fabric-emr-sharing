import request from '../utils/request';
import type {
  AuditLogItem,
  BlockQueryResult,
  MedicalRecordPageResult,
  UserAccount,
  VerifiedRecordDetail,
} from '../types';

// 用户认证接口（SQLite users 表）
export const authApi = {
  login: (data: { username: string; password: string; role?: string }) =>
    request.post<never, UserAccount>('/auth/login', data),

  register: (data: {
    username: string;
    password: string;
    realName: string;
    role: 'HOSPITAL_A' | 'PATIENT' | 'HOSPITAL_B';
    department?: string;
  }) => request.post<never, UserAccount>('/auth/register', data),

  listUsers: (role?: string) =>
    request.get<never, UserAccount[]>('/auth/users', { params: { role } }),
};

// 医院甲接口（Org1MSP：病历登记上链 + SQLite 加密存储）
export const hospitalAApi = {
  createRecord: (data: {
    id?: string;
    patientId: string;
    patientName: string;
    department: string;
    diagnosisTitle: string;
    content: string;
    doctorId: string;
    doctorName: string;
  }) => request.post<never, { id: string; contentHash: string; cipherAlgo: string }>('/hospital-a/records', data),

  listRecords: (params: { pageSize?: number; bookmark?: string; patientId?: string; authFilter?: string }) =>
    request.get<never, MedicalRecordPageResult>('/hospital-a/records', { params }),

  viewRecord: (id: string, params?: { doctorId?: string; doctorName?: string }) =>
    request.get<never, VerifiedRecordDetail>(`/hospital-a/records/${id}`, { params }),

  getBlockList: (params: { pageSize?: number; pageNum?: number }) =>
    request.get<never, BlockQueryResult>('/hospital-a/blocks', { params }),
};

// 患者端接口（Org2MSP：查看名下病历、向医院乙授权与撤权）
export const patientApi = {
  listRecords: (params: { pageSize?: number; bookmark?: string; patientId?: string; authFilter?: string }) =>
    request.get<never, MedicalRecordPageResult>('/patient/records', { params }),

  viewRecord: (id: string, params: { patientId: string; patientName?: string }) =>
    request.get<never, VerifiedRecordDetail>(`/patient/records/${id}`, { params }),

  grantAccess: (id: string, data: { patientId: string; patientName: string }) =>
    request.post<never, void>(`/patient/records/${id}/grant`, data),

  revokeAccess: (id: string, data: { patientId: string; patientName: string }) =>
    request.post<never, void>(`/patient/records/${id}/revoke`, data),

  getBlockList: (params: { pageSize?: number; pageNum?: number }) =>
    request.get<never, BlockQueryResult>('/patient/blocks', { params }),
};

// 医院乙接口（Org3MSP：检索病历索引、链上验权与链下解密哈希比对调阅）
export const hospitalBApi = {
  listRecords: (params: { pageSize?: number; bookmark?: string; patientId?: string; authFilter?: string }) =>
    request.get<never, MedicalRecordPageResult>('/hospital-b/records', { params }),

  accessRecord: (id: string, data: { doctorId: string; doctorName: string }) =>
    request.post<never, VerifiedRecordDetail>(`/hospital-b/records/${id}/access`, data),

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
