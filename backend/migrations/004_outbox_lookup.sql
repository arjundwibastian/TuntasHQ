CREATE INDEX outgoing_messages_group_parts ON outgoing_messages(group_key, part);
CREATE INDEX outgoing_messages_claim_lease ON outgoing_messages(claimed_at)
  WHERE state IN ('claimed','sending');
CREATE INDEX outgoing_messages_reporter_pending ON outgoing_messages(reporter_id)
  WHERE state IN ('pending','claimed');
