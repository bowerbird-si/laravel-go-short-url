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
	record := &ShortURL{
		URLKey: "key", DestinationURL: "https://example.com", DeactivatedAt: &end,
		TrackVisits: true, TrackBrowser: true,
	}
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
	if _, _, err := store.ClaimAndRecordVisit(ctx, "key", func() time.Time { return testTime }, func(*ShortURL, time.Time) (*ShortURLVisit, error) {
		return nil, callbackErr
	}); !errors.Is(err, callbackErr) {
		t.Fatalf("callback error: %v", err)
	}
	browser := "Example Browser"
	originalVisit := ShortURLVisit{IPAddress: &originalIP, Browser: &browser}
	link, visit, err := store.ClaimAndRecordVisit(ctx, "key", func() time.Time { return testTime }, func(candidate *ShortURL, now time.Time) (*ShortURLVisit, error) {
		*candidate.DeactivatedAt = time.Time{}
		candidate.TrackIPAddress = true
		originalVisit.VisitedAt = now
		return &originalVisit, nil
	})
	if err != nil || visit.ID == 0 || visit.ShortURLID != record.ID || visit.CreatedAt != testTime || visit.UpdatedAt != testTime ||
		!link.DeactivatedAt.Equal(end) || visit.IPAddress != nil || originalVisit.IPAddress == nil || visit.Browser == nil {
		t.Fatalf("unexpected claim: link=%+v visit=%+v error=%v", link, visit, err)
	}
	*visit.Browser = "Modified result"
	browser = "Modified callback input"
	visits, err := store.Visits(ctx, record.ID)
	if err != nil || len(visits) != 1 || visits[0].IPAddress != nil || visits[0].Browser == nil || *visits[0].Browser != "Example Browser" || !visits[0].VisitedAt.Equal(testTime) {
		t.Fatalf("Visits = %+v, %v", visits, err)
	}
	*visits[0].Browser = "Modified lookup"
	visits, err = store.Visits(ctx, record.ID)
	if err != nil || *visits[0].Browser != "Example Browser" {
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
	_, _, err := store.ClaimAndRecordVisit(ctx, record.URLKey, func() time.Time { return testTime }, func(*ShortURL, time.Time) (*ShortURLVisit, error) {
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

func TestMemoryStoreChecksTimeAfterLock(t *testing.T) {
	store := NewMemoryStore()
	expiry := testTime.Add(time.Second)
	record := &ShortURL{URLKey: "expiring", DeactivatedAt: &expiry}
	if err := store.Create(t.Context(), record); err != nil {
		t.Fatal(err)
	}
	now := testTime
	store.mu.Lock()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		_, _, err := store.ClaimAndRecordVisit(t.Context(), record.URLKey, func() time.Time {
			if store.mu.TryLock() {
				store.mu.Unlock()
				t.Error("clock called without the claim lock")
			}
			return now
		}, func(*ShortURL, time.Time) (*ShortURLVisit, error) {
			t.Error("visit callback ran after expiry")
			return &ShortURLVisit{}, nil
		})
		done <- err
	}()
	<-started
	now = expiry.Add(time.Second)
	store.mu.Unlock()
	if err := <-done; !errors.Is(err, ErrDeactivated) {
		t.Fatalf("claim = %v, want ErrDeactivated", err)
	}
}
