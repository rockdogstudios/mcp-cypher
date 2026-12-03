-- The migration is executed under an exclusive write transaction by reference.py.
CREATE TABLE contacts_new (
  id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES identity(id),
  peer_id TEXT NOT NULL, peer_endpoint TEXT NOT NULL, peer_public_key BLOB NOT NULL,
  peer_key_version INTEGER NOT NULL DEFAULT 1,
  shared_name TEXT NOT NULL, shared_description TEXT NOT NULL,
  profile_revision INTEGER NOT NULL DEFAULT 1, profile_editor_id TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('pending','active','revoked','blocked')),
  established_at INTEGER, updated_at INTEGER NOT NULL,
  CHECK(owner_id<>peer_id)
);
INSERT INTO contacts_new SELECT * FROM contacts;
DROP TABLE contacts;
ALTER TABLE contacts_new RENAME TO contacts;
-- Only an explicitly abandoned, never-active introduction may be replaced.
CREATE UNIQUE INDEX contacts_current_peer ON contacts(owner_id,peer_id) WHERE status!='revoked';
CREATE TABLE private_contact_labels(contact_id TEXT PRIMARY KEY REFERENCES contacts(id), label TEXT NOT NULL);
CREATE TABLE received_introductions(contact_id TEXT PRIMARY KEY REFERENCES contacts(id), expires_at INTEGER NOT NULL);
CREATE TABLE message_archive(message_id TEXT PRIMARY KEY REFERENCES messages(id), archived_at INTEGER NOT NULL);
CREATE TABLE message_arrivals(sequence INTEGER PRIMARY KEY AUTOINCREMENT, message_id TEXT NOT NULL UNIQUE REFERENCES messages(id));
INSERT INTO message_arrivals(message_id) SELECT id FROM messages ORDER BY rowid;
CREATE TRIGGER all_message_arrival AFTER INSERT ON messages BEGIN
  INSERT INTO message_arrivals(message_id) VALUES(NEW.id);
END;
CREATE TABLE resource_catalog(id TEXT PRIMARY KEY, filename TEXT NOT NULL, label TEXT NOT NULL, media_type TEXT NOT NULL, size INTEGER NOT NULL, sha256 TEXT NOT NULL);
CREATE TABLE reference_grants(id TEXT PRIMARY KEY, message_id TEXT NOT NULL REFERENCES messages(id), resource_id TEXT NOT NULL REFERENCES resource_catalog(id), revoked_at INTEGER);
