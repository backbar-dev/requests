-- Fictional demo records for an empty, migrated Requests database.
-- Load once while preparing the reset image. No sign-in data or outgoing mail.
PRAGMA foreign_keys = ON;
BEGIN;
INSERT INTO requests
(id,author_email,author_name,title,body,category,resource,status,created_at,updated_at) VALUES
('01KBP000000000000000000001','member@example.com','Alex Lee',
 'Wheel seized on launching trolley 3',
 'The left wheel on SBSC-TRL-003 will not turn. I left the trolley beside the ramp with a tag on the handle.',
 'maintenance','ramp','submitted','2026-12-12T03:15:00.000000000Z','2026-12-12T03:15:00.000000000Z'),
('01KBP000000000000000000002','member@example.com','Alex Lee',
 'A room for the junior sailing briefing',
 'Can we use the clubroom for 24 sailors and six parents if the weather turns? We only need chairs and a whiteboard.',
 'administration','clubroom','in_progress','2026-12-11T00:40:00.000000000Z','2026-12-11T02:20:00.000000000Z'),
('01KBP000000000000000000003','member@example.com','Alex Lee',
 'Missing rack label for training dinghy 2',
 'We returned SBSC-DGY-002 to the shed. The label had come off its rack. Could someone replace it?',
 'maintenance','dinghy','resolved','2026-12-09T04:15:00.000000000Z','2026-12-10T01:15:00.000000000Z'),
('01KBP000000000000000000004','member@example.com','Alex Lee',
 'Where do the spare paddles go?',
 'We found two club paddles in the race box after packing up. Where should we leave them?',
 'general','boat_shed','closed','2026-12-06T02:15:00.000000000Z','2026-12-06T05:00:00.000000000Z');
INSERT INTO comments (id,request_id,author_name,body,created_at) VALUES
('01KBP000000000000000000011','01KBP000000000000000000002','admin@example.com',
 'The room fits 30. Which day and what time should I check on the calendar?',
 '2026-12-11T02:20:00.000000000Z'),
('01KBP000000000000000000012','01KBP000000000000000000003','admin@example.com',
 'I fitted a new label to rack 2. Can you see it from the shed door?',
 '2026-12-10T01:10:00.000000000Z'),
('01KBP000000000000000000013','01KBP000000000000000000004','admin@example.com',
 'Please hang both paddles on the blue hooks inside the boat shed.',
 '2026-12-06T03:00:00.000000000Z'),
('01KBP000000000000000000014','01KBP000000000000000000004','member@example.com',
 'Both are back on the hooks. Thank you.',
 '2026-12-06T04:55:00.000000000Z');
INSERT INTO internal_notes (id,request_id,author_name,body,created_at) VALUES
('01KBP000000000000000000021','01KBP000000000000000000002','admin@example.com',
 'Check the calendar before confirming. The whiteboard lives in the committee room.',
 '2026-12-11T02:10:00.000000000Z');
INSERT INTO status_changes (id,request_id,author_name,status,created_at) VALUES
('01KBP000000000000000000031','01KBP000000000000000000002','admin@example.com','in_progress','2026-12-11T02:00:00.000000000Z'),
('01KBP000000000000000000032','01KBP000000000000000000003','admin@example.com','in_progress','2026-12-09T05:00:00.000000000Z'),
('01KBP000000000000000000033','01KBP000000000000000000003','admin@example.com','resolved','2026-12-10T01:15:00.000000000Z'),
('01KBP000000000000000000034','01KBP000000000000000000004','admin@example.com','in_progress','2026-12-06T02:50:00.000000000Z'),
('01KBP000000000000000000035','01KBP000000000000000000004','admin@example.com','resolved','2026-12-06T03:10:00.000000000Z'),
('01KBP000000000000000000036','01KBP000000000000000000004','member@example.com','closed','2026-12-06T05:00:00.000000000Z');
-- Build at reset time. Choose a Wednesday at least six days ahead in UTC.
WITH next_day(d) AS (SELECT date('now','+7 days','weekday 3')),
display(day) AS (
 SELECT 'Wednesday, ' || CAST(strftime('%d',d) AS INTEGER) || ' ' ||
 json_extract('["January","February","March","April","May","June","July","August","September","October","November","December"]',
 '$[' || (CAST(strftime('%m',d) AS INTEGER)-1) || ']') || ' ' || strftime('%Y',d) FROM next_day
),
groups_to_book(id,author,name,start,finish,needs,access) AS (VALUES
 ('01KBP000000000000000000005','admin@example.com','Sailing committee','9:00 am','10:00 am','12 guests · Room only.','8:45 am to 10:30 am'),
 ('01KBP000000000000000000006','member@example.com','Alex Lee','11:00 am','12:00 pm','24 guests · Galley required.','10:15 am to 12:00 pm')
)
INSERT INTO requests(id,author_email,author_name,title,body,category,resource,status,created_at,updated_at)
SELECT id,author,name,'Clubroom hire for ' || day || ' at ' || start,
 'Community event · ' || day || char(10) || start || ' to ' || finish || ' Melbourne time' ||
 char(10) || needs || char(10) || 'Room access · ' || access,
 'administration','clubroom','submitted',
 strftime('%Y-%m-%dT%H:%M:%S.000000000Z','now','-1 minute'),
 strftime('%Y-%m-%dT%H:%M:%S.000000000Z','now','-1 minute')
FROM groups_to_book CROSS JOIN display;
COMMIT;
