package laravelshorturl

import (
	"context"
	"errors"
	"time"

	"github.com/bowerbird-si/laravel-go-short-url"
	"go.laravel.com/db"
)

// DBStore persists PHP's ShortURL and ShortURLVisit models using Laravel for Go.
// The zero value uses the database carried by the context.
type DBStore struct {
	// Connection selects a named application database. Standalone callers
	// supply their database directly with db.DB.Context.
	Connection string
}

var _ shorturl.Store = (*DBStore)(nil)

// Create inserts a ShortURL and sets its ID and timestamps, as PHP's Builder::make does.
func (s *DBStore) Create(ctx context.Context, record *shorturl.ShortURL) error {
	ctx = databaseContext(ctx, s.Connection)
	created, updated := writeTimestamps(time.Now(), record.CreatedAt, record.UpdatedAt)
	var activated *time.Time
	if !record.ActivatedAt.IsZero() {
		at := record.ActivatedAt.UTC()
		activated = &at
	}
	var deactivated *time.Time
	if record.DeactivatedAt != nil {
		at := record.DeactivatedAt.UTC()
		deactivated = &at
	}
	id, err := db.Table(urlsTable).InsertGetID(ctx, db.Values{
		"destination_url":                record.DestinationURL,
		"url_key":                        record.URLKey,
		"default_short_url":              record.DefaultShortURL,
		"single_use":                     record.SingleUse,
		"forward_query_params":           record.ForwardQueryParams,
		"track_visits":                   record.TrackVisits,
		"redirect_status_code":           record.RedirectStatusCode,
		"track_ip_address":               record.TrackIPAddress,
		"track_operating_system":         record.TrackOperatingSystem,
		"track_operating_system_version": record.TrackOperatingSystemVersion,
		"track_browser":                  record.TrackBrowser,
		"track_browser_version":          record.TrackBrowserVersion,
		"track_referer_url":              record.TrackRefererURL,
		"track_device_type":              record.TrackDeviceType,
		"activated_at":                   activated,
		"deactivated_at":                 deactivated,
		"created_at":                     created,
		"updated_at":                     updated,
	})
	if db.FailureOf(err) == db.UniqueViolation {
		return shorturl.ErrKeyExists
	}
	if err != nil {
		return err
	}
	record.ID, record.CreatedAt, record.UpdatedAt = id, created, updated
	return nil
}

// FindByID returns a ShortURL by primary key, supporting PHP's ShortURLVisit::shortURL relationship.
func (s *DBStore) FindByID(ctx context.Context, id int64) (*shorturl.ShortURL, error) {
	ctx = databaseContext(ctx, s.Connection)
	return findURL(ctx, db.Table(urlsTable).Where("id", "=", id))
}

// FindByKey returns a ShortURL by its encoded key, equivalent to PHP's ShortURL::findByKey.
func (s *DBStore) FindByKey(ctx context.Context, key string) (*shorturl.ShortURL, error) {
	ctx = databaseContext(ctx, s.Connection)
	return findURL(ctx, whereURL(ctx, "url_key", key))
}

