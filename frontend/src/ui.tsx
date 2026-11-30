import type { ReactNode } from 'react';
import type { Status } from './api';

const statuses: Record<Status, string> = {
  open: 'Terbuka',
  in_progress: 'Diproses',
  resolved: 'Selesai',
};
export const statusLabel = (status: Status) => statuses[status];

const clock = new Intl.DateTimeFormat('id-ID', {
  dateStyle: 'medium',
  timeStyle: 'short',
  timeZone: 'Asia/Jakarta',
});

export function dateLabel(date: string) {
  return `${clock.format(new Date(date))} WIB`;
}

export function StatusBadge({ status }: { status: Status }) {
  return <span className={`status status--${status}`}>{statusLabel(status)}</span>;
}

export function Brand() {
  return (
    <span className="brand">
      <span className="brand-mark" aria-hidden="true">
        <i />
      </span>
      <span>
        Tuntas<span>HQ</span>
      </span>
    </span>
  );
}

export function Feedback({
  title,
  children,
  action,
  onAction,
  loading = false,
}: {
  title: string;
  children?: ReactNode;
  action?: string;
  onAction?: () => void;
  loading?: boolean;
}) {
  return (
    <div className="feedback" role={loading ? 'status' : undefined}>
      <div className={loading ? 'feedback-icon spinner' : 'feedback-icon'} aria-hidden="true">
        {!loading && '•'}
      </div>
      <h2>{title}</h2>
      {children && <p>{children}</p>}
      {action && (
        <button className="button button--neutral" onClick={onAction}>
          {action}
        </button>
      )}
    </div>
  );
}
