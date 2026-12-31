alter table logger.object_config
    add column if not exists version_keep integer default 0 not null;

comment on column logger.object_config.version_keep is 'number of latest records per record_id kept regardless of days_to_store, 0 disables';

update logger.object_config c
set version_keep = 10
from directory.wbt_class w
where w.id = c.object_id
  and w.name = 'schema'
  and c.version_keep = 0;

-- concurrently: run outside of a transaction
create index concurrently if not exists log_config_id_record_id_date_index
    on logger.log (config_id, record_id, date desc, id desc);

drop index concurrently if exists logger.log_config_id_index;
