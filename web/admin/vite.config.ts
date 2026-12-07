import path from 'node:path';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type ProxyOptions } from 'vite';

// 本地开发与预览统一经 platform_admin 网关同源代理（/admin-api/*），不再在 Vite 中伪造签名头。
const PLATFORM_ADMIN_TARGET = process.env.VITE_PLATFORM_ADMIN_TARGET || 'http://127.0.0.1:18087';

const proxy: Record<string, ProxyOptions> = {
  '^/admin-api/': {
    target: PLATFORM_ADMIN_TARGET,
    changeOrigin: false,
    rewrite: (p) => p.slice('/admin-api'.length),
    configure: (proxyServer) => {
      proxyServer.on('proxyReq', (proxyReq, req) => {
        const address = req.socket.remoteAddress;
        if (address) {
          proxyReq.setHeader('X-Forwarded-For', address);
        } else {
          proxyReq.removeHeader('X-Forwarded-For');
        }
      });
    },
  },
};

export default defineConfig({
  base: process.env.VITE_BASE_PATH || '/acquiring/',
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    host: '127.0.0.1',
    port: 5173,
    strictPort: true,
    proxy,
  },
  preview: {
    host: '127.0.0.1',
    port: 4173,
    strictPort: true,
    proxy,
  },
});
