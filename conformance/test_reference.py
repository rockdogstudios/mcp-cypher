import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

from jsonschema import ValidationError

from reference import Installation, ROOT, WIRE, new_identity


class Correspondence(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.peers = []
        for name in ('alex','bea','cal'):
            key, identity = new_identity(name, 'Reader', f'https://{name}.example/cypher')
            self.peers.append((key, identity, Path(self.temp.name) / (name+'.sqlite')))
        self.a, self.b, self.other = [self.open(i) for i in range(3)]
        self.invite=self.a.issue(1000)
        self.rid=self.invite['id']

    def open(self, i):
        _, identity, path=self.peers[i]
        install=Installation(path,identity)
        self.addCleanup(install.db.close)
        return install

    def claim(self):
        self.b.request(self.invite,1001)
        self.a.claim(self.rid,self.invite['token'],self.b.identity,1002)

    def connect(self):
        self.claim()
        registration=self.a.approve(self.rid,self.b.identity,1299)
        ack=self.b.register(registration,self.a.identity,1400)
        self.a.register(ack,self.b.identity,1401)

    def test_fixtures_and_key_ownership(self):
        for fixture in json.loads((ROOT/'protocol/v1/examples.json').read_text()):
            WIRE.validate(fixture)
        keys=[i['public_key'] for _,i,_ in self.peers]
        self.assertEqual(len(set(keys)),3)
        for key,_,_ in self.peers:
            key.public_key().verify(key.sign(b'fixture'),b'fixture')

    def test_expiry_and_single_claimant(self):
        self.assertEqual(self.invite['expires_at'] - self.invite['created_at'], 3600)
        for time in (999,4600,4601):
            with self.assertRaises(ValueError):
                self.a.claim(self.rid,self.invite['token'],self.b.identity,time)
        with self.assertRaises(ValueError):
            self.a.claim(self.rid,'invalid',self.b.identity,1020)
        self.claim()
        self.a.claim(self.rid,self.invite['token'],self.b.identity,4599)
        with self.assertRaises(ValueError):
            self.a.claim(self.rid,self.invite['token'],self.other.identity,4599)
        with self.assertRaises(ValueError):
            self.a.approve(self.rid,self.b.identity,4600)

    def test_legacy_invitation_schema_upgrade(self):
        path = Path(self.temp.name) / 'legacy.sqlite'
        owner = self.a.identity
        db = sqlite3.connect(path)
        db.executescript((ROOT/'schema/reference-v1.sql').read_text().replace(
            'CHECK(expires_at-created_at IN (300,3600))', 'CHECK(expires_at=created_at+300)'))
        identity_fields = ('id','name','description','endpoint','public_key','key_version')
        db.execute('INSERT INTO identity VALUES(?,?,?,?,?,?)', tuple(owner[k] for k in identity_fields))
        db.executescript((ROOT/'schema/invitation-ref-v1.sql').read_text())
        older = ('legacy-fixture-0001', owner['id'], bytes(32), 1000, 1300, 'issued', None, None)
        ledger = (older[0], bytes(range(32)), 1001)
        db.execute('INSERT INTO invitations VALUES(?,?,?,?,?,?,?,?)', older)
        db.execute('INSERT INTO invitation_references VALUES(?,?,?)', ledger)
        db.commit(); db.close()
        staged = Installation(path, owner)
        self.addCleanup(staged.db.close)
        self.assertEqual(tuple(staged.db.execute('SELECT * FROM invitations WHERE id=?', (older[0],)).fetchone()),older)
        self.assertEqual(tuple(staged.db.execute('SELECT * FROM invitation_references WHERE invitation_id=?', (older[0],)).fetchone()),ledger)
        self.assertEqual(staged.issue(1000)['expires_at'],4600)
        self.assertIsNone(staged.db.execute('PRAGMA foreign_key_check').fetchone())

    def test_approval_reciprocity_and_restart(self):
        self.claim()
        with self.assertRaises(ValueError):
            self.b.send(self.rid,'too soon',1100)
        with self.assertRaises(ValueError):
            self.a.approve(self.rid,self.other.identity,1100)
        event=self.a.approve(self.rid,self.b.identity,4599)
        with self.assertRaises(ValueError):
            self.a.register(dict(event,issuer_id=self.b.id,claimant_id=self.a.id),self.b.identity,1299)
        with self.assertRaises(ValueError):
            self.a.send(self.rid,'still pending',1300)
        self.a.db.close()
        self.a=self.open(0)
        self.assertEqual(event,self.a.approve(self.rid,self.b.identity,4800))
        ack=self.b.register(event,self.a.identity,4800)
        self.assertEqual(ack,self.b.register(event,self.a.identity,4801))
        self.a.register(ack,self.b.identity,4802)
        self.a.register(ack,self.b.identity,4803)
        with self.assertRaises(ValueError):
            self.a.claim(self.rid,self.invite['token'],self.b.identity,4599)
        self.assertEqual(self.a.db.execute("SELECT status FROM contacts").fetchone()[0], 'active')

    def test_offline_retry_reverse_direction_and_notes(self):
        self.connect()
        self.a.note(self.rid,'owner-only reminder',1500)
        m=self.a.send(self.rid,'Bring the book.',1510)
        self.a.db.close()
        self.a=self.open(0)
        self.assertEqual(self.a.queued(),[m])
        ack=self.b.receive(m,self.a.identity,1520)
        self.b.db.close()
        self.b=self.open(1)
        self.assertEqual(ack,self.b.receive(m,self.a.identity,1530))
        self.assertEqual(1,self.b.db.execute('SELECT count(*) FROM messages').fetchone()[0])
        self.a.acknowledge(ack,self.b.identity)
        self.a.acknowledge(ack,self.b.identity)
        self.assertEqual(self.a.queued(),[])
        reply=self.b.send(self.rid,'On the way.',1540)
        self.b.acknowledge(self.a.receive(reply,self.b.identity,1540),self.a.identity)
        self.assertEqual(self.b.db.execute('SELECT count(*) FROM contact_notes').fetchone()[0],0)
        self.assertEqual(self.a.db.execute('SELECT private_note FROM contact_notes').fetchone()[0],'owner-only reminder')
        for obj in (m,ack,reply):
            self.assertNotIn('owner-only reminder',json.dumps(obj))
            with self.assertRaises(ValidationError):
                WIRE.validate(dict(obj,private_note='private'))

    def test_profile_revision_and_relationship_isolation(self):
        self.connect()
        another = self.a.issue(1500)
        self.other.request(another,1500)
        self.a.claim(another['id'],another['token'],self.other.identity,1500)
        registration=self.a.approve(another['id'],self.other.identity,1500)
        ack=self.other.register(registration,self.a.identity,1500)
        self.a.register(ack,self.other.identity,1500)
        edit=dict(version=1,type='profile_change',id='fixture_change_01',relationship_id=self.rid,
                  actor_id=self.b.id,base_revision=1,name='Friday readers',description='New time')
        with self.assertRaises(ValueError):
            self.a.profile_change(dict(edit,actor_id=self.a.id),self.b.identity,1500)
        accepted=self.a.profile_change(edit,self.b.identity,1501)
        self.b.profile_change(accepted,self.a.identity,1502)
        self.b.profile_change(accepted,self.a.identity,1503)
        with self.assertRaises(ValueError):
            self.a.profile_change(dict(edit,id='fixture_change_02',actor_id=self.a.id),self.b.identity,1502,owner=True)
        second=dict(edit,id='fixture_change_02',actor_id=self.a.id,base_revision=2,description='Next Friday')
        self.b.profile_change(self.a.profile_change(second,self.b.identity,1504,owner=True),self.a.identity,1505)
        for peer in (self.a,self.b):
            row=peer.db.execute('SELECT profile_revision,profile_editor_id FROM contacts WHERE id=?',(self.rid,)).fetchone()
            self.assertEqual(tuple(row),(3,self.a.id))
        self.assertEqual(self.a.db.execute('SELECT profile_revision FROM contacts WHERE id=?',(another['id'],)).fetchone()[0],1)
        initial=self.a.approve(self.rid,self.b.identity,1510)
        self.a.register(self.b.register(initial,self.a.identity,1510),self.b.identity,1511)
        self.assertEqual(self.a.db.execute('SELECT shared_description FROM contacts WHERE id=?',(self.rid,)).fetchone()[0],'Next Friday')

    def test_binding_conflict_and_block(self):
        self.connect()
        m=self.a.send(self.rid,'Hello',1500)
        for invalid,peer in [(m,self.other.identity),(dict(m,recipient_id=self.other.id),self.a.identity),
                             (m,dict(self.a.identity,public_key=self.other.identity['public_key']))]:
            with self.assertRaises(ValueError):
                self.b.receive(invalid,peer,1500)
        ack=self.b.receive(m,self.a.identity,1500)
        with self.assertRaises(ValueError):
            self.b.receive(dict(m,body='changed'),self.a.identity,1500)
        with self.assertRaises(ValidationError):
            self.b.receive(dict(m,version=2),self.a.identity,1500)
        with self.assertRaises(ValueError):
            self.a.acknowledge(ack,self.other.identity)
        self.a.block(self.rid)
        self.b.block(self.rid)
        self.assertEqual(self.a.queued(),[])
        with self.assertRaises(ValueError):
            self.a.send(self.rid,'blocked',1510)
        with self.assertRaises(ValueError):
            self.b.receive(m,self.a.identity,1510)


if __name__=='__main__':
    unittest.main()
