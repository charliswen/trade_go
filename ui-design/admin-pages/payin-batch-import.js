// 代收售后批量导入公共工具（支持退款 / 预拒付 / 正式拒付 CSV 文件上传、粘贴解析、模板下载与逐行预校验）

window.tradegoBatchImport = {
  // 解析 CSV / TSV 文本为二维字符串数组（支持双引号转义与逗号/制表符自动识别）
  parseTable(rawText) {
    const text = String(rawText || '').replace(/^\uFEFF/, '').trim();
    if (!text) return [];
    const lines = text.split(/\r?\n/).map((l) => l.trim()).filter(Boolean);
    if (!lines.length) return [];
    const sep = lines[0].includes('\t') && !lines[0].includes(',') ? '\t' : ',';
    return lines.map((line) => {
      const cells = [];
      let cur = '';
      let inQ = false;
      for (let i = 0; i < line.length; i++) {
        const ch = line[i];
        if (ch === '"') {
          if (inQ && line[i + 1] === '"') {
            cur += '"';
            i++;
          } else {
            inQ = !inQ;
          }
        } else if (ch === sep && !inQ) {
          cells.push(cur.trim());
          cur = '';
        } else {
          cur += ch;
        }
      }
      cells.push(cur.trim());
      return cells;
    });
  },

  // 判断首行是否为表头（包含中文或典型英文字段名）
  looksLikeHeader(row) {
    if (!row || !row.length) return false;
    const joined = row.join(' ').toLowerCase();
    return /单号|金额|原因|卡组|案件|order_no|case_no|amount|reason/.test(joined);
  },

  // 触发 UTF-8 BOM CSV 模板下载
  downloadTemplate(filename, headers, sampleRows) {
    const csv = '\uFEFF' + [headers, ...sampleRows]
      .map((r) => r.map((v) => `"${String(v ?? '').replace(/"/g, '""')}"`).join(','))
      .join('\n');
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([csv], { type: 'text/csv;charset=utf-8' }));
    a.download = filename;
    a.click();
  },

  // 读取用户选择的 CSV / TXT 文件内容
  readFile(file, onDone) {
    if (!file) return;
    const reader = new FileReader();
    reader.onload = (ev) => onDone(String(ev.target.result || ''));
    reader.readAsText(file, 'utf-8');
  },

  // HTML 转义，防止 CSV 内容注入 DOM
  esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({
      '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
    }[c]));
  },
};
