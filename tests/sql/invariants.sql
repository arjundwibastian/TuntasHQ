-- Execute against migrated PostgreSQL with psql -v ON_ERROR_STOP=1 -f ... .
-- Synthetic records live only in this rolled-back transaction.
BEGIN;
DO $$
DECLARE admin_id uuid := gen_random_uuid(); reporter_id uuid := gen_random_uuid();
  session_id uuid := gen_random_uuid(); ticket_id uuid := gen_random_uuid();
  action_id uuid := gen_random_uuid(); anchor timestamptz := clock_timestamp();
BEGIN
  INSERT INTO admins(id,username,password_hash) VALUES(admin_id,'sql-smoke','synthetic-not-a-login-hash');
  INSERT INTO reporters(id,department_name,phone) VALUES(reporter_id,'Original department','+6281000000001');
  INSERT INTO reporting_sessions(id,reporter_id,bound_phone,binding_id,state,last_user_message_at,expires_at)
    SELECT session_id,reporter_id,phone,binding_id,'waiting_problem',anchor,anchor+interval '10 minutes' FROM reporters WHERE id=reporter_id;
  BEGIN
    INSERT INTO reporting_sessions(reporter_id,bound_phone,binding_id,state,last_user_message_at,expires_at)
      SELECT reporter_id,phone,binding_id,'waiting_problem',anchor,anchor+interval '10 minutes' FROM reporters WHERE id=reporter_id;
    RAISE EXCEPTION 'FAIL: accepted two active sessions';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  UPDATE reporting_sessions SET state='submitted',problem='Synthetic problem',location='Room A' WHERE id=session_id;
  INSERT INTO tickets(id,session_id,reporter_id,department_name,problem,location)
    VALUES(ticket_id,session_id,reporter_id,'Original department','Synthetic problem','Room A');
  BEGIN
    INSERT INTO tickets(session_id,reporter_id,department_name,problem,location)
      VALUES(session_id,reporter_id,'Original department','Duplicate','Room A');
    RAISE EXCEPTION 'FAIL: accepted two tickets for a session';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  INSERT INTO ticket_actions(id,ticket_id,kind,details,created_by)
    VALUES(action_id,ticket_id,'final','Fixed and tested',admin_id);
  UPDATE tickets SET status='resolved',resolved_at=clock_timestamp() WHERE id=ticket_id;
  SET CONSTRAINTS ALL IMMEDIATE;
  BEGIN
    INSERT INTO ticket_actions(ticket_id,kind,details,created_by) VALUES(ticket_id,'final','Second final',admin_id);
    RAISE EXCEPTION 'FAIL: accepted two final actions';
  EXCEPTION WHEN unique_violation THEN NULL; END;
  BEGIN
    DELETE FROM ticket_actions WHERE id=action_id;
    RAISE EXCEPTION 'FAIL: deleted final action';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    UPDATE ticket_actions SET kind='ordinary' WHERE id=action_id;
    RAISE EXCEPTION 'FAIL: retyped final action';
  EXCEPTION WHEN check_violation THEN NULL; END;
  BEGIN
    UPDATE ticket_actions SET details=' ' WHERE id=action_id;
    RAISE EXCEPTION 'FAIL: blanked final action';
  EXCEPTION WHEN check_violation THEN NULL; END;
  UPDATE ticket_actions SET details='Corrected fix and verification',updated_by=admin_id,updated_at=clock_timestamp() WHERE id=action_id;
  DELETE FROM reporters WHERE id=reporter_id;
  IF NOT EXISTS (SELECT 1 FROM tickets WHERE id=ticket_id AND tickets.reporter_id IS NULL AND department_name='Original department' AND status='resolved') THEN
    RAISE EXCEPTION 'FAIL: ticket history lost';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM ticket_actions WHERE id=action_id AND kind='final') THEN RAISE EXCEPTION 'FAIL: action history lost'; END IF;
  RAISE NOTICE 'PASS: active session, submission, final action and historical retention constraints';
END $$;
SELECT 'PASS: active-session uniqueness, one ticket per session, protected final action and retained history' AS verification;
ROLLBACK;
