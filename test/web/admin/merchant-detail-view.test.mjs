import assert from 'node:assert/strict';
import test from 'node:test';
import {
  copyCurrencyConfig,
  decodeSettlementCycle,
  encodeSettlementCycle,
  kybReviewPayload,
  kybSummary,
  mergeSettlementPolicy,
  settlementPreview,
  syncCurrencyConfigs,
  validateSettlement,
} from '../../../web/admin/src/components/merchants/merchantDetailView.ts';

test('KYB summary pairs registration and tax IDs and prefers the named contact', () => {
  assert.deepEqual(kybSummary({
    legal_name: 'Example Ltd',
    reg_no: 'REG-42',
    tax_id: 'TAX-16',
    contact_name: '李明',
    ubo_info: '[{"name":"张华"}]',
  }), { legalName: 'Example Ltd', registration: 'REG-42 / TAX-16', representative: '李明' });
});

test('KYB summary reads supported UBO names and ignores unusable data', () => {
  for (const [ubo_info, representative] of [
    ['[{"name":" 张华 "},{"full_name":"赵宁"},null,{"name":"张华"}]', '张华 / 赵宁'],
    ['{"legal_person":"李明"}', '李明'],
    ['{"name":" ","full_name":"陈萍"}', '陈萍'],
    ['{"name":123,"ubo_id":"UBO-1"}', '—'],
    ['"raw text"', '—'],
    ['not valid JSON', '—'],
  ]) {
    assert.deepEqual(kybSummary({ legal_name: '', tax_id: 'TAX-16', ubo_info }), {
      legalName: '—', registration: 'TAX-16', representative,
    });
  }
  assert.deepEqual(kybSummary(null), { legalName: '—', registration: '—', representative: '—' });
});

test('KYB approval sends only the target status, even with a prior opinion', () => {
  assert.deepEqual(kybReviewPayload(2, '此前意见'), { target_status: 2 });
});

test('KYB rejection requires a nonblank opinion and trims it before submitting', () => {
  assert.equal(kybReviewPayload(3, '   '), undefined);
  assert.deepEqual(kybReviewPayload(3, ' 请上传新执照 '), { target_status: 3, reject_reason: '请上传新执照' });
});

test('settlement cycles distinguish calendar, business and real-time days', () => {
  for (const [cycle, type, days] of [
    ['D0', 1, 0], ['D1', 1, 1], ['D365', 1, 365], ['T+1', 2, 1],
    ['T+2', 2, 2], ['T+3', 2, 3], ['T+0', 3, 0],
  ]) {
    const fields = { settle_cycle_type: type, settle_days: days };
    assert.deepEqual(decodeSettlementCycle(cycle), fields);
    assert.equal(encodeSettlementCycle(fields), cycle);
  }
  assert.equal(decodeSettlementCycle('D366'), undefined);
  assert.equal(decodeSettlementCycle('T+01'), undefined);
  assert.equal(encodeSettlementCycle({ settle_cycle_type: 2, settle_days: 0 }), 'T+0（工作日）');
  assert.deepEqual(decodeSettlementCycle('T+0（工作日）'), { settle_cycle_type: 2, settle_days: 0 });
});

const fallback = { payin_enabled: true, payout_enabled: false, withdraw_enabled: true };
const usd = { currency: 'USD', payin_enabled: false, payout_enabled: true, withdraw_enabled: false };
const existing = {
  settle_cycle_type: 2, settle_days: 2, settle_time: '13:15', settle_timezone: 'America/New_York',
  rolling_reserve_enabled: true, rolling_reserve_rate: '0.05', rolling_reserve_days: 90,
  rolling_reserve_cap: '50000.0001', fixed_reserve_target: '4500',
  fixed_reserve_auto_fill: true, advance_enabled: true, advance_limit: '2500.123',
  advance_auto_repay: false, warn_balance: '500', withdraw_fee_type: 3,
  withdraw_fee_rate: '0.02', withdraw_fee_fixed: '0.50', withdraw_fx_markup: '0.01', remark: 'retain',
};

