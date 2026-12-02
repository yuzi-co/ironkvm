import axios, { AxiosInstance, AxiosRequestConfig } from 'axios';

import { notifyAuthExpired } from '@/lib/auth-events.ts';
import { getBaseUrl } from '@/lib/service.ts';

// What every route answers: code 0 is success, and msg says why otherwise.
export type Reply<T = any> = {
  code: number;
  msg: string;
  data: T;
};

class Http {
  private instance: AxiosInstance;

  constructor() {
    const baseURL = getBaseUrl('http');
    const withCredentials = (import.meta.env.VITE_WITH_CREDENTIALS as string) !== 'false';

    this.instance = axios.create({
      baseURL,
      withCredentials,
      timeout: 60 * 1000
    });

    this.setInterceptors();
  }

  private setInterceptors() {
    this.instance.interceptors.request.use((config) => {
      if (config.headers) {
        config.headers.Accept = 'application/json';
      }

      return config;
    });

    this.instance.interceptors.response.use(
      (response) => {
        return response.data;
      },
      (error) => {
        console.log(error);
        const code = error.response?.status;
        if (code === 401) {
          notifyAuthExpired();
        }
        return Promise.reject(error);
      }
    );
  }

  public get<T = any>(url: string, params?: any): Promise<Reply<T>> {
    return this.instance.request({
      method: 'get',
      url,
      params
    });
  }

  public post<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<Reply<T>> {
    return this.instance.request({
      method: 'post',
      url,
      data,
      ...config
    });
  }

  public delete<T = any>(url: string, data?: any): Promise<Reply<T>> {
    return this.instance.request({
      method: 'delete',
      url,
      data
    });
  }

  public request(config: AxiosRequestConfig): Promise<Reply> {
    return this.instance.request(config);
  }
}

export const http = new Http();
