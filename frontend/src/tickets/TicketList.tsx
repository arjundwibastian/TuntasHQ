import { Link } from 'react-router';
import { StatusBadge } from '../ui/StatusBadge';
import { formatDate, type Ticket } from './types';
interface Props {
  tickets: Ticket[];
  selected: string | undefined;
  query: string;
}
export function TicketList({ tickets, selected, query }: Props) {
  const href = (ticket: Ticket) => `/tickets/${ticket.id}${query}`;
  return (
    <>
      <div className="table-wrap">
        <table>
          <caption className="sr-only">Riwayat laporan IT dari seluruh bagian</caption>
          <thead>
            <tr>
              {['Tiket', 'Kendala', 'Bagian', 'Lokasi', 'Status', 'Dibuat'].map((column) => (
                <th key={column} scope="col">
                  {column}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {tickets.map((ticket) => (
              <tr key={ticket.id} className={ticket.id === selected ? 'selected-row' : ''}>
                <td>
                  <Link
                    className="ticket-link"
                    to={href(ticket)}
                    aria-current={ticket.id === selected ? 'page' : undefined}
                  >
                    {ticket.reference}
                  </Link>
                </td>
                <td>
                  <span className="table-problem" title={ticket.problem}>
                    {ticket.problem}
                  </span>
                </td>
                <td>{ticket.department_name}</td>
                <td>
                  <span className="table-location" title={ticket.location}>
                    {ticket.location}
                  </span>
                </td>
                <td>
                  <StatusBadge status={ticket.status} />
                </td>
                <td>
                  <time className="table-date" dateTime={ticket.created_at}>
                    {formatDate(ticket.created_at)}
                  </time>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="ticket-cards">
        {tickets.map((ticket) => (
          <article className="ticket-card" key={ticket.id}>
            <div className="card-top">
              <Link to={href(ticket)} className="ticket-link">
                {ticket.reference}
              </Link>
              <StatusBadge status={ticket.status} />
            </div>
            <h2>{ticket.problem}</h2>
            <dl>
              <div>
                <dt>Bagian</dt>
                <dd>{ticket.department_name}</dd>
              </div>
              <div>
                <dt>Lokasi</dt>
                <dd>{ticket.location}</dd>
              </div>
            </dl>
            <time dateTime={ticket.created_at}>{formatDate(ticket.created_at)}</time>
            <Link
              className="card-detail"
              to={href(ticket)}
              aria-label={`Lihat detail ${ticket.reference}`}
            >
              Lihat detail <span aria-hidden="true">→</span>
            </Link>
          </article>
        ))}
      </div>
    </>
  );
}
