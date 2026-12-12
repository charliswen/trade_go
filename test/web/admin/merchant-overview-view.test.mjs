import assert from 'node:assert/strict';
import test from 'node:test';
import {
  describeCurrencyCapability,
  formatAmount,
  isZeroAmount,
  prioritizeCurrency,
  reserveTooltip,
} from '../../../web/admin/src/components/merchants/merchantOverviewView.ts';

test('amounts group integers and keep all significant decimal digits without numeric coercion', () => {
  assert.equal(formatAmount('900719925474099312345.123456000'), '900,719,925,474,099,312,345.123456');
  assert.equal(formatAmount('-001234.50000'), '-1,234.50');
  assert.equal(formatAmount('184250'), '184,250.00');
  assert.equal(formatAmount('0.000000000000000001'), '0.000000000000000001');
  assert.equal(formatAmount('-0.0000'), '0.00');
  assert.equal(formatAmount(''), '—');
  assert.equal(formatAmount(undefined), '—');
  assert.equal(formatAmount('1e10'), '—');
});

test('zero styling distinguishes signed zero, tiny negatives and missing amounts', () => {
  assert.equal(isZeroAmount('0'), true);
  assert.equal(isZeroAmount('-000.000'), true);
  assert.equal(isZeroAmount('-0.00000001'), false);
  assert.equal(isZeroAmount(undefined), false);
});

test('selected currency is moved to the front without mutating or reordering the other balances', () => {
  const rows = Object.freeze(['BRL', 'USD', 'MXN', 'EUR'].map((currency) => ({ currency })));
  assert.deepEqual(prioritizeCurrency(rows, 'MXN').map((row) => row.currency), ['MXN', 'BRL', 'USD', 'EUR']);
  assert.equal(prioritizeCurrency(rows, 'USD')[0], rows[1]);
  assert.equal(prioritizeCurrency(rows, ''), rows);
  assert.equal(prioritizeCurrency(rows, 'GBP'), rows);
  assert.deepEqual(rows.map((row) => row.currency), ['BRL', 'USD', 'MXN', 'EUR']);
});

test('reserve tooltip uses the two precise balance components', () => {
  assert.equal(
    reserveTooltip({ rolling_reserve: '1234.5000', fixed_reserve: '9007199254740993.00001' }),
    '循环保证金 1,234.50 + 固定保证金 9,007,199,254,740,993.00001',
  );
});

const capability = {
  currency: 'USD',
  payin_enabled: true,
  payout_enabled: false,
  withdraw_enabled: true,
  settle_cycle: 'T+2',
  rolling_reserve_enabled: true,
  rolling_reserve_rate: '0.050012300',
  rolling_reserve_days: 90,
  rolling_reserve_cap: '50000.0001',
  fixed_reserve_target: '4500',
};

test('currency capabilities display switches, settlement and exact reserve terms', () => {
  const view = describeCurrencyCapability(capability);
  assert.deepEqual(view.permissions.map(({ label, enabled }) => [label, enabled]), [
    ['代收', true], ['代付', false], ['提现', true],
  ]);
  assert.equal(view.cycle, 'T+2');
  assert.equal(view.tooltip, 'USD 权限：代收 / 提现 · 结算 T+2 · 循环保证金 5.00123% / 90 天（上限 50,000.0001 USD） · 固定保证金目标 4,500.00 USD');
});

test('missing settlement, disabled permissions and zero reserve caps are described explicitly', () => {
  const view = describeCurrencyCapability({
    ...capability,
    payin_enabled: false,
    withdraw_enabled: false,
    settle_cycle: '',
    rolling_reserve_rate: '0.000000000000000001',
    rolling_reserve_cap: '0.00',
  });
  assert.equal(view.cycle, '未配');
  assert.match(view.tooltip, /权限：全部关闭 · 结算 未配/);
  assert.match(view.tooltip, /0\.0000000000000001% \/ 90 天（不封顶）/);
  assert.match(describeCurrencyCapability({ ...capability, rolling_reserve_enabled: false }).tooltip, /循环保证金 未启用/);
});
