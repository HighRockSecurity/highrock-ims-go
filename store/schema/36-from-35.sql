/* Add a HIDDEN flag to EVENT, mirroring INCIDENT_TYPE.HIDDEN. Hiding an event
   removes it from default event lists (nav dropdown, non-admin views) without
   revoking any existing EVENT_ACCESS grants — anyone who already has access
   can still reach it directly, and admins can always see/manage/unhide it. */

alter table `EVENT`
    add column `HIDDEN` boolean not null default false
;

update `SCHEMA_INFO`
set `VERSION` = 36
where true;
