import { Navigate, Route, Routes } from 'react-router-dom';
import { Layout } from '@/components/Layout';
import { ChannelsPage } from '@/pages/ChannelsPage';
import { ChannelAccountSetupPage } from '@/pages/ChannelAccountSetupPage';
import { MerchantsPage } from '@/pages/MerchantsPage';
import { OverviewPage } from '@/pages/OverviewPage';

export default function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route path="/" element={<OverviewPage />} />
        <Route path="/channels" element={<ChannelsPage />} />
        <Route path="/channels/setup" element={<ChannelAccountSetupPage />} />
        <Route path="/merchants" element={<MerchantsPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}
