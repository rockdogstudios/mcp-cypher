"""Owner-local Black Book queries and opt-in versioned reference profile.
No resource names, filesystem paths, contact labels or notes enter peer messages.
"""
import base64
import hashlib
import json
import os
import re
import secrets
import stat
from pathlib import Path
from reference import encode, validate

PROFILE = 'cypher-references/1'
MAX_RESOURCE = 524288


def page_args(data, allowed):
    if set(data) - allowed:
        raise ValueError('unknown list argument')
    limit, after = data.get('limit', 20), data.get('after', '')
    if type(limit) is not int or not 1 <= limit <= 50 or not isinstance(after, str) or len(after) > 128:
        raise ValueError('invalid page')
    return limit, after


def text_arg(data, name, maximum=256):
    value = data.get(name, '')
    if not isinstance(value, str) or len(value) > maximum:
        raise ValueError('invalid text')
    return value


def known_contact(store, rid):
    if not store.db.execute('SELECT 1 FROM contacts WHERE id=? AND owner_id=?', (rid,store.id)).fetchone():
        raise ValueError('unknown contact')


def contacts(store, data):
    limit, after = page_args(data, {'limit','after','q','status'})
    q, status = text_arg(data,'q'), text_arg(data,'status')
    if status not in ('','pending','active','blocked','revoked'):
        raise ValueError('unknown contact status')
    rows = store.db.execute('''SELECT c.id,peer_id,shared_name,shared_description,status,profile_revision,
        COALESCE(l.label,'') AS label FROM contacts c LEFT JOIN private_contact_labels l ON l.contact_id=c.id
        WHERE owner_id=? AND c.id>? AND (?='' OR status=?)
        AND (?='' OR instr(fold(COALESCE(l.label,'')),fold(?)) OR instr(fold(shared_name),fold(?)) OR instr(fold(shared_description),fold(?)))
        ORDER BY c.id LIMIT ?''',(store.id,after,status,status,q,q,q,q,limit+1)).fetchall()
    items = [dict(r) for r in rows[:limit]]
    return {'items':items,'next':items[-1]['id'] if len(rows)>limit else None}


def invitations(store,data,now):
    limit,after=page_args(data,{'limit','after'})
    rows=store.db.execute('''SELECT i.id, 'issued' AS direction, i.expires_at,
        CASE WHEN c.status='active' THEN 'active' WHEN c.status='blocked' THEN 'blocked'
             WHEN i.state='accepted' THEN 'registration_pending' WHEN i.state='revoked' THEN 'cancelled'
             WHEN i.expires_at<=? THEN 'expired' ELSE i.state END AS stage,
        c.peer_id, l.label FROM invitations i LEFT JOIN contacts c ON c.id=i.id
        LEFT JOIN private_contact_labels l ON l.contact_id=c.id WHERE i.issuer_id=? AND i.id>?
        UNION ALL SELECT c.id,'received',r.expires_at,
        CASE WHEN c.status='revoked' THEN 'abandoned' WHEN c.status='pending' THEN 'awaiting_issuer' ELSE c.status END,
        c.peer_id,l.label FROM contacts c LEFT JOIN received_introductions r ON r.contact_id=c.id
        LEFT JOIN private_contact_labels l ON l.contact_id=c.id LEFT JOIN invitations i ON i.id=c.id
        WHERE c.owner_id=? AND c.id>? AND i.id IS NULL ORDER BY 1 LIMIT ?''',(now,store.id,after,store.id,after,limit+1)).fetchall()
    items=[dict(r) for r in rows[:limit]]
    return {'items':items,'next':items[-1]['id'] if len(rows)>limit else None}


def cancel_invitation(store,rid,now):
    with store.db:
        store.db.execute('BEGIN IMMEDIATE')
        i=store.db.execute('SELECT state FROM invitations WHERE id=? AND issuer_id=?',(rid,store.id)).fetchone()
        c=store.db.execute('SELECT status,established_at FROM contacts WHERE id=? AND owner_id=?',(rid,store.id)).fetchone()
        if i and i['state']=='accepted':
            raise ValueError('committed approval must finish registration or be explicitly blocked')
        if not i and not c:
            raise ValueError('unknown introduction')
        if c and (c['status'] not in ('pending','revoked') or c['established_at'] is not None or store._registration(rid)):
            raise ValueError('only unestablished introduction may be abandoned')
        if c:
            store.db.execute("UPDATE contacts SET status='revoked',updated_at=? WHERE id=?",(now,rid))
        if i:
            store.db.execute("UPDATE invitations SET state='revoked' WHERE id=?",(rid,))
    return {'relationship_id':rid,'state':'cancelled' if i else 'abandoned'}


