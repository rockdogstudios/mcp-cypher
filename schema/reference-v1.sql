-- Cypher v1: draft reference relational schema. Not the interchange format.
PRAGMA foreign_keys = ON;
CREATE TABLE identity (
  id TEXT PRIMARY KEY, name TEXT NOT NULL CHECK(length(trim(name))>0),
  description TEXT NOT NULL CHECK(length(trim(description))>0),
  endpoint TEXT NOT NULL, public_key BLOB NOT NULL, key_version INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE contacts (
  id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES identity(id),
  peer_id TEXT NOT NULL, peer_endpoint TEXT NOT NULL, peer_public_key BLOB NOT NULL,
  peer_key_version INTEGER NOT NULL DEFAULT 1,
  shared_name TEXT NOT NULL, shared_description TEXT NOT NULL,
  profile_revision INTEGER NOT NULL DEFAULT 1, profile_editor_id TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('pending','active','revoked','blocked')),
  established_at INTEGER, updated_at INTEGER NOT NULL,
  UNIQUE(owner_id,peer_id), CHECK(owner_id<>peer_id)
);
CREATE TABLE contact_notes (
  contact_id TEXT PRIMARY KEY REFERENCES contacts(id) ON DELETE CASCADE,
  private_note BLOB NOT NULL, updated_at INTEGER NOT NULL
);
CREATE TABLE invitations (
  id TEXT PRIMARY KEY, issuer_id TEXT NOT NULL REFERENCES identity(id),
  token_digest BLOB NOT NULL UNIQUE, created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL CHECK(expires_at-created_at IN (300,3600)),
  state TEXT NOT NULL CHECK(state IN ('issued','claimed','accepted','expired','revoked')),
  claimant_id TEXT, accepted_at INTEGER
);
CREATE TABLE messages (
  id TEXT PRIMARY KEY, contact_id TEXT NOT NULL REFERENCES contacts(id),
  sender_id TEXT NOT NULL, recipient_id TEXT NOT NULL,
  direction TEXT NOT NULL CHECK(direction IN ('inbound','outbound')),
  envelope BLOB NOT NULL, protocol_version INTEGER NOT NULL,
  created_at INTEGER NOT NULL, received_at INTEGER, read_at INTEGER,
  reply_to TEXT REFERENCES messages(id),
  CHECK(sender_id<>recipient_id)
);
CREATE INDEX messages_contact_time ON messages(contact_id,created_at,id);
CREATE TABLE outbox (
  message_id TEXT PRIMARY KEY REFERENCES messages(id),
  state TEXT NOT NULL CHECK(state IN ('queued','sent','acknowledged','failed','cancelled')),
  attempt_count INTEGER NOT NULL DEFAULT 0, next_attempt_at INTEGER,
  acknowledged_at INTEGER, last_error_code TEXT
);
CREATE TABLE contact_events (
  id TEXT PRIMARY KEY, contact_id TEXT NOT NULL REFERENCES contacts(id),
  event_type TEXT NOT NULL, actor_id TEXT NOT NULL, revision INTEGER,
  created_at INTEGER NOT NULL, event_envelope BLOB NOT NULL
);
-- Secrets are stored separately in an OS or deployment secret store.
-- The application must validate participant binding, authorization, invite expiry,
-- signatures, replay protection, and revision transitions transactionally.
