-- Independent of owner auth, storage key and signing key version.
CREATE TABLE IF NOT EXISTS endpoint_epoch (
  owner_id TEXT PRIMARY KEY REFERENCES identity(id),
  epoch INTEGER NOT NULL CHECK(epoch>=1)
);
CREATE TABLE IF NOT EXISTS peer_endpoint_epoch (
  contact_id TEXT PRIMARY KEY REFERENCES contacts(id),
  epoch INTEGER NOT NULL CHECK(epoch>=1),
  envelope BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS endpoint_notices (
  contact_id TEXT NOT NULL REFERENCES contacts(id),
  epoch INTEGER NOT NULL CHECK(epoch>=1),
  envelope BLOB NOT NULL,
  acknowledged_at INTEGER,
  PRIMARY KEY(contact_id,epoch)
);
