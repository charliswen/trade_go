import crypto from 'node:crypto';
import path from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// 仅在本地 vite dev 生效：模拟 platform_admin 网关签名头转发至本地 admin_api（127.0.0.1:18090）。
// 生产构建不会包含此逻辑，线上流量由 platform_admin 网关统一验签注入。
const DEV_API_TARGET = process.env.VITE_ADMIN_API_TARGET || 'http://127.0.0.1:18090';
const DEV_SIGN_KEY = process.env.VITE_DEV_GATEWAY_KEY || 'dev-only-change-me-32-bytes-minimum-key!';
const DEV_KEY_VER = process.env.VITE_DEV_GATEWAY_KEY_VER || 'v1';

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: DEV_API_TARGET,
        changeOrigin: true,
        rewrite: (p) => p.replace(/^\/api/, ''),
        configure: (proxy) => {
          proxy.on('proxyReq', (proxyReq, req) => {
            const rawPath = (req.url || '/').replace(/^\/api/, '') || '/';
            const pathname = rawPath.split('?')[0];
            const method = (req.method || 'GET').toUpperCase();
            const ts = String(Math.floor(Date.now() / 1000));
            const bizDomain = 'acquiring';
            const accountId = '1';
            const isSuper = 'true';
            const permsCsv = '';
            const clientIp = '127.0.0.1';
            const permsDigest = crypto.createHash('sha256').update(permsCsv).digest('hex');
            const canonical = [
              ts,
              DEV_KEY_VER,
              bizDomain,
              method,
              pathname,
              accountId,
              isSuper,
              permsDigest,
              clientIp,
            ].join('\n');
            const sig = crypto.createHmac('sha256', DEV_SIGN_KEY).update(canonical).digest('hex');

            proxyReq.setHeader('X-Gateway-Biz-Domain', bizDomain);
            proxyReq.setHeader('X-Admin-Account-Id', accountId);
            proxyReq.setHeader('X-Admin-Login-Name', 'local_admin');
            proxyReq.setHeader('X-Admin-Display-Name', encodeURIComponent('本地超管'));
            proxyReq.setHeader('X-Admin-Is-Super', isSuper);
            proxyReq.setHeader('X-Admin-Permissions', permsCsv);
            proxyReq.setHeader('X-Admin-Permissions-Digest', permsDigest);
            proxyReq.setHeader('X-Client-IP', clientIp);
            proxyReq.setHeader('X-Gateway-Timestamp', ts);
            proxyReq.setHeader('X-Gateway-Key-Version', DEV_KEY_VER);
            proxyReq.setHeader('X-Gateway-Signature', sig);
          });
        },
      },
    },
  },
});
