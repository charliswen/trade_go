export interface CountryOption {
  code: string;
  label: string;
}

export const COUNTRY_OPTIONS: readonly CountryOption[] = [
  { code: 'BR', label: 'BR - 巴西' },
  { code: 'MX', label: 'MX - 墨西哥' },
  { code: 'CO', label: 'CO - 哥伦比亚' },
  { code: 'CL', label: 'CL - 智利' },
  { code: 'PE', label: 'PE - 秘鲁' },
  { code: 'AR', label: 'AR - 阿根廷' },
  { code: 'EC', label: 'EC - 厄瓜多尔' },
  { code: 'UY', label: 'UY - 乌拉圭' },
  { code: 'PY', label: 'PY - 巴拉圭' },
  { code: 'BO', label: 'BO - 玻利维亚' },
  { code: 'CR', label: 'CR - 哥斯达黎加' },
  { code: 'PA', label: 'PA - 巴拿马' },
  { code: 'DO', label: 'DO - 多米尼加' },
  { code: 'US', label: 'US - 美国' },
  { code: 'CA', label: 'CA - 加拿大' },
  { code: 'GB', label: 'GB - 英国' },
  { code: 'DE', label: 'DE - 德国' },
  { code: 'FR', label: 'FR - 法国' },
  { code: 'ES', label: 'ES - 西班牙' },
  { code: 'IT', label: 'IT - 意大利' },
  { code: 'NL', label: 'NL - 荷兰' },
  { code: 'PT', label: 'PT - 葡萄牙' },
  { code: 'BE', label: 'BE - 比利时' },
  { code: 'CH', label: 'CH - 瑞士' },
  { code: 'AT', label: 'AT - 奥地利' },
  { code: 'SE', label: 'SE - 瑞典' },
  { code: 'NO', label: 'NO - 挪威' },
  { code: 'DK', label: 'DK - 丹麦' },
  { code: 'FI', label: 'FI - 芬兰' },
  { code: 'PL', label: 'PL - 波兰' },
  { code: 'CZ', label: 'CZ - 捷克' },
  { code: 'IE', label: 'IE - 爱尔兰' },
  { code: 'GR', label: 'GR - 希腊' },
  { code: 'RO', label: 'RO - 罗马尼亚' },
  { code: 'TR', label: 'TR - 土耳其' },
  { code: 'SG', label: 'SG - 新加坡' },
  { code: 'HK', label: 'HK - 中国香港' },
  { code: 'CN', label: 'CN - 中国' },
  { code: 'TW', label: 'TW - 中国台湾' },
  { code: 'JP', label: 'JP - 日本' },
  { code: 'KR', label: 'KR - 韩国' },
  { code: 'MY', label: 'MY - 马来西亚' },
  { code: 'TH', label: 'TH - 泰国' },
  { code: 'ID', label: 'ID - 印度尼西亚' },
  { code: 'VN', label: 'VN - 越南' },
  { code: 'PH', label: 'PH - 菲律宾' },
  { code: 'IN', label: 'IN - 印度' },
  { code: 'PK', label: 'PK - 巴基斯坦' },
  { code: 'BD', label: 'BD - 孟加拉国' },
  { code: 'AU', label: 'AU - 澳大利亚' },
  { code: 'NZ', label: 'NZ - 新西兰' },
  { code: 'AE', label: 'AE - 阿联酋' },
  { code: 'SA', label: 'SA - 沙特阿拉伯' },
  { code: 'NG', label: 'NG - 尼日利亚' },
  { code: 'ZA', label: 'ZA - 南非' },
  { code: 'EG', label: 'EG - 埃及' },
  { code: 'KE', label: 'KE - 肯尼亚' },
  { code: 'GH', label: 'GH - 加纳' },
];

const COUNTRY_LABEL_MAP = new Map(COUNTRY_OPTIONS.map((c) => [c.code, c.label]));

export function formatCountryLabel(code: string): string {
  const norm = code.trim().toUpperCase();
  if (norm === 'EU') return 'EU - 欧盟';
  return COUNTRY_LABEL_MAP.get(norm) ?? norm;
}
