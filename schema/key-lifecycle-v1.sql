-- Additive SQLite v1 mapping. Existing relationships can continue with their provisioned trust store.
CREATE TABLE IF NOT EXISTS enrollment_claims (
  contact_id TEXT PRIMARY KEY REFERENCES contacts(id),
  digest BLOB NOT NULL,
  claimant_identity BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS contact_certificates (
  contact_id TEXT PRIMARY KEY REFERENCES contacts(id),
  certificate BLOB NOT NULL
);
CREATE TABLE IF NOT EXISTS rotation_notices (
  contact_id TEXT NOT NULL REFERENCES contacts(id),
  key_version INTEGER NOT NULL,
  envelope BLOB NOT NULL,
  PRIMARY KEY(contact_id,key_version)
);