func findURL(ctx context.Context, query *db.Query) (*shorturl.ShortURL, error) {
	row, err := query.First[urlRow](ctx)
	if db.IsNotFound(err) {
		return nil, shorturl.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	record := row.record()
	return &record, nil
}

// FindByDestinationURL returns matching links in ID order, as in PHP's ShortURL::findByDestinationURL.
func (s *DBStore) FindByDestinationURL(ctx context.Context, destinationURL string) ([]shorturl.ShortURL, error) {
	ctx = databaseContext(ctx, s.Connection)
	rows, err := whereURL(ctx, "destination_url", destinationURL).OrderBy("id").Get[urlRow](ctx)
	if err != nil {
		return nil, err
	}
	records := make([]shorturl.ShortURL, 0, len(rows))
	for _, row := range rows {
		records = append(records, row.record())
	}
	return records, nil
}

// KeyExists reports whether the encoded key is already taken, as PHP's Builder checks before insert.
func (s *DBStore) KeyExists(ctx context.Context, key string) (bool, error) {
	ctx = databaseContext(ctx, s.Connection)
	return whereURL(ctx, "url_key", key).Exists(ctx)
}

// whereURL keeps comparisons byte-exact under MySQL and MariaDB collations
// that ignore case or trailing spaces, while retaining the indexed predicate.
func whereURL(ctx context.Context, column, value string) *db.Query {
	query := db.Table(urlsTable).Where(column, "=", value)
	switch db.From(ctx).Dialect() {
	case db.MySQL, db.MariaDB:
		query = query.WhereRaw("binary "+column+" = binary ?", value)
	}
	return query
}

// Visits returns the rows in PHP's ShortURL::visits relationship in ID order.
func (s *DBStore) Visits(ctx context.Context, shortURLID int64) ([]shorturl.ShortURLVisit, error) {
	ctx = databaseContext(ctx, s.Connection)
	rows, err := visitQuery(shortURLID).OrderBy("id").Get[visitRow](ctx)
	if err != nil {
		return nil, err
	}
	visits := make([]shorturl.ShortURLVisit, 0, len(rows))
	for _, row := range rows {
		visits = append(visits, row.record())
	}
	return visits, nil
}

// VisitCount counts the rows in PHP's ShortURL::visits relationship.
func (s *DBStore) VisitCount(ctx context.Context, shortURLID int64) (int64, error) {
	count, err := visitQuery(shortURLID).Count(databaseContext(ctx, s.Connection))
	return int64(count), err
}

func visitQuery(shortURLID int64) *db.Query {
	return db.Table(visitsTable).Where("short_url_id", "=", shortURLID)
}

// ClaimAndRecordVisit implements PHP's Resolver::handleVisit with atomic access checks and insertion.
func (s *DBStore) ClaimAndRecordVisit(ctx context.Context, key string, now time.Time, buildVisit func(*shorturl.ShortURL) (*shorturl.ShortURLVisit, error)) (*shorturl.ShortURL, *shorturl.ShortURLVisit, error) {
	ctx = databaseContext(ctx, s.Connection)
	var record *shorturl.ShortURL
	var visit shorturl.ShortURLVisit
	err := db.Transaction(ctx, func(ctx context.Context) error {
		// SQLite's Laravel driver starts an immediate transaction, which
		// locks out other writers before these reads.
		var err error
		record, err = findURL(ctx, whereURL(ctx, "url_key", key).LockForUpdate())
		if err != nil {
			return err
		}
		switch {
		case now.Before(record.ActivatedAt):
			return shorturl.ErrNotActivated
		case record.DeactivatedAt != nil && now.After(*record.DeactivatedAt):
			return shorturl.ErrDeactivated
		}
		if record.SingleUse {
			// A locking count reads current rows even if a MySQL caller
			// already established a repeatable-read snapshot.
			count, err := visitQuery(record.ID).LockForUpdate().Count(ctx)
			if err != nil {
				return err
			}
			if count > 0 {
				return shorturl.ErrSingleUseExhausted
			}
		}
		if buildVisit == nil {
			return errors.New("shorturl: nil visit callback")
		}
		snapshot := *record
		if record.DeactivatedAt != nil {
			at := *record.DeactivatedAt
			snapshot.DeactivatedAt = &at
		}
		built, err := buildVisit(&snapshot)
		if err != nil {
			return err
		}
		if built == nil {
			return errors.New("shorturl: nil visit")
		}
		visit = *built
		visit.ShortURLID = record.ID
		return insertVisit(ctx, now, &visit)
	})
	if err != nil {
		return nil, nil, err
	}
	return record, &visit, nil
}

func insertVisit(ctx context.Context, now time.Time, visit *shorturl.ShortURLVisit) error {
	visit.CreatedAt, visit.UpdatedAt = writeTimestamps(now, visit.CreatedAt, visit.UpdatedAt)
	visit.VisitedAt = visit.VisitedAt.UTC()
	id, err := db.Table(visitsTable).InsertGetID(ctx, db.Values{
		"short_url_id":             visit.ShortURLID,
		"ip_address":               visit.IPAddress,
		"operating_system":         visit.OperatingSystem,
		"operating_system_version": visit.OperatingSystemVersion,
		"browser":                  visit.Browser,
		"browser_version":          visit.BrowserVersion,
		"referer_url":              visit.RefererURL,
		"device_type":              visit.DeviceType,
		"visited_at":               visit.VisitedAt,
		"created_at":               visit.CreatedAt,
		"updated_at":               visit.UpdatedAt,
	})
	visit.ID = id
	return err
}

// Override nullable database timestamps whose zero value in the core is time.Time{}.
type urlRow struct {
	shorturl.ShortURL
	ActivatedAt *time.Time
	CreatedAt   *time.Time
	UpdatedAt   *time.Time
}

func (row urlRow) record() shorturl.ShortURL {
	r := row.ShortURL
	r.ActivatedAt, r.CreatedAt, r.UpdatedAt = readTime(row.ActivatedAt), readTime(row.CreatedAt), readTime(row.UpdatedAt)
	if r.DeactivatedAt != nil {
		at := r.DeactivatedAt.UTC()
		r.DeactivatedAt = &at
	}
	return r
}

type visitRow struct {
	ID                     int64
	ShortURLID             int64 `db:"short_url_id"`
	IPAddress              *string
	OperatingSystem        *string
	OperatingSystemVersion *string
	Browser                *string
	BrowserVersion         *string
	RefererURL             *string
	DeviceType             *string
	VisitedAt              time.Time
	CreatedAt              *time.Time
	UpdatedAt              *time.Time
}

func (row visitRow) record() shorturl.ShortURLVisit {
	return shorturl.ShortURLVisit{
		ID:                     row.ID,
		ShortURLID:             row.ShortURLID,
		IPAddress:              row.IPAddress,
		OperatingSystem:        row.OperatingSystem,
		OperatingSystemVersion: row.OperatingSystemVersion,
		Browser:                row.Browser,
		BrowserVersion:         row.BrowserVersion,
		RefererURL:             row.RefererURL,
		DeviceType:             row.DeviceType,
		VisitedAt:              row.VisitedAt.UTC(),
		CreatedAt:              readTime(row.CreatedAt),
		UpdatedAt:              readTime(row.UpdatedAt),
	}
}

func readTime(value *time.Time) time.Time {
	if value == nil {
		return time.Time{}
	}
	return value.UTC()
}

func writeTimestamps(now, created, updated time.Time) (time.Time, time.Time) {
	if created.IsZero() {
		created = now
	}
	if updated.IsZero() {
		updated = now
	}
	return created.UTC(), updated.UTC()
}
