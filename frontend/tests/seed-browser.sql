-- Synthetic portal history for an empty, dedicated *_browser_test database.
INSERT INTO reporters (department_name, phone) VALUES ('Perpustakaan', '+6281234500002');

WITH candidates AS (
  SELECT r.id, r.phone, r.binding_id, n, clock_timestamp() - make_interval(mins => n) AS created
  FROM reporters r CROSS JOIN generate_series(1, 14) AS series(n)
  WHERE r.phone = '+6281234500002'
), sessions AS (
  INSERT INTO reporting_sessions
    (reporter_id, bound_phone, binding_id, state, problem, location, last_user_message_at, expires_at, created_at)
  SELECT id, phone, binding_id, 'submitted',
         CASE WHEN n = 14 THEN 'Printer archive 100%_black' ELSE 'Network issue ' || n END,
         'Gedung B', created, created + interval '10 minutes', created
  FROM candidates RETURNING *
)
INSERT INTO tickets (session_id, reporter_id, department_name, problem, location, status, created_at, updated_at)
SELECT id, reporter_id, 'Perpustakaan', problem, location,
       CASE WHEN problem='Network issue 1' THEN 'in_progress' ELSE 'open' END, created_at, created_at
FROM sessions;
