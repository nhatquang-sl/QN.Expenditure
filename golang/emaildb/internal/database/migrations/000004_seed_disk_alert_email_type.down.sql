-- EmailQueue rows reference EmailType via FK, so queued/sent disk alerts must go first.
DELETE FROM "EmailQueue" WHERE "EmailTypeId" = 'disk_alert';
DELETE FROM "EmailType" WHERE "Id" = 'disk_alert';
