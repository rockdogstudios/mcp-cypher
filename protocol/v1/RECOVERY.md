# Cold backup, restoration and rollback

A checkpoint preserves one owner's identity, relationships, notes, message history, outbox and outstanding rotation notices. It contains public identity metadata and the client certificate, a Fernet-encrypted SQLite snapshot and the signing key in password-encrypted PKCS#8. The service TLS key and OAuth client secret stay with the host credential manager. This implementation holds the snapshot in memory; budget for multiple copies of the database and verify available RAM before a large backup.

For the commands below, verify the matching `offline_admin` archive against the trusted release checksum and extract it into a separate empty private directory. Run the commands there using CPython 3.11/3.12 with SQLite serialization, cryptography, jsonschema, PyJWT and the private SQLCipher driver pinned in `storage-requirements.txt`. A fresh gateway installation only needs the native archive.

## Optional recovery custody

New installations may use the existing owner-controlled secret facility without creating a mandatory recovery bundle. If stronger independent recovery is desired, the agent sets it up privately through the owner’s existing recoverable store; no raw keys or codes in chat. A host-bound secret alone is not off-host recovery. Before irreversible migration or host loss, verify any promised owner-controlled recovery. An independent security key/passkey on another owner-controlled authenticator is useful for owner access; it does not replace custody of the separate signing and storage credentials.

The new encrypted runtime keeps the existing ZIP inventory and Fernet authenticated envelope. The inner snapshot is itself an encrypted SQLCipher database with a one-use key protected by the envelope. It never writes a plaintext temporary SQLite file. New restore supports both the original Fernet-wrapped SQLite image and the new snapshot, but an old runtime cannot read the new payload.



Provision a random Fernet key (32 random bytes encoded as URL-safe base64) and a strong independent recovery passphrase (at least 16 bytes). Supply their exact bytes to the offline backup process as private credential files named `recovery-vault-key` and `recovery-passphrase`. The backup process also needs the backend's current `identity-<version>.key` and `identity-<version>.der`. Keep a recoverable copy of these recovery secrets under separate owner custody. A replacement machine needs an independent way to unwrap them.

## Create a checkpoint

1. Drain incoming operations and stop the native gateway (or the older gateway/backend pair). Fence all other writers to the database. Record the installed version, stable owner ID and recovery time.
2. Run the command below as the service UID with a private umask and the backup credential directory. The output directory must exist, be owner-only, and have room for the complete archive. Supply the current `owner-storage-key` via the same private credential facility and the installation-private Python driver via PYTHONPATH. The destination filename must be new.
3. Store the printed SHA-256 **and its generation/time** in the owner's independent trusted record. Transfer the archive to protected backup storage. Pair it with the correct TLS, issuer, endpoint and configuration recovery records. Restart service after verifying the backup.

```sh
python3 runtime/checkpoint.py backup --database /var/lib/cypher/owner.sqlite \
  --owner=OWNER_ID --output /private/backup/cypher-001.zip
```

## Restore to a replacement host

1. Fence the former writer and reserve the same public service identity and HTTPS endpoint. Obtain the newest authorized archive digest independently. A digest supplied alongside a stale archive cannot prove freshness.
2. Run restore under the service UID with the two recovery credentials and a new or securely retained independent 32-byte `owner-storage-key` from the host credential facility. The destination parent must be private and have room for the new database. The command prints a newly allocated recovery directory and refuses a mismatched digest, owner, key or database.
3. The directory contains `owner.sqlite` and private `credentials/identity-<version>.{key,der}`. The database is encrypted under the supplied storage credential; the restored signing material in credentials/ is plaintext staging material requiring the existing protected import. The storage credential is not copied into this directory. Import that pair into the host's encrypted credential manager. Use a private memory-backed staging volume for the restore when the database fits, or an encrypted private volume. Retire the staging credentials after verifying secure import.
4. With all writers stopped, point the gateway (or legacy backend) at the recovered database and provision credentials for its actual key version. Restore service TLS and introspection settings. Start the native gateway, or the older backend then gateway when performing rollback. Verify the owner identity and MCP discovery, confirm a known peer's pin and private note, retry pending rotation notices in order, and deliver an existing queued message. Verify its receipt before resuming normal traffic.

```sh
python3 runtime/checkpoint.py restore --checkpoint /private/backup/cypher-001.zip \
  --trusted-sha256 TRUSTED_DIGEST --owner=OWNER_ID --into /private/restore
```

## Release rollback

Retain the previous binary bundle, matching settings and a verified pre-upgrade checkpoint. Drain and fence the current writer. If its database has accepted new traffic, retain it and reconcile pending deliveries and key changes before considering a snapshot rollback. Restart the previous version only with a database/schema version it supports. Check the owner identity, message receipts, TLS chain and OAuth scope refusal after switching back. Loss of both the current key and a verified backup requires a new identity and fresh invitations.

## Rotate an installation signing key

First review or block outstanding pending registrations. Stage matching private `identity-N.key` and `identity-N.der` credentials for the next version alongside the active pair. Update the gateway (or legacy backend) unit's encrypted credential entries and restart it so the next version will be available. Take a verified checkpoint, then run the following local command with both pairs available. It validates the replacement leaf and atomically commits the version and dual-signed notices in SQLite. A retry without another staged version fails closed.

```sh
python3 runtime/checkpoint.py rotate --database /var/lib/cypher/owner.sqlite --owner=OWNER_ID
```

Deliver the saved notice for each active contact using `cypher_deliver_rotation` with the relationship ID and the printed version. Retry missed versions in order. Verify a delivery with the new key and create a fresh backup before retiring the old credential.
