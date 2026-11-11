import { Navigate, Route, Routes, useLocation } from 'react-router';
import { useAuth } from '../auth/AuthProvider';
import { LoginPage } from '../auth/LoginPage';
import { TicketHistory } from '../tickets/TicketHistory';
import { ErrorState, Loading } from '../ui/Feedback';
function ProtectedPortal() {
  const { account } = useAuth();
  const location = useLocation();
  if (!account)
    return <Navigate to="/login" state={{ from: location.pathname + location.search }} replace />;
  return <TicketHistory />;
}
export function App() {
  const { state, retry } = useAuth();
  if (state === 'loading')
    return (
      <main className="startup">
        <Loading message="Memeriksa sesi…" />
      </main>
    );
  if (state === 'error')
    return (
      <main className="startup">
        <ErrorState message="Sesi belum dapat diperiksa." onRetry={retry} />
      </main>
    );
  return (
    <Routes>
      <Route path="/login" element={<LoginPage />} />
      <Route path="/tickets" element={<ProtectedPortal />} />
      <Route path="/tickets/:ticketId" element={<ProtectedPortal />} />
      <Route path="*" element={<Navigate to="/tickets" replace />} />
    </Routes>
  );
}
