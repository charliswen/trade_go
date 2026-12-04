// 极简原生 fetch 封装：统一解析 trade_go 后端的 errx 错误响应结构，零第三方 HTTP 依赖。

export interface ApiErrorBody {
  code?: string;
  message?: string;
  trace_id?: string;
}

export class ApiError extends Error {
  status: number;
  code: string;
  traceId: string;

  constructor(status: number, message: string, code = '', traceId = '') {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.traceId = traceId;
  }
}

export interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'DELETE';
  query?: Record<string, string | number | boolean | undefined | null>;
  body?: unknown;
  headers?: Record<string, string>;
  signal?: AbortSignal;
}

export function createHttpClient(baseURL: string) {
  const normalizedBase = baseURL.replace(/\/+$/, '');

  return async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
    const method = opts.method ?? 'GET';
    let url = `${normalizedBase}${path.startsWith('/') ? path : `/${path}`}`;

    if (opts.query) {
      const params = new URLSearchParams();
      for (const [k, v] of Object.entries(opts.query)) {
        if (v !== undefined && v !== null && v !== '') {
          params.set(k, String(v));
        }
      }
      const qs = params.toString();
      if (qs) {
        url += (url.includes('?') ? '&' : '?') + qs;
      }
    }

    const headers: Record<string, string> = {
      Accept: 'application/json',
      ...opts.headers,
    };
    let payload: BodyInit | undefined;
    if (opts.body !== undefined) {
      headers['Content-Type'] = 'application/json';
      payload = JSON.stringify(opts.body);
    }

    const res = await fetch(url, {
      method,
      headers,
      body: payload,
      credentials: 'include',
      signal: opts.signal,
    });

    const text = await res.text();
    let parsed: unknown = undefined;
    if (text) {
      try {
        parsed = JSON.parse(text);
      } catch {
        parsed = text;
      }
    }

    if (!res.ok) {
      const errObj = (typeof parsed === 'object' && parsed !== null ? parsed : {}) as ApiErrorBody;
      const msg = errObj.message || (typeof parsed === 'string' && parsed) || `HTTP ${res.status}`;
      throw new ApiError(res.status, msg, errObj.code ?? '', errObj.trace_id ?? '');
    }

    return parsed as T;
  };
}
