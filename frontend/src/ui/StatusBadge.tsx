import { statusLabels, type TicketStatus } from '../tickets/types';
export function StatusBadge({ status }: { status: TicketStatus }) {
  return (
    <span className={`status-badge status-${status}`}>
      <span aria-hidden="true" className="status-dot" />
      {statusLabels[status]}
    </span>
  );
}
