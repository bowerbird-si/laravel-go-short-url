package shorturl

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMemoryStoreCopiesAndLookups(t *testing.T) {
	ctx := t.Context()
	var store MemoryStore
	end := testTime.Add(time.Hour)
	record := &ShortURL{URLKey: "key", DestinationURL: "https://example.com", DeactivatedAt: &end}
	if err := store.Create(ctx, record); err != nil {
		t.Fatal(err)
	}
	if record.ID == 0 || record.CreatedAt.IsZero() || record.UpdatedAt.IsZero() {
		t.Fatalf("missing generated columns: %+v", record)
	}
	*record.DeactivatedAt = time.Time{}
	found, err := store.FindByKey(ctx, "key")
	if err != nil || !found.DeactivatedAt.Equal(end) {
		t.Fatalf("find: %+v, %v", found, err)
	}
	*found.DeactivatedAt = time.Time{}
	matches, err := store.FindByDestinationURL(ctx, "https://example.com")
	if err != nil || len(matches) != 1 || !matches[0].DeactivatedAt.Equal(end) {
		t.Fatalf("destination lookup: %+v, %v", matches, err)
	}
	*matches[0].DeactivatedAt = time.Time{}
	exists, err := store.KeyExists(ctx, "key")
	if err != nil || !exists {
		t.Fatalf("KeyExists = %v, %v", exists, err)
	}
	exists, err = store.KeyExists(ctx, "absent")
	if err != nil || exists {
		t.Fatalf("absent KeyExists = %v, %v", exists, err)
	}
	if err := store.Create(ctx, record); !errors.Is(err, ErrKeyExists) {
		t.Fatalf("duplicate create: %v", err)
	}

	originalIP := "192.0.2.10"
	callbackErr := errors.New("abort")
	if _, _, err := store.ClaimAndRecordVisit(ctx, "key", testTime, func(*ShortURL) (*ShortURLVisit, error) {
		return nil, callbackErr
	}); !errors.Is(err, callbackErr) {
		t.Fatalf("callback error: %v", err)
	}
	originalVisit := ShortURLVisit{IPAddress: &originalIP, VisitedAt: testTime}
	link, visit, err := store.ClaimAndRecordVisit(ctx, "key", testTime, func(candidate *ShortURL) (*ShortURLVisit, error) {
		*candidate.DeactivatedAt = time.Time{}
		return &originalVisit, nil
	})
	if err != nil || visit.ID == 0 || visit.ShortURLID != record.ID || visit.CreatedAt != testTime || visit.UpdatedAt != testTime ||
		!link.DeactivatedAt.Equal(end) {
		t.Fatalf("unexpected claim: link=%+v visit=%+v error=%v", link, visit, err)
	}
	originalIP = "198.51.100.20"
	*visit.IPAddress = "203.0.113.30"
	visits, err := store.Visits(ctx, record.ID)
	if err != nil || len(visits) != 1 || *visits[0].IPAddress != "192.0.2.10" {
		t.Fatalf("Visits = %+v, %v", visits, err)
	}
	*visits[0].IPAddress = "2001:db8::1"
	visits, err = store.Visits(ctx, record.ID)
	if err != nil || *visits[0].IPAddress != "192.0.2.10" {
		t.Fatalf("mutable visit storage: %+v, %v", visits, err)
	}
	count, err := store.VisitCount(ctx, record.ID)
	if err != nil || count != 1 {
		t.Fatalf("VisitCount = %d, %v", count, err)
	}
}

func TestMemoryStoreCanceledClaimDoesNotConsume(t *testing.T) {
	store := NewMemoryStore()
	record := &ShortURL{URLKey: "key", SingleUse: true}
	if err := store.Create(t.Context(), record); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, _, err := store.ClaimAndRecordVisit(ctx, record.URLKey, testTime, func(*ShortURL) (*ShortURLVisit, error) {
		cancel()
		return &ShortURLVisit{}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("claim = %v", err)
	}
	count, err := store.VisitCount(t.Context(), record.ID)
	if err != nil || count != 0 {
		t.Fatalf("visit count = %d, %v", count, err)
	}
}
