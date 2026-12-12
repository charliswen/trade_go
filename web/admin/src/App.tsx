import { createRoutesFromElements, Navigate, Route, Routes } from 'react-router-dom';
import { Layout } from '@/components/Layout';
import { AccessSecurityPage } from '@/pages/AccessSecurityPage';
import { ChannelsPage } from '@/pages/ChannelsPage';
import { ChannelAccountDetailPage } from '@/pages/ChannelAccountDetailPage';
import { ChannelAccountSetupPage } from '@/pages/ChannelAccountSetupPage';
import { ChannelAdaptersPage } from '@/pages/ChannelAdaptersPage';
import { ChannelCircuitPage } from '@/pages/ChannelCircuitPage';
import { ChannelCostAuditPage } from '@/pages/ChannelCostAuditPage';
import { ChannelOpsPage } from '@/pages/ChannelOpsPage';
import { ChannelRoutePolicyEditPage } from '@/pages/ChannelRoutePolicyEditPage';
import { ChannelRoutingPage } from '@/pages/ChannelRoutingPage';
import { ChannelTestPage } from '@/pages/ChannelTestPage';
import { FinanceAccountsPage } from '@/pages/FinanceAccountsPage';
import { FinanceOperationsPage } from '@/pages/FinanceOperationsPage';
import { FinanceSettlementPage } from '@/pages/FinanceSettlementPage';
import { IMPage } from '@/pages/IMPage';
import { MerchantCreatePage } from '@/pages/MerchantCreatePage';
import { MerchantDetailPage } from '@/pages/MerchantDetailPage';
import { MerchantGroupRoutingPage } from '@/pages/MerchantGroupRoutingPage';
import { MerchantsPage } from '@/pages/MerchantsPage';
import { MerchantTemplatesPage } from '@/pages/MerchantTemplatesPage';
import { ModuleWorkspacePage } from '@/pages/ModuleWorkspacePage';
import { OverviewPage } from '@/pages/OverviewPage';
import { PayinDisputesPage } from '@/pages/PayinDisputesPage';
import { PayinOrdersPage } from '@/pages/PayinOrdersPage';
import { PayinPreDisputesPage } from '@/pages/PayinPreDisputesPage';
import { PayinRefundsPage } from '@/pages/PayinRefundsPage';
import { PayoutBatchesPage } from '@/pages/PayoutBatchesPage';
import { PayoutOrdersPage } from '@/pages/PayoutOrdersPage';
import { ReferrersPage } from '@/pages/ReferrersPage';

const routeTree = (
  <Route element={<Layout />}>
    {/* 概览与报表 */}
    <Route path="/" element={<OverviewPage />} />
    <Route path="/analytics" element={<ModuleWorkspacePage />} />

    {/* 商户与接入 */}
    <Route path="/merchants" element={<MerchantsPage />} />
    <Route path="/merchants/new" element={<MerchantCreatePage />} />
    <Route path="/merchants/groups/routing" element={<MerchantGroupRoutingPage />} />
    <Route path="/merchants/referrers" element={<ReferrersPage />} />
    <Route path="/merchants/templates" element={<MerchantTemplatesPage />} />
    <Route path="/merchants/:id" element={<MerchantDetailPage />} />
    <Route path="/access" element={<AccessSecurityPage />} />

    {/* 交易与售后 */}
    <Route path="/trades/payin" element={<PayinOrdersPage />} />
    <Route path="/trades/payout" element={<PayoutOrdersPage />} />
    <Route path="/trades/payout-batches" element={<PayoutBatchesPage />} />
    <Route path="/trades/refunds" element={<PayinRefundsPage />} />
    <Route path="/disputes/pre-disputes" element={<PayinPreDisputesPage />} />
    <Route path="/disputes/chargebacks" element={<PayinDisputesPage />} />
    <Route path="/disputes" element={<Navigate to="/disputes/chargebacks" replace />} />

    {/* 财务与清结算 */}
    <Route path="/finance/accounts" element={<FinanceAccountsPage />} />
    <Route path="/finance/operations" element={<FinanceOperationsPage />} />
    <Route path="/finance/settlement" element={<FinanceSettlementPage />} />

    {/* 渠道与路由 */}
    <Route path="/channels" element={<ChannelsPage />} />
    <Route path="/channels/adapters" element={<ChannelAdaptersPage />} />
    <Route path="/channels/cost-audit" element={<ChannelCostAuditPage />} />
    <Route path="/channels/detail" element={<ChannelAccountDetailPage />} />
    <Route path="/channels/test" element={<ChannelTestPage />} />
    <Route path="/channels/setup" element={<ChannelAccountSetupPage />} />
    <Route path="/channels/routing" element={<ChannelRoutingPage />} />
    <Route path="/channels/routing/edit" element={<ChannelRoutePolicyEditPage />} />
    <Route path="/channels/circuit" element={<ChannelCircuitPage />} />
    <Route path="/channels/ops" element={<ChannelOpsPage />} />

    {/* 风控与运营治理 */}
    <Route path="/risk" element={<ModuleWorkspacePage />} />
    <Route path="/notify" element={<ModuleWorkspacePage />} />
    <Route path="/im" element={<IMPage />} />

    <Route path="*" element={<Navigate to="/" replace />} />
  </Route>
);

export const appRoutes = createRoutesFromElements(routeTree);

export default function App() {
  return <Routes>{routeTree}</Routes>;
}
