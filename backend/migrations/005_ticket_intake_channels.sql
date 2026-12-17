ALTER TABLE reporters ALTER COLUMN phone DROP NOT NULL;
ALTER TABLE reporters ADD CONSTRAINT reporter_has_intake_identity CHECK (phone IS NOT NULL OR username IS NOT NULL);

ALTER TABLE tickets
  ALTER COLUMN session_id DROP NOT NULL,
  ADD COLUMN source text NOT NULL DEFAULT 'whatsapp',
  ADD COLUMN web_request_id uuid,
  ADD COLUMN deleted_at timestamptz,
  ADD COLUMN deleted_by uuid REFERENCES admins(id),
  ADD CONSTRAINT ticket_intake_channel CHECK (
    (source = 'whatsapp' AND session_id IS NOT NULL AND web_request_id IS NULL) OR
    (source = 'web' AND session_id IS NULL)
  ),
  ADD CONSTRAINT ticket_deletion_metadata CHECK ((deleted_at IS NULL) = (deleted_by IS NULL)),
  ADD CONSTRAINT ticket_web_request_unique UNIQUE (reporter_id, web_request_id);

CREATE INDEX outgoing_messages_ticket_pending ON outgoing_messages(ticket_id)
  WHERE ticket_id IS NOT NULL AND state IN ('pending','claimed');
