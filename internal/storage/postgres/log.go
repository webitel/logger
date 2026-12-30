package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/georgysavva/scany/v2/pgxscan"
	"github.com/jackc/pgx/v5"

	"github.com/webitel/webitel-go-kit/pkg/sqlkit/order"

	"github.com/webitel/logger/internal/model"
	"github.com/webitel/logger/internal/storage"
	storageerrors "github.com/webitel/logger/internal/storage/errors"
)

var (
	logFieldsSelectMap = map[string]string{
		model.LogFields.Id:       "log.id",
		model.LogFields.UserIp:   "log.user_ip",
		model.LogFields.Action:   "log.action",
		model.LogFields.ConfigId: "log.config_id",
		model.LogFields.Date:     "log.date",
		model.LogFields.NewState: "log.new_state",

		// [combined alias]
		model.LogFields.Object: "log.object_name, object_config.object_id",
		model.LogFields.User:   "log.user_id created_by_id, coalesce(wbt_user.name::varchar, wbt_user.username::varchar) as created_by_name",
		model.LogFields.Record: "log.record_id",
	}
	logFieldsFilterMap = map[string]string{
		model.LogFields.Id:       "log.id",
		model.LogFields.User:     "log.user_id",
		model.LogFields.UserIp:   "log.user_ip",
		model.LogFields.Action:   "log.action",
		model.LogFields.ConfigId: "log.config_id",
		model.LogFields.Date:     "log.date",
		model.LogFields.NewState: "log.new_state",
		model.LogFields.Object:   "object_config.object_id",
		model.LogFields.User:     "log.user_id",
		model.LogFields.Record:   "log.record_id",
	}
	logFieldsSortMap = map[string]string{
		model.LogFields.Id:       "log.id",
		model.LogFields.UserIp:   "log.user_ip",
		model.LogFields.Action:   "log.action",
		model.LogFields.ConfigId: "log.config_id",
		model.LogFields.Date:     "log.date",
		model.LogFields.NewState: "log.new_state",
		"user_id":                "log.user_id",

		// Lookup columns -- order by name
		model.LogFields.Object: "log.object_name",
		model.LogFields.User:   "created_by_name",
		model.LogFields.Record: "record_name",
	}

	logSorter = order.New(order.Columns(logFieldsSortMap))

	recordTableMap = map[string]*storage.Table{
		"cc_queue": {
			Path:       "call_center.cc_queue",
			NameColumn: "name",
		},
		"schema": {
			Path:       "flow.acr_routing_scheme",
			NameColumn: "name",
		},
		"users": {
			Path:       "directory.wbt_user",
			NameColumn: "name",
		},
		"calendars": {
			Path:       "flow.calendar",
			NameColumn: "name",
		},
		"cc_list": {
			Path:       "call_center.cc_list",
			NameColumn: "name",
		},
		"cc_team": {
			Path:       "call_center.cc_team",
			NameColumn: "name",
		},
		// no name field??
		//"cc_agent": {
		//	Path:       "call_center.cc_agent",
		//	NameColumn: "name",
		//},
		"cc_resource": {
			Path:       "call_center.cc_outbound_resource",
			NameColumn: "name",
		},
		"cc_resource_group": {
			Path:       "call_center.cc_outbound_resource_group",
			NameColumn: "name",
		},
		"chat_bots": {
			Path:       "chat.bot",
			NameColumn: "name",
		},
	}
)

func init() {
	v, ok := logFieldsSelectMap[model.LogFields.Record]
	if ok {
		v += ", (case "
		for objectName, table := range recordTableMap {
			v += fmt.Sprintf("when log.object_name = '%s' then (select %s.%s from %[2]s where id::text = record_id) ", objectName, table.Path, table.NameColumn)
		}
		v += " end) record_name"
	}
	logFieldsSelectMap[model.LogFields.Record] = v
}

type Log struct {
	storage *Store
}

func newLogStore(store *Store) (storage.LogStore, error) {
	if store == nil {
		return nil, errors.New("error creating log interface to the log table, main store is nil")
	}
	return &Log{storage: store}, nil
}

func (c *Log) Select(ctx context.Context, opt *model.SearchOptions, filters any) ([]*model.Log, error) {
	db, err := c.storage.Database()
	if err != nil {
		return nil, err
	}

	query, err := c.GetQueryBaseFromSearchOptions(opt)
	if err != nil {
		return nil, err
	}

	base, err := storage.ApplyFiltersToBuilderBulk(query, logFieldsFilterMap, filters)
	if err != nil {
		return nil, err
	}

	sb, ok := base.(sq.SelectBuilder)
	if !ok {
		return nil, fmt.Errorf("base query has incorrect type: %T", base)
	}

	stmt, args, err := sb.ToSql()
	if err != nil {
		return nil, err
	}

	var logs []*model.Log
	if err = pgxscan.Select(ctx, db, &logs, stmt, args...); err != nil {
		return nil, err
	}

	return logs, nil
}

