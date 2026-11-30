CREATE TABLE pending_whatsapp_deliveries (
  provider_message_id text PRIMARY KEY,
  delivery_status text NOT NULL CHECK (delivery_status IN ('sent','delivered','read','failed')),
  delivery_status_at timestamptz NOT NULL,
  received_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX pending_whatsapp_deliveries_by_receipt ON pending_whatsapp_deliveries(received_at);

CREATE FUNCTION whatsapp_delivery_rank(status text) RETURNS integer
LANGUAGE sql IMMUTABLE STRICT AS $$
  SELECT CASE status WHEN 'read' THEN 3 WHEN 'delivered' THEN 2 ELSE 1 END
$$;

CREATE FUNCTION whatsapp_delivery_advances(status text, status_at timestamptz, previous text, previous_at timestamptz)
RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
  SELECT previous_at IS NULL OR (
    whatsapp_delivery_rank(status)>=whatsapp_delivery_rank(previous)
    AND (status_at, whatsapp_delivery_rank(status)) > (previous_at, whatsapp_delivery_rank(previous))
  )
$$;

CREATE FUNCTION record_whatsapp_delivery(message_id text, status text, status_at timestamptz)
RETURNS void LANGUAGE plpgsql VOLATILE AS $$
BEGIN
  -- Serialize callback admission and provider ID assignment for the same message.
  PERFORM pg_advisory_xact_lock(hashtextextended(message_id, 0));
  IF EXISTS (SELECT 1 FROM outgoing_messages WHERE provider_message_id=message_id) THEN
    UPDATE outgoing_messages
    SET delivery_status=status, delivery_status_at=status_at, updated_at=clock_timestamp()
    WHERE provider_message_id=message_id
      AND whatsapp_delivery_advances(status, status_at, delivery_status, delivery_status_at);
  ELSE
    INSERT INTO pending_whatsapp_deliveries AS pending(provider_message_id,delivery_status,delivery_status_at)
    VALUES (message_id,status,status_at)
    ON CONFLICT (provider_message_id) DO UPDATE
    SET delivery_status=EXCLUDED.delivery_status, delivery_status_at=EXCLUDED.delivery_status_at,
        received_at=EXCLUDED.received_at
    WHERE whatsapp_delivery_advances(EXCLUDED.delivery_status, EXCLUDED.delivery_status_at,
      pending.delivery_status, pending.delivery_status_at);
  END IF;
END;
$$;

CREATE FUNCTION accept_whatsapp_dispatch(job_id uuid, dispatch_claim_id uuid, message_id text, delay_seconds integer)
RETURNS boolean LANGUAGE plpgsql VOLATILE AS $$
DECLARE
  receipt pending_whatsapp_deliveries%ROWTYPE;
BEGIN
  PERFORM pg_advisory_xact_lock(hashtextextended(message_id, 0));
  UPDATE outgoing_messages
  SET state='accepted', last_error=NULL, provider_message_id=message_id,
      available_at=clock_timestamp()+(delay_seconds*interval '1 second'), updated_at=clock_timestamp()
  WHERE id=job_id AND claim_id=dispatch_claim_id AND state='sending';
  IF NOT FOUND THEN
    RETURN false;
  END IF;
  DELETE FROM pending_whatsapp_deliveries WHERE provider_message_id=message_id RETURNING * INTO receipt;
  IF FOUND THEN
    PERFORM record_whatsapp_delivery(message_id, receipt.delivery_status, receipt.delivery_status_at);
  END IF;
  RETURN true;
END;
$$;
