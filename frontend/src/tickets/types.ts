export type TicketStatus = 'open' | 'in_progress' | 'resolved';
export interface Ticket {
  id: string;
  reference: string;
  department_name: string;
  problem: string;
  location: string;
  status: TicketStatus;
  created_at: string;
  updated_at: string;
  resolved_at: string | null;
}
export interface TicketPage {
  data: Ticket[];
  total: number;
  departments: string[];
  page: number;
  limit: number;
}
export const statusLabels: Record<TicketStatus, string> = {
  open: 'Terbuka',
  in_progress: 'Diproses',
  resolved: 'Selesai',
};
const formatter = new Intl.DateTimeFormat('id-ID', {
  timeZone: 'Asia/Jakarta',
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
});
export function formatDate(value: string): string {
  return `${formatter.format(new Date(value))} WIB`;
}
