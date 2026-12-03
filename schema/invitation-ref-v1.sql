-- Optional short-reference redemption ledger. The invitation capability is
-- already stored as a unique digest in invitations; never persist the token,
-- URL or signed offer in plaintext. Existing invitations remain unchanged.
CREATE TABLE IF NOT EXISTS invitation_references (
  invitation_id TEXT PRIMARY KEY REFERENCES invitations(id),
  offer_digest BLOB NOT NULL CHECK(length(offer_digest)=32),
  redeemed_at INTEGER
);
