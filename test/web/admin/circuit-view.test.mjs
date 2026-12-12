import assert from 'node:assert/strict';
import test from 'node:test';
import {
  cooldownRemaining,
  filterMonitorRows,
  parseCircuitAuditEvent,
  formatCircuitCsv,
  matchesCircuitAuditEvent,
} from '../../../web/admin/src/components/channels/circuitView.ts';

test('monitor filters count all states and sort by severity without mutating the snapshot', () => {
  const rows = [
    { state: 'CLOSED', channel_name: 'Card Acquirer', currency: 'USD', biz_type: 1 },
    { state: 'OPEN', mid: 'Card 42', currency: 'USD', biz_type: 1 },
    { state: 'HALF_OPEN', method_code: 'CARD', currency: 'USD', biz_type: 1 },
    { state: 'OPEN', method_code: 'CARD', currency: 'EUR', biz_type: 1 },
    { state: 'OPEN', method_code: 'CARD', currency: 'USD', biz_type: 2 },
  ];
  const result = filterMonitorRows(rows, { keyword: ' CARD ', currency: 'USD', bizType: '1' });
  assert.deepEqual(result.rows.map((row) => row.state), ['OPEN', 'HALF_OPEN', 'CLOSED']);
  assert.deepEqual(result.counts, { CLOSED: 1, OPEN: 1, HALF_OPEN: 1 });
  assert.equal(rows[0].state, 'CLOSED');
});

test('cooldown uses elapsed time and handles omitted values without going negative', () => {
  assert.equal(cooldownRemaining(8, 1000, 3999), 6);
  assert.equal(cooldownRemaining(2, 1000, 4000), 0);
  assert.equal(cooldownRemaining(undefined, 1000, 4000), 0);
  assert.equal(cooldownRemaining(8, 2000, 1999), 8);
});

test('log projection handles four-dimensional transitions and malformed audit data', () => {
  const event = parseCircuitAuditEvent({
    created_at: '2026-12-11T03:00:00Z',
    action: 'CIRCUIT_HALF_OPEN',
    trigger_source: 2,
    after_data: '{"account_code":"MID_42","method_code":"CARD","currency":"usd","previous_state":"OPEN","current_state":"HALF_OPEN"}',
  });
  assert.equal(event.kind, 'HALF');
  assert.equal(event.target, 'MID_42 · CARD');
  assert.equal(event.currency, 'USD');
  assert.match(event.detail, /OPEN → HALF_OPEN/);
  assert.equal(parseCircuitAuditEvent({ action: 'UPDATE', after_data: 'null' }).kind, 'POLICY');
  assert.equal(parseCircuitAuditEvent({ action: 'CIRCUIT_DEGRADE', after_data: '{broken' }).kind, 'TRIP');
  assert.equal(parseCircuitAuditEvent({ action: 'UNRELATED' }).kind, 'OTHER');
});

test('log filters match keyword, exact source and the end minute', () => {
  const event = parseCircuitAuditEvent({
    action: 'CIRCUIT_OPEN',
    reason: '连接超时',
    trigger_source: 1,
    created_at: '2026-12-11T03:00:59Z',
    after_data: '{"currency":"USD"}',
  });
  const filters = {
    keyword: '超时', kind: 'TRIP', currency: 'USD', source: 'SYSTEM',
    from: '2026-12-11T03:00:00Z', to: '2026-12-11T03:00:00Z',
  };
  assert.equal(matchesCircuitAuditEvent(event, filters), true);
  assert.equal(matchesCircuitAuditEvent(event, { ...filters, source: 'MANUAL' }), false);
  assert.equal(matchesCircuitAuditEvent(event, { ...filters, to: '2026-12-11T02:59:00Z' }), false);
});

test('CSV uses a UTF-8 BOM, escapes commas and quotes, and neutralizes spreadsheet formulas', () => {
  const csv = formatCircuitCsv([['列', 'a,"b"', '=SUM(A1:A3)', 'line\nbreak']]);
  assert.equal(csv, '\uFEFF"列","a,""b""","\'=SUM(A1:A3)","line\nbreak"');
});
