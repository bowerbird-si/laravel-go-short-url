package shorturl

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"sync"
	"time"
)

// Store is the persistence boundary for PHP's ShortURL and ShortURLVisit models.
type Store interface {
	// Create inserts a link, filling in missing ID and timestamps. A duplicate URLKey returns ErrKeyExists.
	Create(ctx context.Context, record *ShortURL) error
	// FindByID returns a link by primary key, supporting PHP's ShortURLVisit::shortURL relationship.
	// Missing IDs return ErrNotFound.
	FindByID(ctx context.Context, id int64) (*ShortURL, error)
	// FindByKey implements PHP's ShortURL::findByKey. Missing keys return ErrNotFound.
	FindByKey(ctx context.Context, key string) (*ShortURL, error)
	// FindByDestinationURL implements PHP's ShortURL::findByDestinationURL.
	FindByDestinationURL(ctx context.Context, destinationURL string) ([]ShortURL, error)
	// KeyExists reports whether a key is already in use, as checked by PHP's Builder::checkKeyDoesNotExist.
	KeyExists(ctx context.Context, key string) (bool, error)
	// Visits implements PHP's ShortURL::visits lookup.
	Visits(ctx context.Context, shortURLID int64) ([]ShortURLVisit, error)
	// VisitCount counts PHP's ShortURL::visits records.
	VisitCount(ctx context.Context, shortURLID int64) (int64, error)
	// ClaimAndRecordVisit atomically checks availability and creates a visit, corresponding to
	// PHP's Resolver::handleVisit. The callback runs inside the claim and must return a visit
	// or an error. The clock (time.Now when nil) is sampled after locking. Neither
	// callback may call back into the store. A visit callback error aborts the claim.
	ClaimAndRecordVisit(ctx context.Context, key string, clock func() time.Time, buildVisit func(shortURL *ShortURL, now time.Time) (*ShortURLVisit, error)) (*ShortURL, *ShortURLVisit, error)
}

// MemoryStore implements Store in memory. Its zero value is ready to use.
// For example, pass &MemoryStore{} to NewBuilder and NewResolver.
type MemoryStore struct {
	mu        sync.RWMutex
	urls      map[string]ShortURL
	ids       map[int64]struct{}
	visits    map[int64][]ShortURLVisit
	consumed  map[int64]time.Time
	nextURL   int64
	nextVisit int64
}

// NewMemoryStore returns an empty MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{}
}

