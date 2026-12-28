-- Fictional demo records for an empty, migrated Requests database.
-- Load once while preparing the reset image. No sign-in data or outgoing mail.
PRAGMA foreign_keys = ON;
BEGIN;
-- Anchor all four conversations to the same UTC day, even at midnight.
CREATE TEMP TABLE demo_days AS SELECT
 date('now','-1 day') AS day1, date('now','-2 days') AS day2,
 date('now','-3 days') AS day3, date('now','-4 days') AS day4,
 date('now','-7 days') AS day7;
INSERT INTO requests
(id,author_email,author_name,title,body,category,resource,status,created_at,updated_at) VALUES
('01KBP000000000000000000001','member@example.com','Alex Lee',
 'Wheel seized on launching trolley 3',
 'The left wheel on SBSC-TRL-003 will not turn. I left the trolley beside the ramp with a tag on the handle.',
 'maintenance','ramp','submitted',(SELECT day1 FROM demo_days) || 'T03:15:00.000000000Z',(SELECT day1 FROM demo_days) || 'T03:15:00.000000000Z'),
('01KBP000000000000000000002','member@example.com','Alex Lee',
 'A room for the junior sailing briefing',
 'Can we use the clubroom for 24 sailors and six parents if the weather turns? We only need chairs and a whiteboard.',
 'administration','clubroom','in_progress',(SELECT day2 FROM demo_days) || 'T00:40:00.000000000Z',(SELECT day2 FROM demo_days) || 'T02:20:00.000000000Z'),
('01KBP000000000000000000003','member@example.com','Alex Lee',
 'Missing rack label for training dinghy 2',
 'We returned SBSC-DGY-002 to the shed. The label had come off its rack. Could someone replace it?',
 'maintenance','dinghy','resolved',(SELECT day4 FROM demo_days) || 'T04:15:00.000000000Z',(SELECT day3 FROM demo_days) || 'T01:15:00.000000000Z'),
('01KBP000000000000000000004','member@example.com','Alex Lee',
 'Where do the spare paddles go?',
 'We found two club paddles in the race box after packing up. Where should we leave them?',
 'general','boat_shed','closed',(SELECT day7 FROM demo_days) || 'T02:15:00.000000000Z',(SELECT day7 FROM demo_days) || 'T05:00:00.000000000Z');
INSERT INTO comments (id,request_id,author_name,body,created_at) VALUES
('01KBP000000000000000000011','01KBP000000000000000000002','admin@example.com',
 'There is room for your group of 30. Which day and what time should I check on the calendar?',
 (SELECT day2 FROM demo_days) || 'T02:20:00.000000000Z'),
('01KBP000000000000000000012','01KBP000000000000000000003','admin@example.com',
 'I fitted a new label to rack 2. Can you see it from the shed door?',
 (SELECT day3 FROM demo_days) || 'T01:10:00.000000000Z'),
('01KBP000000000000000000013','01KBP000000000000000000004','admin@example.com',
 'Please hang both paddles on the blue hooks inside the boat shed.',
 (SELECT day7 FROM demo_days) || 'T03:00:00.000000000Z'),
('01KBP000000000000000000014','01KBP000000000000000000004','member@example.com',
 'Both are back on the hooks. Thank you.',
 (SELECT day7 FROM demo_days) || 'T04:55:00.000000000Z');
INSERT INTO internal_notes (id,request_id,author_name,body,created_at) VALUES
('01KBP000000000000000000021','01KBP000000000000000000002','admin@example.com',
 'Check the calendar before confirming. The whiteboard lives in the committee room.',
 (SELECT day2 FROM demo_days) || 'T02:10:00.000000000Z');
INSERT INTO status_changes (id,request_id,author_name,status,created_at) VALUES
('01KBP000000000000000000031','01KBP000000000000000000002','admin@example.com','in_progress',(SELECT day2 FROM demo_days) || 'T02:00:00.000000000Z'),
('01KBP000000000000000000032','01KBP000000000000000000003','admin@example.com','in_progress',(SELECT day4 FROM demo_days) || 'T05:00:00.000000000Z'),
('01KBP000000000000000000033','01KBP000000000000000000003','admin@example.com','resolved',(SELECT day3 FROM demo_days) || 'T01:15:00.000000000Z'),
('01KBP000000000000000000034','01KBP000000000000000000004','admin@example.com','in_progress',(SELECT day7 FROM demo_days) || 'T02:50:00.000000000Z'),
('01KBP000000000000000000035','01KBP000000000000000000004','admin@example.com','resolved',(SELECT day7 FROM demo_days) || 'T03:10:00.000000000Z'),
('01KBP000000000000000000036','01KBP000000000000000000004','member@example.com','closed',(SELECT day7 FROM demo_days) || 'T05:00:00.000000000Z');
DROP TABLE demo_days;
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
