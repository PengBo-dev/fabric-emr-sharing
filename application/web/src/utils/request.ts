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