func (c *Log) Get(ctx context.Context, id int) (*model.Log, error) {
	db, err := c.storage.Database()
	if err != nil {
		return nil, err
	}
	base := c.GetQueryBase(c.getFields()).
		Where(sq.Eq{logFieldsFilterMap[model.LogFields.Id]: id})
	query, args, err := base.ToSql()
	if err != nil {
		return nil, err
	}
	var log model.Log
	err = pgxscan.Get(ctx, db, &log, query, args...)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, storageerrors.NewDBNotFoundError("postgres.log.get.not_found", fmt.Sprintf("log id %d not found", id))
		}
		return nil, err
	}
	return &log, nil
}

func (c *Log) Insert(ctx context.Context, log *model.Log, domainId int) error {
	_, err := c.InsertBulk(ctx, []*model.Log{log}, domainId)
	if err != nil {
		return err
	}
	return nil
}

func (c *Log) InsertBulk(ctx context.Context, logs []*model.Log, domainId int) (int, error) {
	db, appErr := c.storage.Database()
	if appErr != nil {
		return 0, appErr
	}
	base := sq.Insert("logger.log").Columns("date", "action", "user_id", "user_ip", "new_state", "record_id", "config_id", "object_name").PlaceholderFormat(sq.Dollar)
	for _, log := range logs {
		base = base.Values(log.Date, log.Action, log.Author.GetId(), log.UserIp, log.NewState, log.Record.GetId(), sq.Expr("(SELECT object_config.id FROM logger.object_config INNER JOIN directory.wbt_class ON object_config.object_id = wbt_class.id WHERE object_config.domain_id = ? AND wbt_class.name = ?)", domainId, log.Object.GetName()), log.Object.GetName())
	}
	query, args, err := base.ToSql()
	if err != nil {
		return 0, err
	}
	tag, err := db.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil

}

func (c *Log) Delete(ctx context.Context, earlierThan time.Time, configId int, versionKeep int) (int, error) {
	db, err := c.storage.Database()
	if err != nil {
		return 0, err
	}

	query := `DELETE FROM logger.log WHERE log.date < $1 AND log.config_id = $2 `
	args := []any{earlierThan, configId}
	if versionKeep > 0 {
		query = `DELETE FROM logger.log l
			USING (SELECT id,
						  row_number() OVER w rn,
						  first_value(action) OVER w last_action
				   FROM logger.log
				   WHERE config_id = $2
					 AND record_id IN (SELECT record_id FROM logger.log WHERE config_id = $2 AND date < $1)
				   WINDOW w AS (PARTITION BY record_id ORDER BY date DESC, id DESC)) r
			WHERE l.id = r.id AND l.date < $1 AND l.config_id = $2
			  AND (r.rn > $3 OR r.last_action = 'delete')`
		args = append(args, versionKeep)
	}
	tag, err := db.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), err
}

func (c *Log) GetQueryBaseFromSearchOptions(opt *model.SearchOptions) (sq.SelectBuilder, error) {
	if opt == nil {
		return c.GetQueryBase(c.getFields()), nil
	}

	fields, err := selectColumns(logFieldsSelectMap, opt.Fields)
	if err != nil {
		return sq.SelectBuilder{}, err
	}

	if len(fields) == 0 {
		fields = c.getFields()
	}

	base := c.GetQueryBase(fields)
	if opt.Search != "" {
		base = base.Where(sq.Like{"user_ip": opt.Search + "%"})
	}

	clause, err := orderBy(logSorter, opt.Sort)
	if err != nil {
		return sq.SelectBuilder{}, err
	}

	if clause != "" {
		base = base.OrderBy(clause)
	}

	offset := (opt.Page - 1) * opt.Size
	if offset < 0 {
		offset = 0
	}
	if opt.Size != 0 {
		base = base.Limit(uint64(opt.Size + 1))
	}

	return base.Offset(uint64(offset)), nil
}

func (c *Log) GetQueryBase(fields []string) sq.SelectBuilder {
	base := sq.Select(fields...).
		From("logger.log").
		JoinClause("LEFT JOIN directory.wbt_user ON wbt_user.id = log.user_id").
		JoinClause("LEFT JOIN logger.object_config ON object_config.id = log.config_id").
		PlaceholderFormat(sq.Dollar)

	return base
}

func (c *Log) getFields() []string {
	var fields []string
	for _, value := range logFieldsSelectMap {
		fields = append(fields, value)
	}
	return fields
}