def messages(store,data):
    limit,after=page_args(data,{'limit','after','relationship_id','direction','q','read_state','archive_state','delivery_state'})
    if after and (not after.isascii() or not after.isdecimal() or len(after)>19 or int(after)>2**63-1):
        raise ValueError('invalid message cursor')
    rid, direction, q, read, archive, delivery = (text_arg(data,k) for k in ('relationship_id','direction','q','read_state','archive_state','delivery_state'))
    if direction not in ('','inbound','outbound') or read not in ('','read','unread') or archive not in ('','active','archived','all') or delivery not in ('','queued','acknowledged','cancelled','failed','sent'):
        raise ValueError('invalid message filter')
    if rid: known_contact(store,rid)
    where=['a.sequence>?','c.owner_id=?']; params=[int(after or '0'),store.id]
    for col,val in [('m.contact_id',rid),('m.direction',direction),('o.state',delivery)]:
        if val: where.append(col+'=?'); params.append(val)
    if read: where.extend(["m.direction='inbound'",'m.read_at IS '+('NOT NULL' if read=='read' else 'NULL')])
    if archive!='all': where.append('ar.archived_at IS '+('NOT NULL' if archive=='archived' else 'NULL'))
    if q: where.append("(instr(fold(json_extract(m.envelope,'$.body')),fold(?)) OR instr(fold(json_extract(m.envelope,'$.reference.label')),fold(?)))");params.extend([q,q])
    rows=store.db.execute('''SELECT a.sequence,m.envelope,m.direction,m.read_at,m.received_at,o.state AS delivery_state,ar.archived_at
        FROM message_arrivals a JOIN messages m ON m.id=a.message_id JOIN contacts c ON c.id=m.contact_id
        LEFT JOIN outbox o ON o.message_id=m.id LEFT JOIN message_archive ar ON ar.message_id=m.id
        WHERE '''+' AND '.join(where)+' ORDER BY a.sequence LIMIT ?',(*params,limit+1))
    items=[]; size=0; last=None
    for row in rows:
        if items and (len(items)==limit or size+len(row['envelope'])>850000):return {'items':items,'next':last}
        item=dict(row);last=str(item.pop('sequence'));item['message']=json.loads(item.pop('envelope'));items.append(item);size+=len(row['envelope'])+200
    return {'items':items,'next':None}


def message_state(store,id,action,now):
    with store.db:
        store.db.execute('BEGIN IMMEDIATE')
        row=store.db.execute('SELECT m.direction FROM messages m JOIN contacts c ON c.id=m.contact_id WHERE m.id=? AND c.owner_id=?',(id,store.id)).fetchone()
        if not row:raise ValueError('unknown message')
        if action in ('read','unread'):
            if row['direction']!='inbound':raise ValueError('only received messages have read state')
            store.db.execute('UPDATE messages SET read_at='+('COALESCE(read_at,?)' if action=='read' else '?')+' WHERE id=?',(now if action=='read' else None,id))
        elif action=='archive':store.db.execute('INSERT OR IGNORE INTO message_archive VALUES (?,?)',(id,now))
        elif action=='unarchive':store.db.execute('DELETE FROM message_archive WHERE message_id=?',(id,))
        else:raise ValueError('unknown message action')
    return {'message_id':id,'action':action}


