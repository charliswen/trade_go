import crypto from 'node:crypto';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig, type Plugin } from 'vite';

const CHECKOUT_CSP_POLICY =
  "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self' https:;";

/**
 * pciSriAndInventoryPlugin 落实 PCI DSS v4.0.1 Req 6.4.3 & Req 11.6.1：
 * 1. 构建期为所有产出的 JS/CSS 资源计算 SHA-384 子资源完整性哈希（SRI）；
 * 2. 自动为 dist/index.html 中的 <script> 与 <link rel="stylesheet"> 注入 integrity & crossorigin 属性；
 * 3. 输出 dist/script-inventory.json 资产清单（含路径、SHA-384、大小与业务用途），供发版审批与 Canary 篡改监控比对。
 */
function pciSriAndInventoryPlugin(): Plugin {
  return {
    name: 'tradego-pci-sri-inventory',
    apply: 'build',
    enforce: 'post',
    generateBundle(_, bundle) {
      const hashByPath = new Map<string, string>();
      const inventory: Array<{
        file: string;
        kind: 'script' | 'stylesheet';
        sha384: string;
        bytes: number;
        purpose: string;
        authorized_by: string;
      }> = [];

      for (const [fileName, item] of Object.entries(bundle)) {
        if (item.type !== 'chunk' && item.type !== 'asset') continue;
        const isJS = fileName.endsWith('.js') || fileName.endsWith('.mjs');
        const isCSS = fileName.endsWith('.css');
        if (!isJS && !isCSS) continue;

        const raw =
          item.type === 'chunk'
            ? Buffer.from(item.code, 'utf8')
            : typeof item.source === 'string'
              ? Buffer.from(item.source, 'utf8')
              : Buffer.from(item.source);
        const digest = crypto.createHash('sha384').update(raw).digest('base64');
        const sri = `sha384-${digest}`;
        hashByPath.set('/' + fileName, sri);
        hashByPath.set(fileName, sri);

        inventory.push({
          file: fileName,
          kind: isJS ? 'script' : 'stylesheet',
          sha384: sri,
          bytes: raw.byteLength,
          purpose: isJS
            ? 'TradeGo PCI-compliant hosted checkout redirect shell (zero card PAN/CVV form)'
            : 'TradeGo checkout stylesheet built from DESIGN.md tokens',
          authorized_by: 'CI Release Approval (PCI DSS v4.0.1 Req 6.4.3)',
        });
      }

      const htmlAsset = bundle['index.html'];
      if (htmlAsset && htmlAsset.type === 'asset' && typeof htmlAsset.source === 'string') {
        let html = htmlAsset.source;
        html = html.replace(
          /<script\b([^>]*?)\bsrc="([^"]+)"([^>]*)>/g,
          (full, pre: string, src: string, post: string) => {
            const sri = hashByPath.get(src) ?? hashByPath.get(src.replace(/^\.\//, ''));
            if (!sri || full.includes('integrity=')) return full;
            const cross = full.includes('crossorigin') ? '' : ' crossorigin="anonymous"';
            return `<script${pre}src="${src}" integrity="${sri}"${cross}${post}>`;
          },
        );
        html = html.replace(
          /<link\b([^>]*?)\brel="stylesheet"([^>]*?)\bhref="([^"]+)"([^>]*)>/g,
          (full, pre: string, mid: string, href: string, post: string) => {
            const sri = hashByPath.get(href) ?? hashByPath.get(href.replace(/^\.\//, ''));
            if (!sri || full.includes('integrity=')) return full;
            const cross = full.includes('crossorigin') ? '' : ' crossorigin="anonymous"';
            return `<link${pre}rel="stylesheet"${mid}href="${href}" integrity="${sri}"${cross}${post}>`;
          },
        );
        htmlAsset.source = html;
      }

      this.emitFile({
        type: 'asset',
        fileName: 'script-inventory.json',
        source: JSON.stringify(
          {
            schema_version: '1.0',
            pci_requirement: 'PCI DSS v4.0.1 Req 6.4.3 & Req 11.6.1',
            csp_policy: CHECKOUT_CSP_POLICY,
            generated_at: new Date().toISOString(),
            assets: inventory.sort((a, b) => a.file.localeCompare(b.file)),
          },
          null,
          2,
        ),
      });
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), pciSriAndInventoryPlugin()],
  server: {
    port: 5175,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: true,
      },
    },
  },
});
