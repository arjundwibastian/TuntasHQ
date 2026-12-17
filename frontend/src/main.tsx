import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router';
import { AdminDetail, AdminShell, AdminTickets } from './admin';
import { Login } from './login';
import { NewReport } from './report';
import { SessionProvider } from './session';
import { Shell, TicketHistory, TicketDetail } from './tickets';
import './styles.css';

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <SessionProvider>
        <Routes>
          <Route path="/login" element={<Login />} />
          <Route path="/admin" element={<AdminShell />}>
            <Route index element={<AdminTickets />} />
            <Route path="tickets/:id" element={<AdminDetail />} />
          </Route>
          <Route element={<Shell />}>
            <Route path="/tickets" element={<TicketHistory />} />
            <Route path="/tickets/new" element={<NewReport />} />
            <Route path="/tickets/:id" element={<TicketDetail />} />
          </Route>
          <Route path="*" element={<Navigate to="/tickets" replace />} />
        </Routes>
      </SessionProvider>
    </BrowserRouter>
  </StrictMode>,
);