def resource_bytes(filename):
    directory=os.environ.get('CYPHER_RESOURCE_DIR')
    if not directory or not isinstance(filename,str) or not re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}',filename):raise ValueError('configured owner resource filename required')
    parent=os.open(directory,os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW|os.O_CLOEXEC)
    try:
        st=os.fstat(parent)
        if st.st_uid!=os.geteuid() or st.st_mode&0o077:raise ValueError('private resource directory required')
        with os.fdopen(os.open(filename,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK|os.O_CLOEXEC,dir_fd=parent),'rb') as f:
            st=os.fstat(f.fileno())
            if not stat.S_ISREG(st.st_mode) or st.st_uid!=os.geteuid() or st.st_mode&0o077 or st.st_nlink!=1 or not 0<st.st_size<=MAX_RESOURCE:raise ValueError('bounded private resource required')
            raw=f.read(MAX_RESOURCE+1)
            if not 0<len(raw)<=MAX_RESOURCE:raise ValueError('resource size changed')
            return raw
    finally:os.close(parent)


def descriptor(row,id=None):
    return {'id':id or row['id'],'label':row['label'],'media_type':row['media_type'],'size':row['size'],'sha256':row['sha256']}


def resource_add(store,data):
    label=text_arg(data,'label',200);media=text_arg(data,'media_type',129)
    if not label.strip() or not re.fullmatch(r'[a-zA-Z0-9][a-zA-Z0-9.+-]{0,63}/[a-zA-Z0-9][a-zA-Z0-9.+-]{0,63}',media):raise ValueError('valid resource metadata required')
    raw=resource_bytes(data['filename']);id=secrets.token_urlsafe(24)
    with store.db:store.db.execute('INSERT INTO resource_catalog VALUES (?,?,?,?,?,?)',(id,data['filename'],label,media,len(raw),hashlib.sha256(raw).hexdigest()))
    return descriptor(store.db.execute('SELECT * FROM resource_catalog WHERE id=?',(id,)).fetchone())


def resources(store,data):
    limit,after=page_args(data,{'limit','after'}); rows=store.db.execute('SELECT * FROM resource_catalog WHERE id>? ORDER BY id LIMIT ?',(after,limit+1)).fetchall();items=[descriptor(r) for r in rows[:limit]]
    return {'items':items,'next':items[-1]['id'] if len(rows)>limit else None}


def share(store,rid,resource_id,body,now):
    with store.db:
        store.db.execute('BEGIN IMMEDIATE')
        c=store.db.execute("SELECT peer_id FROM contacts WHERE id=? AND owner_id=? AND status='active'",(rid,store.id)).fetchone()
        row=store.db.execute('SELECT * FROM resource_catalog WHERE id=?',(resource_id,)).fetchone()
        if not c or not row:raise ValueError('active relationship and known resource required')
        ref=descriptor(row,secrets.token_urlsafe(24));m=dict(version=1,type='reference_message',id=secrets.token_urlsafe(24),relationship_id=rid,sender_id=store.id,recipient_id=c[0],created_at=now,body=body,reference=ref)
        validate(m,'reference_message');store._store(m,'outbound',None)
        store.db.execute("INSERT INTO outbox(message_id,state) VALUES (?,'queued')",(m['id'],))
        store.db.execute('INSERT INTO reference_grants VALUES (?,?,?,NULL)',(ref['id'],m['id'],resource_id))
    return m


def revoke_reference(store,ref,now):
    with store.db:
        if not store.db.execute('UPDATE reference_grants SET revoked_at=COALESCE(revoked_at,?) WHERE id=?',(now,ref)).rowcount:raise ValueError('unknown grant')
    return {'reference_id':ref,'state':'revoked'}


def read_reference(store,packet,peer):
    with store.db:
        store.db.execute('BEGIN IMMEDIATE');store._contact(packet['relationship_id'],peer,('active',))
        row=store.db.execute('''SELECT r.*,g.id AS grant_id FROM reference_grants g JOIN resource_catalog r ON r.id=g.resource_id JOIN messages m ON m.id=g.message_id
            WHERE g.id=? AND m.id=? AND m.contact_id=? AND m.direction='outbound' AND m.recipient_id=? AND g.revoked_at IS NULL''',(packet['reference_id'],packet['message_id'],packet['relationship_id'],peer['id'])).fetchone()
        if not row:raise PermissionError('reference unavailable')
        raw=resource_bytes(row['filename'])
        if len(raw)!=row['size'] or hashlib.sha256(raw).hexdigest()!=row['sha256']:raise ValueError('reference unavailable')
        return {'version':1,'type':'reference_content','reference':descriptor(row,row['grant_id']),'content':base64.urlsafe_b64encode(raw).decode().rstrip('=')}
