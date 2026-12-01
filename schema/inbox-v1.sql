-- Durable arrival cursors include pre-RC messages, even after VACUUM or restore.
BEGIN IMMEDIATE;
CREATE TABLE IF NOT EXISTS inbox_arrivals (
    sequence INTEGER PRIMARY KEY AUTOINCREMENT,
    message_id TEXT NOT NULL UNIQUE REFERENCES messages(id)
);
INSERT INTO inbox_arrivals(message_id)
SELECT m.id FROM messages m WHERE m.direction='inbound'
AND NOT EXISTS(SELECT 1 FROM inbox_arrivals a WHERE a.message_id=m.id)
ORDER BY m.rowid;
CREATE TRIGGER IF NOT EXISTS inbox_arrival AFTER INSERT ON messages
WHEN NEW.direction='inbound'
BEGIN
    INSERT INTO inbox_arrivals(message_id) VALUES(NEW.id);
END;
COMMIT;
