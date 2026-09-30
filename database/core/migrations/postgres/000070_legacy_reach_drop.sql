-- Legacy reach tables with no delivery path to terminals: cloud pushes and their receipts,
-- announcements with their tasks and receipts, and site notifications nothing read or wrote.
-- In-client messages (000069) replace them; there is no data to carry over.

DROP TABLE IF EXISTS cloud_push_receipts;
DROP TABLE IF EXISTS cloud_pushes;
DROP TABLE IF EXISTS announcement_receipts;
DROP TABLE IF EXISTS announcement_tasks;
DROP TABLE IF EXISTS announcements;
DROP TABLE IF EXISTS notifications;