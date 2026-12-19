import axios from 'axios';
import type { ApiResponse } from '../types';

export interface ApiError extends Error {
  code?: number;
  data?: any;
  httpStatus?: number;
}

const request = axios.create({
  baseURL: '/api',
  timeout: 25000,
});

function resolveTokenKeyForUrl(url: string): string | null {
  if (url.startsWith('/hospital-a') || url.startsWith('/auth/users') || url.startsWith('/auth/patients')) {
    return 'emr_token_HOSPITAL_A';
  }
  if (url.startsWith('/patient')) {
    return 'emr_token_PATIENT';
  }
  if (url.startsWith('/hospital-b')) {
    return 'emr_token_HOSPITAL_B';
  }
  if (url.startsWith('/audit') || url.startsWith('/auth/me')) {
    return 'emr_active_token';
  }
  return null;
}

function getTokenForUrl(url: string): string | null {
  const key = resolveTokenKeyForUrl(url);
  if (!key) return null;
  if (key === 'emr_active_token') {
    return (
      sessionStorage.getItem('emr_active_token') ||
      sessionStorage.getItem('emr_token_HOSPITAL_A') ||
      sessionStorage.getItem('emr_token_PATIENT') ||
      sessionStorage.getItem('emr_token_HOSPITAL_B')
    );
  }
  return sessionStorage.getItem(key);
}

request.interceptors.request.use((config) => {
  const url = config.url || '';
  const token = getTokenForUrl(url);
  if (token) {
    config.headers = config.headers || {};
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

function buildApiError(message: string, code?: number, data?: any, httpStatus?: number): ApiError {
  const err = new Error(message) as ApiError;
  err.code = code;
  err.data = data;
  err.httpStatus = httpStatus;
  return err;
}

// 响应拦截器：保留业务错误码（如 403 越权拦截、4091 数据篡改告警）及附加比对数据
request.interceptors.response.use(
  (response) => {
    const res = response.data as ApiResponse<any>;
    if (res.code === 200) {
      return res.data;
    }
    return Promise.reject(buildApiError(res.message || '请求失败', res.code, res.data, response.status));
  },
  (error) => {
    if (error.response) {
      const url = error.config?.url || '';
      if (error.response.status === 401 && !url.startsWith('/auth/login')) {
        const key = resolveTokenKeyForUrl(url);
        if (key) {
          sessionStorage.removeItem(key);
        }
      }
      const res = error.response.data as ApiResponse<any>;
      return Promise.reject(
        buildApiError(
          res?.message || '服务器请求异常',
          res?.code ?? error.response.status,
          res?.data,
          error.response.status
        )
      );
    }
    if (error.code === 'ECONNABORTED') {
      return Promise.reject(buildApiError('区块链交易请求超时，请稍后重试'));
    }
    if (!window.navigator.onLine) {
      return Promise.reject(buildApiError('网络连接已断开，请检查网络'));
    }
    return Promise.reject(buildApiError(error.message || '请求失败'));
  }
);

export default request;
