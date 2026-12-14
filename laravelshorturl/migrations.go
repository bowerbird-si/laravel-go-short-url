package laravelshorturl

import (
	"context"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

const (
	urlsTable   = "short_urls"
	visitsTable = "short_url_visits"
)

// Migrations returns the table migrations from ashallendesign/short-url.
// For a named application connection, run migrate --database on that connection
// so Laravel records the migrations on the same database as the tables.
// For a standalone db.Migrator, set its DB to the desired connection.
func Migrations(connection ...string) []db.Migration {
	var name string
	if len(connection) > 0 {
		name = connection[0]
	}
	return []db.Migration{
		{Name: "2019_12_22_015115_create_short_urls_table", Run: func(ctx context.Context) error {
			return createShortURLs(databaseContext(ctx, name))
		}},
		{Name: "2019_12_22_015214_create_short_url_visits_table", Run: func(ctx context.Context) error {
			return createVisits(databaseContext(ctx, name))
		}},
		{Name: "2026_12_14_000001_add_consumed_at_and_widen_default_short_url", Run: func(ctx context.Context) error {
			return upgradeShortURLs(databaseContext(ctx, name))
		}},
	}
}

// databaseContext preserves a transaction on the selected pool. A standalone
// context already has its connection bound by db.Migrator or db.DB.Context.
func databaseContext(ctx context.Context, name string) (selected context.Context) {
	if name == "" {
		return ctx
	}
	defer func() {
		if failure := recover(); failure != nil {
			if message, ok := failure.(string); ok && strings.HasPrefix(message, "db.Connection needs the application's context, but ctx doesn't carry it:") {
				selected = ctx
				return
			}
			panic(failure)
		}
	}()
	conn := db.From(db.Connection(ctx, name))
	return conn.Within(ctx).Context(ctx)
}

func createShortURLs(ctx context.Context) error {
	dialect := db.From(ctx).Dialect()
	return schema.Create(ctx, urlsTable, func(table *schema.Blueprint) {
		table.ID()
		table.Text("destination_url")
		key := table.String("url_key").Unique()
		if dialect == db.MySQL || dialect == db.MariaDB {
			key.Charset("utf8mb4").Collation("utf8mb4_bin")
		}
		table.Text("default_short_url")
		table.Boolean("single_use")
		table.Boolean("forward_query_params").Default(false)
		table.Boolean("track_visits")
		table.Integer("redirect_status_code").Default(301)
		table.Boolean("track_ip_address").Default(false)
		table.Boolean("track_operating_system").Default(false)
		table.Boolean("track_operating_system_version").Default(false)
		table.Boolean("track_browser").Default(false)
		table.Boolean("track_browser_version").Default(false)
		table.Boolean("track_referer_url").Default(false)
		table.Boolean("track_device_type").Default(false)
		table.Timestamp("activated_at").Nullable()
		table.Timestamp("deactivated_at").Nullable()
		table.Timestamps()
	})
}

func upgradeShortURLs(ctx context.Context) error {
	hasConsumedAt, err := schema.HasColumn(ctx, urlsTable, "consumed_at")
	if err != nil {
		return err
	}
	if err := schema.Alter(ctx, urlsTable, func(table *schema.Blueprint) {
		table.Text("default_short_url").Change()
		if !hasConsumedAt {
			table.Timestamp("consumed_at").Nullable()
		}
	}); err != nil {
		return err
	}
	// Backfill consumed_at for any already-visited single-use links (such as
	// rows imported from PHP or an earlier schema) so visit retention cleanup
	// cannot reopen them.
	_, err = db.Exec(ctx, `
		update short_urls
		set consumed_at = (
			select min(visited_at)
			from short_url_visits
			where short_url_visits.short_url_id = short_urls.id
		)
		where single_use = ?
		  and consumed_at is null
		  and exists (
			select 1
			from short_url_visits
			where short_url_visits.short_url_id = short_urls.id
		  )
	`, true)
	return err
}

func createVisits(ctx context.Context) error {
	return schema.Create(ctx, visitsTable, func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("short_url_id").References(urlsTable).CascadeOnDelete()
		table.Index("short_url_id")
		table.String("ip_address").Nullable()
		table.String("operating_system").Nullable()
		table.String("operating_system_version").Nullable()
		table.String("browser").Nullable()
		table.String("browser_version").Nullable()
		table.String("referer_url").Nullable()
		table.String("device_type").Nullable()
		table.Timestamp("visited_at")
		table.Timestamps()
	})
}
