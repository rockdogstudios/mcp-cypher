"""Offline SQLite conformance model. The driver supplies authenticated identities and time."""
import base64
import hashlib
import hmac
import json
import secrets
import sqlite3
from pathlib import Path

from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from jsonschema import Draft202012Validator, FormatChecker

ROOT = Path(__file__).resolve().parents[1]
WIRE = Draft202012Validator(json.loads((ROOT / 'protocol/v1/wire.schema.json').read_text()),
                            format_checker=FormatChecker())


ENDPOINT = Draft202012Validator(json.loads((ROOT / 'protocol/v1/endpoint-migration-v1.schema.json').read_text()),
                              format_checker=FormatChecker())

REFERENCES = Draft202012Validator(json.loads((ROOT / 'protocol/v1/references-v1.schema.json').read_text()))


def unique_keys(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate JSON key")
        result[key] = value
    return result


def validate(record, kind):
    (ENDPOINT if kind == 'endpoint_migration' else REFERENCES if kind.startswith('reference_') else WIRE).validate(record)
    if record['type'] != kind:
        raise ValueError('wrong operation')


def encode(record):
    return json.dumps(record, sort_keys=True, separators=(',', ':')).encode()


def public_identity(name, description, endpoint, public_key):
    public = public_key.public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    identity = dict(version=1, type='identity', id=secrets.token_urlsafe(24), name=name,
                    description=description, endpoint=endpoint, key_version=1,
                    public_key=base64.urlsafe_b64encode(public).decode().rstrip('='))
    validate(identity, 'identity')
    return identity


def new_identity(name, description, endpoint):
    key = Ed25519PrivateKey.generate()
    return key, public_identity(name, description, endpoint, key.public_key())


INVITATION_LIFETIME = 3600
LEGACY_INVITATION_LIFETIME = 300


def valid_invitation_window(invite, now):
    return (invite['expires_at'] - invite['created_at'] in (INVITATION_LIFETIME, LEGACY_INVITATION_LIFETIME)
            and invite['created_at'] <= now < invite['expires_at'])


class MessageConflict(ValueError):
    """An existing message ID has different contents."""


class Installation:
    def __init__(self, path, identity, *, connection=None):
        validate(identity, 'identity')
        self.identity = identity.copy()
        self.id = identity['id']
        self.db = connection if connection is not None else sqlite3.connect(path, isolation_level='IMMEDIATE')
        if connection is None:
            # Standalone conformance model only; installed runtime supplies an encrypted connection.
            self.db.row_factory = sqlite3.Row
        self.db.execute('PRAGMA foreign_keys=ON')
        if not self.db.execute("SELECT 1 FROM sqlite_master WHERE name='identity'").fetchone():
            self.db.executescript((ROOT / 'schema/reference-v1.sql').read_text())
            with self.db:
                self.db.execute('INSERT INTO identity VALUES(?,?,?,?,?,?)',
                                tuple(identity[k] for k in ('id','name','description','endpoint','public_key','key_version')))
        stored = self.db.execute('SELECT * FROM identity').fetchall()
        if len(stored) != 1 or any(stored[0][k] != identity[k] for k in stored[0].keys()):
            self.db.close()
            raise ValueError('installation identity mismatch')
        self.db.executescript((ROOT / 'schema/key-lifecycle-v1.sql').read_text())
        if not self.db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='inbox_arrivals'").fetchone():
            self.db.executescript((ROOT / 'schema/inbox-v1.sql').read_text())
        self._black_book_migration()
        self.db.executescript((ROOT / 'schema/invitation-ref-v1.sql').read_text())
        self._invitation_lifetime_migration()
        self.db.executescript((ROOT / 'schema/endpoint-migration-v1.sql').read_text())
        self.db.create_function('fold', 1, lambda value: (value or '').casefold(), deterministic=True)

    def _black_book_migration(self):
        if self.db.execute("SELECT 1 FROM sqlite_master WHERE name='message_arrivals'").fetchone():
            return
        self.db.execute('PRAGMA foreign_keys=OFF')
        try:
            self.db.execute('BEGIN IMMEDIATE')
            if not self.db.execute("SELECT 1 FROM sqlite_master WHERE name='message_arrivals'").fetchone():
                # executescript would implicitly commit; execute each complete statement in this transaction.
                pending = ''
                for line in (ROOT / 'schema/black-book-v1.sql').read_text().splitlines(True):
                    pending += line
                    if sqlite3.complete_statement(pending):
                        self.db.execute(pending)
                        pending = ''
                if self.db.execute('PRAGMA foreign_key_check').fetchone():
                    raise ValueError('Black Book migration foreign key check failed')
            self.db.commit()
        except BaseException:
            self.db.rollback()
            raise
        finally:
            self.db.execute('PRAGMA foreign_keys=ON')

    def _invitation_lifetime_migration(self):
        definition = self.db.execute("SELECT sql FROM sqlite_master WHERE type='table' AND name='invitations'").fetchone()[0]
        if 'CHECK(expires_at-created_at IN (300,3600))' in definition:
            return
        if 'CHECK(expires_at=created_at+300)' not in definition:
            raise ValueError('unknown invitation expiry schema')
        try:
            self.db.execute('BEGIN IMMEDIATE')
            pending = ''
            for line in (ROOT / 'schema/invitation-lifetime-v1.sql').read_text().splitlines(True):
                pending += line
                if sqlite3.complete_statement(pending):
                    self.db.execute(pending)
                    pending = ''
            if self.db.execute('PRAGMA foreign_key_check').fetchone():
                raise ValueError('invitation lifetime migration foreign key check failed')
            self.db.commit()
        except BaseException:
            self.db.rollback()
            raise

    def _check_local_key(self):
        current = self.db.execute('SELECT public_key,key_version FROM identity WHERE id=?', (self.id,)).fetchone()
        if tuple(current) != (self.identity['public_key'], self.identity['key_version']):
            raise ValueError('owner key changed; reopen this installation')

    def issue(self, now):
        token = secrets.token_urlsafe(32)
        invite = dict(version=1, type='invitation', id=secrets.token_urlsafe(24), issuer=self.identity,
                      token=token, created_at=now, expires_at=now+INVITATION_LIFETIME)
        with self.db:
            self.db.execute("BEGIN IMMEDIATE")
            self._check_local_key()
            self.db.execute("INSERT INTO invitations VALUES(?,?,?,?,?,'issued',NULL,NULL)",
                            (invite['id'], self.id, hashlib.sha256(token.encode()).digest(), now, now+INVITATION_LIFETIME))
        return invite

    def _pending(self, rid, peer, now):
        if peer['id'] == self.id or self.db.execute(
                "SELECT 1 FROM contacts WHERE owner_id=? AND peer_id=? AND status!='revoked'", (self.id, peer['id'])).fetchone():
            raise ValueError('self or existing contact')
        self.db.execute("""INSERT INTO contacts(id,owner_id,peer_id,peer_endpoint,peer_public_key,
            peer_key_version,shared_name,shared_description,profile_editor_id,status,updated_at)
            VALUES(?,?,?,?,?,?,?,?,?,'pending',?)""", (rid,self.id,peer['id'],peer['endpoint'],
            peer['public_key'],peer['key_version'],self.identity['name'],self.identity['description'],self.id,now))
        self.db.execute('INSERT INTO private_contact_labels VALUES (?,?)', (rid, peer['name']))

    def request(self, invite, now, *, certificate=None):
        """Claimant owner's consent to this issuer. Persist before sending claim."""
        validate(invite, 'invitation')
        if not valid_invitation_window(invite, now):
            raise ValueError('expired or invalid invitation')
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            self._check_local_key()
            if self.db.execute('SELECT 1 FROM contacts WHERE id=?',(invite['id'],)).fetchone():
                self._contact(invite['id'],invite['issuer'],('pending','active'))
            else:
                self._pending(invite['id'], invite['issuer'], now)
            self._enroll_certificate(invite['id'], certificate)
            self.db.execute('INSERT OR IGNORE INTO received_introductions VALUES (?,?)', (invite['id'],invite['expires_at']))

    def claim(self, rid, token, peer, now, *, certificate=None, claim_digest=None):
        """peer is the identity verified by the transport adapter."""
        validate(peer, 'identity')
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            row = self.db.execute('SELECT * FROM invitations WHERE id=?',(rid,)).fetchone()
            if (not row or not row['created_at'] <= now < row['expires_at'] or
                not hmac.compare_digest(row['token_digest'],hashlib.sha256(token.encode()).digest())):
                raise ValueError('invalid claim')
            if row['state']=='claimed' and row['claimant_id']==peer['id']:
                self._contact(rid,peer,('pending',))
                self._enroll_certificate(rid, certificate)
                if claim_digest is not None:
                    prior = self.db.execute("SELECT digest FROM enrollment_claims WHERE contact_id=?", (rid,)).fetchone()
                    if prior is None or prior[0] != claim_digest:
                        raise ValueError("conflicting enrollment claim")
                return
            if row['state']!='issued':
                raise ValueError('invite consumed')
            self._pending(rid,peer,now)
            self._enroll_certificate(rid, certificate)
            if claim_digest is not None:
                self.db.execute("INSERT INTO enrollment_claims VALUES(?,?,?)", (rid, claim_digest, encode(peer)))
            self.db.execute("UPDATE invitations SET state='claimed',claimant_id=? WHERE id=?",(peer['id'],rid))

    def _enroll_certificate(self, rid, certificate):
        if certificate is None:
            return
        prior = self.db.execute("SELECT certificate FROM contact_certificates WHERE contact_id=?", (rid,)).fetchone()
        if prior and prior[0] != certificate:
            raise ValueError("conflicting enrollment certificate")
        self.db.execute("INSERT OR IGNORE INTO contact_certificates VALUES(?,?)", (rid,certificate))

    def _contact(self, rid, peer, states):
        row = self.db.execute('SELECT * FROM contacts WHERE id=? AND owner_id=?',(rid,self.id)).fetchone()
        if (not row or row['status'] not in states or
            (row['peer_id'],row['peer_public_key'],row['peer_key_version'],row['peer_endpoint']) !=
            (peer['id'],peer['public_key'],peer['key_version'],peer['endpoint'])):
            raise ValueError('relationship or authenticated peer mismatch')
        return row

    def approve(self, rid, peer, now):
        """Issuer owner only. Return the same committed registration on a retry."""
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            c=self._contact(rid,peer,('pending','active'))
            i=self.db.execute('SELECT * FROM invitations WHERE id=?',(rid,)).fetchone()
            if not i or i['claimant_id'] != peer['id']:
                raise ValueError('unclaimed')
            if i['state']!='accepted':
                if i['state']!='claimed' or not i['created_at'] <= now < i['expires_at']:
                    raise ValueError('approval expired')
                self.db.execute("UPDATE invitations SET state='accepted',accepted_at=? WHERE id=?",(now,rid))
            stored = self._registration(rid)
            if stored:
                return stored
            event = dict(version=1,type='relationship',id=rid,issuer_id=self.id,claimant_id=peer['id'],
                         phase='register',name=c['shared_name'],description=c['shared_description'])
            self._save_registration(event, now)
            return event

    def _registration(self, rid):
        row = self.db.execute("""SELECT event_envelope FROM contact_events
            WHERE contact_id=? AND event_type='registration'""",(rid,)).fetchone()
        return json.loads(row[0]) if row else None

    def _save_registration(self, event, now):
        self.db.execute("""INSERT INTO contact_events VALUES(?,?,'registration',?,1,?,?)""",
                        ('registration:'+event['id'],event['id'],event['issuer_id'],now,encode(event)))

    def register(self, event, peer, now):
        validate(event,'relationship')
        issuer, claimant = event['issuer_id'],event['claimant_id']
        registering = event['phase']=='register'
        if (issuer,claimant) != ((peer['id'],self.id) if registering else (self.id,peer['id'])):
            raise ValueError('misdirected registration')
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            c=self._contact(event['id'],peer,('pending','active'))
            original = self._registration(event['id'])
            if original and original != dict(event,phase='register'):
                raise ValueError('conflicting registration')
            if registering and self.db.execute('SELECT 1 FROM invitations WHERE id=?',(event['id'],)).fetchone():
                raise ValueError('wrong registration direction')
            if not registering:
                i=self.db.execute("SELECT 1 FROM invitations WHERE id=? AND state='accepted'",(event['id'],)).fetchone()
                if not i or original is None:
                    raise ValueError('invalid registration acknowledgment')
            if c['status']=='pending':
                self.db.execute("""UPDATE contacts SET status='active', established_at=?, updated_at=?,
                    shared_name=?,shared_description=?,profile_editor_id=? WHERE id=?""",
                    (now,now,event['name'],event['description'],issuer,event['id']))
                if registering:
                    self._save_registration(event, now)
        if registering:
            return dict(event,phase='registered')

    def profile_change(self, change, peer, now, *, owner=False):
        """Issuer serializes proposals. Claimant applies only an issuer-confirmed change.

        owner=True selects the issuer's local owner operation. Peer dispatch never
        controls this flag. Committed revision is exactly base_revision + 1.
        """
        validate(change,'profile_change')
        rid = change['relationship_id']
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            contact = self._contact(rid,peer,('active',))
            registration = self._registration(rid)
            issuer = registration['issuer_id']
            if owner and issuer != self.id:
                raise ValueError('route owner proposal to issuer')
            actor = change['actor_id']
            if self.id == issuer:
                if actor != (self.id if owner else peer['id']):
                    raise ValueError('invalid profile editor')
            elif issuer != peer['id'] or actor not in (self.id,peer['id']):
                raise ValueError('issuer confirmation required')
            event_key = 'profile:'+change['id']
            prior = self.db.execute('SELECT event_envelope FROM contact_events WHERE id=?',(event_key,)).fetchone()
            if prior:
                if prior[0] != encode(change):
                    raise ValueError('conflicting profile event')
                return change
            if contact['profile_revision'] != change['base_revision']:
                raise ValueError('profile revision mismatch')
            revision = change['base_revision']+1
            self.db.execute("""UPDATE contacts SET shared_name=?, shared_description=?,
                profile_revision=?, profile_editor_id=?, updated_at=? WHERE id=?""",
                (change['name'],change['description'],revision,actor,now,rid))
            self.db.execute("""INSERT INTO contact_events VALUES(?,?,'profile',?,?,?,?)""",
                            (event_key,rid,actor,revision,now,encode(change)))
        return change

    def note(self, rid, text, now):
        with self.db:
            self.db.execute('INSERT OR REPLACE INTO contact_notes VALUES(?,?,?)',(rid,text,now))

    def send(self,rid,body,now):
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            c=self.db.execute("SELECT peer_id FROM contacts WHERE id=? AND status='active'",(rid,)).fetchone()
            if not c:
                raise ValueError('inactive relationship')
            m=dict(version=1,type='message',id=secrets.token_urlsafe(24),relationship_id=rid,
                   sender_id=self.id,recipient_id=c[0],created_at=now,body=body)
            validate(m,'message')
            self._store(m,'outbound',None)
            self.db.execute("INSERT INTO outbox(message_id,state) VALUES(?,'queued')",(m['id'],))
        return m

    def _store(self,m,direction,now):
        self.db.execute("""INSERT INTO messages(id,contact_id,sender_id,recipient_id,direction,
            envelope,protocol_version,created_at,received_at) VALUES(?,?,?,?,?,?,1,?,?)""",
            (m['id'],m['relationship_id'],m['sender_id'],m['recipient_id'],direction,encode(m),m['created_at'],now))

    def queued(self):
        return [json.loads(row[0]) for row in self.db.execute("""SELECT m.envelope FROM messages m
            JOIN outbox o ON o.message_id=m.id JOIN contacts c ON c.id=m.contact_id
            WHERE c.status='active' AND o.state='queued' ORDER BY m.created_at,m.id""")]

    def receive(self,m,peer,now,kind='message'):
        validate(m,kind)
        if (m['sender_id'],m['recipient_id'])!=(peer['id'],self.id):
            raise ValueError('misdirected message')
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            self._contact(m['relationship_id'],peer,('active',))
            prior=self.db.execute('SELECT envelope FROM messages WHERE id=?',(m['id'],)).fetchone()
            if prior and prior[0]!=encode(m):
                raise MessageConflict('message ID conflict')
            if not prior:
                self._store(m,'inbound',now)
        return dict(version=1,type='ack',status='received',message_id=m['id'],
                    relationship_id=m['relationship_id'],sender_id=self.id,recipient_id=peer['id'])

    def acknowledge(self,ack,peer):
        validate(ack,'ack')
        with self.db:
            self.db.execute('BEGIN IMMEDIATE')
            self._contact(ack['relationship_id'],peer,('active',))
            if (ack['sender_id'],ack['recipient_id'])!=(peer['id'],self.id):
                raise ValueError('ack participant mismatch')
            changed=self.db.execute("""UPDATE outbox SET state='acknowledged' WHERE message_id IN
                (SELECT id FROM messages WHERE id=? AND contact_id=? AND direction='outbound')""",
                (ack['message_id'],ack['relationship_id']))
            if not changed.rowcount:
                raise ValueError('unknown outbound message')

    def block(self,rid):
        with self.db:
            self.db.execute("UPDATE contacts SET status='blocked' WHERE id=?",(rid,))
            self.db.execute("""UPDATE outbox SET state='cancelled' WHERE state='queued' AND message_id
                IN (SELECT id FROM messages WHERE contact_id=?)""",(rid,))