// Create inserts a copy of the PHP ShortURL record and fills the caller's missing fields.
func (s *MemoryStore) Create(ctx context.Context, record *ShortURL) error {
	if record == nil {
		return errors.New("shorturl: nil record")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, exists := s.urls[record.URLKey]; exists {
		return ErrKeyExists
	}

	stored := cloneURL(*record)
	if stored.ID == 0 {
		stored.ID = s.nextURL + 1
	}
	if _, exists := s.ids[stored.ID]; exists {
		return errors.New("shorturl: URL ID already exists")
	}
	s.nextURL = max(s.nextURL, stored.ID)
	now := time.Now()
	fillTimestamps(now, &stored.CreatedAt, &stored.UpdatedAt)
	if s.urls == nil {
		s.urls = make(map[string]ShortURL)
		s.ids = make(map[int64]struct{})
	}
	s.urls[stored.URLKey] = stored
	s.ids[stored.ID] = struct{}{}
	*record = cloneURL(stored)
	return nil
}

// FindByID returns a detached copy by primary key, supporting PHP's ShortURLVisit::shortURL relationship.
func (s *MemoryStore) FindByID(ctx context.Context, id int64) (*ShortURL, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, record := range s.urls {
		if record.ID == id {
			found := cloneURL(record)
			return &found, nil
		}
	}
	return nil, ErrNotFound
}

// FindByKey returns a detached copy, as in PHP's ShortURL::findByKey.
func (s *MemoryStore) FindByKey(ctx context.Context, key string) (*ShortURL, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	record, exists := s.urls[key]
	if !exists {
		return nil, ErrNotFound
	}
	record = cloneURL(record)
	return &record, nil
}

// FindByDestinationURL returns links by exact destination, as in PHP's ShortURL::findByDestinationURL.
func (s *MemoryStore) FindByDestinationURL(ctx context.Context, destinationURL string) ([]ShortURL, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var records []ShortURL
	for _, record := range s.urls {
		if record.DestinationURL == destinationURL {
			records = append(records, cloneURL(record))
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records, nil
}

// KeyExists reports a key collision as checked by PHP's Builder::checkKeyDoesNotExist.
func (s *MemoryStore) KeyExists(ctx context.Context, key string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	_, exists := s.urls[key]
	return exists, nil
}

// Visits returns detached copies of PHP's ShortURL::visits records in insertion order.
func (s *MemoryStore) Visits(ctx context.Context, shortURLID int64) ([]ShortURLVisit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	visits := s.visits[shortURLID]
	copies := make([]ShortURLVisit, len(visits))
	for i, visit := range visits {
		copies[i] = cloneVisit(visit)
	}
	return copies, nil
}

// VisitCount returns the number of records in PHP's ShortURL::visits relationship.
func (s *MemoryStore) VisitCount(ctx context.Context, shortURLID int64) (int64, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return int64(len(s.visits[shortURLID])), nil
}

// ClaimAndRecordVisit performs the access checks and visit insert of PHP's Resolver::handleVisit under one lock.
func (s *MemoryStore) ClaimAndRecordVisit(ctx context.Context, key string, clock func() time.Time, buildVisit func(*ShortURL, time.Time) (*ShortURLVisit, error)) (*ShortURL, *ShortURLVisit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	record, exists := s.urls[key]
	if !exists {
		return nil, nil, ErrNotFound
	}
	if clock == nil {
		clock = time.Now
	}
	now := clock()
	_, consumed := s.consumed[record.ID]
	switch {
	case now.Before(record.ActivatedAt):
		return nil, nil, ErrNotActivated
	case record.DeactivatedAt != nil && now.After(*record.DeactivatedAt):
		return nil, nil, ErrDeactivated
	case record.SingleUse && (consumed || len(s.visits[record.ID]) > 0):
		return nil, nil, ErrSingleUseExhausted
	}
	if buildVisit == nil {
		return nil, nil, errors.New("shorturl: nil visit callback")
	}
	snapshot := cloneURL(record)
	visit, err := buildVisit(&snapshot, now)
	if err != nil {
		return nil, nil, err
	}
	if visit == nil {
		return nil, nil, errors.New("shorturl: nil visit")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	s.nextVisit++
	storedVisit := cloneVisit(*visit)
	storedVisit.ID = s.nextVisit
	storedVisit.ShortURLID = record.ID
	fillTimestamps(now, &storedVisit.CreatedAt, &storedVisit.UpdatedAt)
	if s.visits == nil {
		s.visits = make(map[int64][]ShortURLVisit)
	}
	if record.SingleUse {
		if s.consumed == nil {
			s.consumed = make(map[int64]time.Time)
		}
		s.consumed[record.ID] = now
	}
	ApplyTrackingPolicy(record, &storedVisit)
	s.visits[record.ID] = append(s.visits[record.ID], storedVisit)
	resultURL := cloneURL(record)
	resultVisit := cloneVisit(storedVisit)
	return &resultURL, &resultVisit, nil
}

func fillTimestamps(now time.Time, createdAt, updatedAt *time.Time) {
	if createdAt.IsZero() {
		*createdAt = now
	}
	if updatedAt.IsZero() {
		*updatedAt = now
	}
}

func cloneURL(record ShortURL) ShortURL {
	record.DeactivatedAt = clonePointer(record.DeactivatedAt)
	return record
}

func cloneVisit(visit ShortURLVisit) ShortURLVisit {
	visit.IPAddress = clonePointer(visit.IPAddress)
	visit.OperatingSystem = clonePointer(visit.OperatingSystem)
	visit.OperatingSystemVersion = clonePointer(visit.OperatingSystemVersion)
	visit.Browser = clonePointer(visit.Browser)
	visit.BrowserVersion = clonePointer(visit.BrowserVersion)
	visit.RefererURL = clonePointer(visit.RefererURL)
	visit.DeviceType = clonePointer(visit.DeviceType)
	return visit
}

func clonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func isNil(value any) bool {
	switch reflected := reflect.ValueOf(value); reflected.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}
