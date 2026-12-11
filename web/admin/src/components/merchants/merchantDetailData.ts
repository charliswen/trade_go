import {
  adminApi,
  type FinanceAccountInfo,
  type FinanceAccountPolicyInfo,
  type GetMerchantResp,
  type MerchantGroupInfo,
  type MerchantInfo,
} from '@/lib/api';
import { mergeSettlementPolicy, type CurrencyConfigs } from './merchantDetailView';

export interface MerchantFunds {
  accounts?: FinanceAccountInfo[];
  policies: Record<string, FinanceAccountPolicyInfo | null>;
  notice?: string;
}

export const errorMessage = (err: unknown, fallback: string) => err instanceof Error ? err.message : fallback;

const ownerType = (merchant: MerchantInfo) => merchant.merchant_type === 1 ? 2 : 1;
const mainAccount = (account: FinanceAccountInfo) => !account.account_sub_type || account.account_sub_type === 'MAIN';

export function detailCurrencies(detail: GetMerchantResp): string[] {
  return detail.currencies ?? detail.merchant?.currencies ??
    (detail.currency_permissions ?? detail.merchant?.currency_permissions ?? []).map(({ currency }) => currency);
}

async function listAccounts(merchant: MerchantInfo) {
  const first = await adminApi.listFinanceAccounts({
    page: 1, page_size: 50, owner_type: ownerType(merchant), owner_id: merchant.id,
  });
  const accounts = [...(first.items ?? [])];
  const pages = Math.ceil((first.total ?? accounts.length) / 50);
  for (let page = 2; page <= pages; page++) {
    const result = await adminApi.listFinanceAccounts({
      page, page_size: 50, owner_type: ownerType(merchant), owner_id: merchant.id,
    });
    accounts.push(...(result.items ?? []));
  }
  return accounts;
}

async function readPolicy(accountId: number) {
  const result = await adminApi.getFinanceAccountPolicy(accountId);
  if (result.exists && !result.policy) throw new Error('账务服务未返回已存在的策略');
  return result.policy ?? null;
}

export async function loadMerchantFunds(merchant: MerchantInfo): Promise<MerchantFunds> {
  try {
    const accounts = await listAccounts(merchant);
    const policies: MerchantFunds['policies'] = {};
    const unavailable: string[] = [];
    await Promise.all(accounts.filter(mainAccount).map(async (account) => {
      try {
        policies[account.currency] = await readPolicy(account.id);
      } catch {
        unavailable.push(account.currency);
      }
    }));
    return { accounts, policies, notice: unavailable.length ? `无法读取 ${unavailable.sort().join('、')} 的结算策略，刷新后可编辑。` : undefined };
  } catch (err) {
    return { policies: {}, notice: `无法查询该商户的账务账户和结算策略。 ${errorMessage(err, '请稍后重试。')}` };
  }
}

export async function listMerchantGroupOptions(): Promise<MerchantGroupInfo[]> {
  const pageSize = 100;
  const groups: MerchantGroupInfo[] = [];
  for (let page = 1; ; page++) {
    const result = await adminApi.listMerchantGroups({ page, page_size: pageSize });
    const items = result.items ?? [];
    groups.push(...items);
    if (!items.length || groups.length >= (result.total ?? groups.length)) return groups;
  }
}

export function unknownSettlementCurrencies(funds: MerchantFunds, currencies: readonly string[]): string[] {
  if (!funds.accounts) return [...currencies];
  return funds.accounts.filter((a) => mainAccount(a) && currencies.includes(a.currency) && !Object.hasOwn(funds.policies, a.currency)).map((a) => a.currency);
}

export async function saveMerchantPolicies(
  merchant: MerchantInfo,
  configs: CurrencyConfigs,
  edited: ReadonlySet<string>,
): Promise<{ problems: string[]; failed: string[] }> {
  // 账务列表可能已经变化，提交前按最新的主账户关联策略。
  let accounts: FinanceAccountInfo[];
  try {
    accounts = await listAccounts(merchant);
  } catch (err) {
    return { problems: [`结算策略未保存：${errorMessage(err, '无法查询账务账户')}`], failed: Object.keys(configs) };
  }

  const results = await Promise.all(Object.values(configs).map(async ({ permission: { currency }, settlement }) => {
    try {
      let account = accounts.find((a) => mainAccount(a) && a.currency === currency);
      if (!account) {
        const result = await adminApi.ensureFinanceAccount({ owner_type: ownerType(merchant), owner_id: merchant.id, currency });
        if (!result.account) throw new Error('账务服务未返回新账户');
        account = result.account;
      }
      // 即使刚建户也要读取策略：幂等开户可能返回并发创建的既有账户。
      const current = await readPolicy(account.id);
      if (current && !edited.has(currency)) return undefined;
      await adminApi.upsertFinanceAccountPolicy(account.id, mergeSettlementPolicy(current ?? undefined, settlement));
    } catch (err) {
      return { currency, message: `${currency} 结算策略未保存：${errorMessage(err, '账务操作失败')}` };
    }
  }));
  const failures = results.filter((result) => result !== undefined);
  return { problems: failures.map(({ message }) => message), failed: failures.map(({ currency }) => currency) };
}
