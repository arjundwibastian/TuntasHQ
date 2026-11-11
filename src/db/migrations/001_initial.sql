CREATE TABLE admins (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  singleton boolean NOT NULL DEFAULT true UNIQUE CHECK (singleton),
  username text NOT NULL UNIQUE CHECK (length(btrim(username)) BETWEEN 1 AND 100),
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE admin_sessions (
  token_hash text PRIMARY KEY,
  admin_id uuid NOT NULL REFERENCES admins(id) ON DELETE CASCADE,
  expires_at timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX admin_sessions_expiry ON admin_sessions(expires_at);
CREATE TABLE reporters (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  department_name text NOT NULL CHECK (char_length(btrim(department_name)) BETWEEN 1 AND 200),
  phone text NOT NULL UNIQUE CHECK (phone ~ '^\+[1-9][0-9]{7,14}$'),
  active boolean NOT NULL DEFAULT true,
  binding_id uuid NOT NULL DEFAULT gen_random_uuid(),
  phone_bound_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE reporting_sessions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  generation bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
  reporter_id uuid REFERENCES reporters(id) ON DELETE SET NULL,
  bound_phone text NOT NULL,
  binding_id uuid NOT NULL,
  state text NOT NULL CHECK (state IN ('waiting_problem','waiting_location','submitted','cancelled','expired','failed')),
  problem text CHECK (char_length(btrim(problem)) BETWEEN 1 AND 2000),
  location text CHECK (char_length(btrim(location)) BETWEEN 1 AND 2000),
  last_user_message_at timestamptz NOT NULL,
  expires_at timestamptz NOT NULL,
  revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
  terminal_reason text,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  CHECK (state <> 'waiting_location' OR problem IS NOT NULL),
  CHECK (state <> 'submitted' OR (problem IS NOT NULL AND location IS NOT NULL)),
  CHECK (expires_at = last_user_message_at + interval '10 minutes')
);
CREATE UNIQUE INDEX one_active_session ON reporting_sessions(reporter_id)
  WHERE state IN ('waiting_problem','waiting_location');
CREATE INDEX due_sessions ON reporting_sessions(expires_at) WHERE state IN ('waiting_problem','waiting_location');
CREATE INDEX reporter_session_generation ON reporting_sessions(reporter_id,generation DESC);
CREATE SEQUENCE ticket_reference_sequence;
CREATE TABLE tickets (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  reference text NOT NULL UNIQUE DEFAULT ('THQ-' || lpad(nextval('ticket_reference_sequence')::text, 8, '0')),
  session_id uuid NOT NULL UNIQUE REFERENCES reporting_sessions(id),
  reporter_id uuid REFERENCES reporters(id) ON DELETE SET NULL,
  department_name text NOT NULL CHECK (char_length(btrim(department_name)) BETWEEN 1 AND 200),
  problem text NOT NULL CHECK (char_length(btrim(problem)) BETWEEN 1 AND 2000),
  location text NOT NULL CHECK (char_length(btrim(location)) BETWEEN 1 AND 2000),
  status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','in_progress','resolved')),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  resolved_at timestamptz,
  CHECK ((status = 'resolved') = (resolved_at IS NOT NULL))
);
CREATE INDEX tickets_order ON tickets(created_at DESC,id DESC);
CREATE TABLE ticket_actions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  ticket_id uuid NOT NULL REFERENCES tickets(id),
  kind text NOT NULL CHECK (kind IN ('ordinary','final')),
  details text NOT NULL CHECK (char_length(btrim(details)) BETWEEN 1 AND 4000),
  created_by uuid NOT NULL REFERENCES admins(id),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  updated_by uuid REFERENCES admins(id),
  updated_at timestamptz
);
CREATE UNIQUE INDEX one_final_action ON ticket_actions(ticket_id) WHERE kind = 'final';
CREATE INDEX action_chronology ON ticket_actions(ticket_id,created_at,id);
-- Backstop invariants even for accidental direct repository mutations.
CREATE FUNCTION protect_action_identity() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    IF OLD.kind = 'final' THEN RAISE EXCEPTION 'Final action cannot be deleted' USING ERRCODE='23514'; END IF;
    RETURN OLD;
  END IF;
  IF NEW.ticket_id <> OLD.ticket_id OR NEW.kind <> OLD.kind OR NEW.created_by <> OLD.created_by OR NEW.created_at <> OLD.created_at THEN
    RAISE EXCEPTION 'Action identity is immutable' USING ERRCODE='23514';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER action_identity BEFORE UPDATE OR DELETE ON ticket_actions FOR EACH ROW EXECUTE FUNCTION protect_action_identity();
CREATE FUNCTION check_final_action() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE target uuid; current_status text; final_count integer;
BEGIN
  IF TG_TABLE_NAME = 'tickets' THEN target := NEW.id; ELSE target := NEW.ticket_id; END IF;
  SELECT status INTO current_status FROM tickets WHERE id = target;
  SELECT count(*) INTO final_count FROM ticket_actions WHERE ticket_id = target AND kind = 'final';
  IF (current_status = 'resolved') <> (final_count = 1) THEN
    RAISE EXCEPTION 'Resolved ticket requires exactly one final action' USING ERRCODE='23514';
  END IF;
  RETURN NULL;
END $$;
CREATE CONSTRAINT TRIGGER ticket_final_integrity AFTER INSERT OR UPDATE ON tickets
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_final_action();
CREATE CONSTRAINT TRIGGER action_final_integrity AFTER INSERT OR UPDATE ON ticket_actions
  DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION check_final_action();
CREATE TABLE incoming_events (
  provider_message_id text PRIMARY KEY,
  reporter_id uuid REFERENCES reporters(id) ON DELETE SET NULL,
  session_id uuid REFERENCES reporting_sessions(id),
  provider_at timestamptz NOT NULL,
  received_at timestamptz NOT NULL,
  admitted_at timestamptz,
  outcome text NOT NULL
);
CREATE TABLE outgoing_messages (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  dedupe_key text NOT NULL UNIQUE,
  reporter_id uuid REFERENCES reporters(id) ON DELETE SET NULL,
  bound_phone text NOT NULL,
  binding_id uuid NOT NULL,
  session_id uuid REFERENCES reporting_sessions(id),
  ticket_id uuid REFERENCES tickets(id),
  purpose text NOT NULL CHECK (purpose IN ('prompt','guidance','cancel','expiration','acknowledgment')),
  expected_state text,
  expected_revision integer,
  body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 4000),
  part integer NOT NULL DEFAULT 0,
  group_key text NOT NULL,
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','claimed','sending','accepted','cancelled','failed','ambiguous')),
  attempts integer NOT NULL DEFAULT 0,
  available_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  claim_id uuid,
  claimed_at timestamptz,
  provider_message_id text UNIQUE,
  delivery_status text,
  delivery_status_at timestamptz,
  last_error text,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX pending_outbox ON outgoing_messages(available_at,created_at) WHERE state = 'pending';
