-- Owner-local event metadata, never a peer wire envelope. Install after all
-- historical migrations; existing records are not replayed as new events.
CREATE TABLE IF NOT EXISTS owner_events (
  sequence INTEGER PRIMARY KEY AUTOINCREMENT,
  cursor TEXT NOT NULL UNIQUE DEFAULT(lower(hex(randomblob(16)))),
  owner_id TEXT NOT NULL REFERENCES identity(id),
  type TEXT NOT NULL,
  relationship_id TEXT NOT NULL,
  message_id TEXT,
  reference_id TEXT,
  recorded_at INTEGER NOT NULL DEFAULT(unixepoch())
);
CREATE INDEX IF NOT EXISTS owner_events_order ON owner_events(owner_id,sequence);
-- The installation has exactly one identity. Keep up to the latest 4096
-- committed events; never reuse a cursor after eviction.
CREATE TRIGGER IF NOT EXISTS owner_events_retention AFTER INSERT ON owner_events BEGIN
  DELETE FROM owner_events WHERE owner_id=NEW.owner_id AND sequence<=NEW.sequence-4096;
END;

CREATE TRIGGER IF NOT EXISTS owner_event_message AFTER INSERT ON messages
WHEN NEW.direction='inbound' BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id,message_id)
    SELECT owner_id,'message.received',id,NEW.id FROM contacts
    WHERE id=NEW.contact_id AND owner_id=NEW.recipient_id;
END;

CREATE TRIGGER IF NOT EXISTS owner_event_invitation AFTER INSERT ON invitations BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id)
    VALUES(NEW.issuer_id,'connection.invitation_issued',NEW.id);
END;
CREATE TRIGGER IF NOT EXISTS owner_event_claim AFTER UPDATE OF state ON invitations
WHEN OLD.state<>NEW.state AND NEW.state IN ('claimed','accepted','revoked') BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id)
    VALUES(NEW.issuer_id,CASE NEW.state
      WHEN 'claimed' THEN 'connection.invitation_claimed'
      WHEN 'accepted' THEN 'connection.invitation_approved'
      ELSE 'connection.invitation_revoked' END,NEW.id);
END;
CREATE TRIGGER IF NOT EXISTS owner_event_received_invitation AFTER INSERT ON received_introductions BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id)
    SELECT owner_id,'connection.invitation_received',id FROM contacts WHERE id=NEW.contact_id;
END;

CREATE TRIGGER IF NOT EXISTS owner_event_contact_status AFTER UPDATE OF status ON contacts
WHEN OLD.status<>NEW.status AND NEW.status IN ('active','blocked','revoked') BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id)
    VALUES(NEW.owner_id,CASE NEW.status WHEN 'active' THEN 'connection.accepted'
      WHEN 'blocked' THEN 'connection.blocked' ELSE 'connection.revoked' END,NEW.id);
END;
CREATE TRIGGER IF NOT EXISTS owner_event_profile AFTER UPDATE OF profile_revision ON contacts
WHEN OLD.profile_revision<>NEW.profile_revision BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id)
    VALUES(NEW.owner_id,'profile.changed',NEW.id);
END;
CREATE TRIGGER IF NOT EXISTS owner_event_contact AFTER UPDATE OF peer_endpoint,peer_key_version ON contacts
WHEN OLD.peer_endpoint<>NEW.peer_endpoint OR OLD.peer_key_version<>NEW.peer_key_version BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id)
    VALUES(NEW.owner_id,'contact.changed',NEW.id);
END;
CREATE TRIGGER IF NOT EXISTS owner_event_label AFTER UPDATE OF label ON private_contact_labels
WHEN OLD.label<>NEW.label BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id)
    SELECT owner_id,'contact.changed',id FROM contacts WHERE id=NEW.contact_id;
END;

CREATE TRIGGER IF NOT EXISTS owner_event_receipt AFTER UPDATE OF state ON outbox
WHEN OLD.state<>'acknowledged' AND NEW.state='acknowledged' BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id,message_id)
    SELECT c.owner_id,'delivery.received',c.id,m.id FROM messages m JOIN contacts c ON c.id=m.contact_id
    WHERE m.id=NEW.message_id AND m.direction='outbound' AND m.sender_id=c.owner_id;
END;
CREATE TRIGGER IF NOT EXISTS owner_event_reference_revocation AFTER UPDATE OF revoked_at ON reference_grants
WHEN OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL BEGIN
  INSERT INTO owner_events(owner_id,type,relationship_id,message_id,reference_id)
    SELECT c.owner_id,'reference.revoked',c.id,m.id,NEW.id FROM messages m JOIN contacts c ON c.id=m.contact_id
    WHERE m.id=NEW.message_id AND m.direction='outbound' AND m.sender_id=c.owner_id;
END;
