import { type FormEvent } from 'react';
import { statusLabels } from './types';
interface Props {
  q: string;
  status: string;
  department: string;
  departments: string[];
  change: (name: 'q' | 'status' | 'department', value: string) => void;
}
export function TicketFilters({ q, status, department, departments, change }: Props) {
  const search = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const q = new FormData(event.currentTarget).get('q');
    if (typeof q === 'string') change('q', q.trim());
  };
  return (
    <div className="filters">
      <form className="search-form" role="search" onSubmit={search}>
        <label htmlFor="ticket-search">Cari tiket</label>
        <div className="search-input">
          <input
            key={q}
            id="ticket-search"
            name="q"
            type="search"
            placeholder="Referensi atau kendala…"
            defaultValue={q}
            maxLength={200}
          />
          <button className="button secondary" type="submit">
            Cari
          </button>
        </div>
      </form>
      <div className="filter-field">
        <label htmlFor="status-filter">Status</label>
        <select
          id="status-filter"
          value={status}
          onChange={(event) => {
            change('status', event.target.value);
          }}
        >
          <option value="">Semua status</option>
          {Object.entries(statusLabels).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </select>
      </div>
      <div className="filter-field department-filter">
        <label htmlFor="department-filter">Bagian</label>
        <select
          id="department-filter"
          value={department}
          onChange={(event) => {
            change('department', event.target.value);
          }}
        >
          <option value="">Semua bagian</option>
          {department && !departments.includes(department) && (
            <option value={department}>{department}</option>
          )}
          {departments.map((value) => (
            <option key={value}>{value}</option>
          ))}
        </select>
      </div>
    </div>
  );
}
