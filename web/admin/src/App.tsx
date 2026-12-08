import { createRoutesFromElements, Navigate, Route, Routes } from 'react-router-dom';
import { Layout } from '@/components/Layout';
import { AccessSecurityPage } from '@/pages/AccessSecurityPage';
import { ChannelsPage } from '@/pages/ChannelsPage';
import { ChannelAccountSetupPage } from '@/pages/ChannelAccountSetupPage';
import { ChannelTestPage } from '@/pages/ChannelTestPage';
import { FinanceAccountsPage } from '@/pages/FinanceAccountsPage';
import { FinanceOperationsPage } from '@/pages/FinanceOperationsPage';
import { FinanceSettlementPage } from '@/pages/FinanceSettlementPage';
import { IMPage } from '@/pages/IMPage';
import { MerchantsPage } from '@/pages/MerchantsPage';
import { MerchantTemplatesPage } from '@/pages/MerchantTemplatesPage';
import { ModuleWorkspacePage } from '@/pages/ModuleWorkspacePage';
import { OverviewPage } from '@/pages/OverviewPage';
import { ReferrersPage } from '@/pages/ReferrersPage';

const routeTree = (
  <Route element={<Layout />}>
    {/* 概览与报表 */}
    <Route path="/" element={<OverviewPage />} />
    <Route path="/analytics" element={<ModuleWorkspacePage />} />

    {/* 商户与接入 */}
    <Route path="/merchants" element={<MerchantsPage />} />
    <Route path="/merchants/referrers" element={<ReferrersPage />} />
    <Route path="/merchants/templates" element={<MerchantTemplatesPage />} />
    <Route path="/access" element={<AccessSecurityPage />} />

    {/* 交易与售后 */}
    <Route path="/trades/payin" element={<ModuleWorkspacePage />} />
    <Route path="/trades/payout" element={<ModuleWorkspacePage />} />
    <Route path="/disputes" element={<ModuleWorkspacePage />} />

    {/* 财务与清结算 */}
    <Route path="/finance/accounts" element={<FinanceAccountsPage />} />
    <Route path="/finance/operations" element={<FinanceOperationsPage />} />
    <Route path="/finance/settlement" element={<FinanceSettlementPage />} />

    {/* 渠道与路由 */}
    <Route path="/channels" element={<ChannelsPage />} />
    <Route path="/channels/test" element={<ChannelTestPage />} />
    <Route path="/channels/setup" element={<ChannelAccountSetupPage />} />
    <Route path="/channels/routing" element={<ModuleWorkspacePage />} />
    <Route path="/channels/ops" element={<ModuleWorkspacePage />} />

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