test('currency sync keeps false switches, fills new currencies and deduplicates codes', () => {
  const configs = syncCurrencyConfigs([' usd ', 'USD', '', 'BRL'], {}, [usd], fallback, { USD: existing });
  assert.deepEqual(Object.keys(configs), ['USD', 'BRL']);
  assert.deepEqual(configs.USD.permission, usd);
  assert.deepEqual(configs.BRL.permission, { ...fallback, currency: 'BRL' });
  assert.equal(configs.USD.settlement.cycle, 'T+2');
  assert.equal(configs.BRL.settlement.cycle, 'T+1');
  const reduced = syncCurrencyConfigs(['BRL'], configs, [usd], fallback, { USD: existing });
  assert.deepEqual(Object.keys(reduced), ['BRL']);
  assert.equal(reduced.BRL, configs.BRL);
});

test('copy uses each destination code and leaves original configs unchanged', () => {
  const configs = syncCurrencyConfigs(['USD', 'BRL'], {}, [usd], fallback, { USD: existing });
  const copied = copyCurrencyConfig(configs, 'USD');
  assert.deepEqual(copied.BRL.permission, { ...usd, currency: 'BRL' });
  assert.deepEqual(copied.BRL.settlement, copied.USD.settlement);
  assert.notEqual(copied.BRL.settlement, copied.USD.settlement);
  assert.equal(configs.BRL.permission.payin_enabled, true);
  assert.equal(configs.BRL.settlement.cycle, 'T+1');
});

test('policy merge retains every unedited field and keeps decimal amounts as strings', () => {
  const { settlement } = syncCurrencyConfigs(['USD'], {}, [usd], fallback, { USD: existing }).USD;
  const payload = mergeSettlementPolicy(existing, {
    ...settlement, cycle: 'D0', rollingPercent: '10', rollingDays: '180', rollingCap: '0.00',
    fixedTarget: '9007199254740993.00001',
  });
  assert.deepEqual(payload, {
    ...existing, settle_cycle_type: 1, settle_days: 0, rolling_reserve_rate: '0.1',
    rolling_reserve_days: 180, rolling_reserve_cap: '0.00', fixed_reserve_target: '9007199254740993.00001',
  });
  assert.equal(mergeSettlementPolicy(existing, { ...settlement, rollingPercent: '0' }).rolling_reserve_enabled, false);
  assert.equal(mergeSettlementPolicy(undefined, settlement).settle_timezone, 'UTC');
});

test('validation rejects non-decimal, negative, fractional days and precision loss', () => {
  const draft = { cycle: 'T+0', rollingPercent: '100', rollingDays: '0', rollingCap: '0.00', fixedTarget: '99.12345000' };
  assert.equal(validateSettlement(draft), undefined);
  assert.match(validateSettlement({ ...draft, rollingPercent: '100.01' }), /比例/);
  assert.match(validateSettlement({ ...draft, rollingPercent: '0.0000001' }), /比例/);
  assert.match(validateSettlement({ ...draft, rollingDays: '1.5' }), /天数/);
  assert.match(validateSettlement({ ...draft, rollingDays: '3651' }), /天数/);
  assert.match(validateSettlement({ ...draft, rollingCap: '-0.10' }), /上限/);
  assert.match(validateSettlement({ ...draft, fixedTarget: '1e6' }), /固定/);
});

test('preview explains permissions, settlement, release, cap and precise fixed target', () => {
  const config = syncCurrencyConfigs(['USD'], {}, [usd], fallback, { USD: existing }).USD;
  assert.match(settlementPreview(config), /权限 代付；结算周期 T\+2；循环保证金 5%（留存 90 天后滚动释放，累计收取上限 50,000.0001 USD）；固定保证金 4,500.00 USD/);
  assert.match(settlementPreview({ ...config, settlement: { ...config.settlement, rollingCap: '0.00' } }), /不封顶/);
});
