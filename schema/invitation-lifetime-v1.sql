-- Upgrade the old 300-second CHECK in an encrypted owner database on a staged
-- clone (or in the disposable standalone model). Keep all historical timestamps,
-- claims, state and reference redemption rows byte-for-byte at the field level.
-- Caller executes this as one transaction with foreign keys enabled.
CREATE TABLE invitations_hour (
  id TEXT PRIMARY KEY, issuer_id TEXT NOT NULL REFERENCES identity(id),
  token_digest BLOB NOT NULL UNIQUE, created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL CHECK(expires_at-created_at IN (300,3600)),
  state TEXT NOT NULL CHECK(state IN ('issued','claimed','accepted','expired','revoked')),
  claimant_id TEXT, accepted_at INTEGER
);
INSERT INTO invitations_hour SELECT id,issuer_id,token_digest,created_at,expires_at,state,claimant_id,accepted_at FROM invitations;
CREATE TABLE invitation_references_hour (
  invitation_id TEXT PRIMARY KEY REFERENCES invitations_hour(id),
  offer_digest BLOB NOT NULL CHECK(length(offer_digest)=32),
  redeemed_at INTEGER
);
INSERT INTO invitation_references_hour SELECT invitation_id,offer_digest,redeemed_at FROM invitation_references;
DROP TABLE invitation_references;
DROP TABLE invitations;
ALTER TABLE invitations_hour RENAME TO invitations;
ALTER TABLE invitation_references_hour RENAME TO invitation_references;
