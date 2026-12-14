package shorturl

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

var testTime = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

func builderForTest(t *testing.T, store Store, cfg Config, opts ...BuilderOption) *Builder {
	t.Helper()
	opts = append(opts, WithClock(func() time.Time { return testTime }))
	builder, err := NewBuilder(store, cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return builder
}

func TestBuilderFluentOptionsAndReset(t *testing.T) {
	store := NewMemoryStore()
	cfg := DefaultConfig()
	cfg.DefaultURL = "https://links.example/root/"
	cfg.AppURL = "https://fallback.example"
	cfg.Prefix = "/"
	b := builderForTest(t, store, cfg)
	activate, deactivate := testTime.Add(time.Hour), testTime.Add(2*time.Hour)
	callbackRuns := 0
	b.DestinationURL("HTTP://example.com/p?q=http://other.example").
		URLKey("my key").SingleUse(true).Secure(true).ForwardQueryParams(true).
		TrackVisits(false).TrackIPAddress(false).TrackOperatingSystem(false).
		TrackOperatingSystemVersion(false).TrackBrowser(false).TrackBrowserVersion(false).
		TrackRefererURL(false).TrackDeviceType(false).RedirectStatusCode(307).
		ActivateAt(activate).DeactivateAt(deactivate).
		BeforeCreate(func(_ *ShortURL) { callbackRuns++ }).
		When(false, func(_ *Builder) { t.Error("unexpected When") }).
		When(true, func(b *Builder) { b.TrackDeviceType(true) }).
		Unless(true, func(_ *Builder) { t.Error("unexpected Unless") }).
		Unless(false, func(b *Builder) { b.TrackBrowser(true) })

	check := func(r *ShortURL) {
		t.Helper()
		if r.DestinationURL != "https://example.com/p?q=http://other.example" ||
			r.DefaultShortURL != "https://links.example/root/my+key" || r.URLKey != "my+key" ||
			!r.SingleUse || !r.ForwardQueryParams || r.RedirectStatusCode != 307 ||
			r.TrackingEnabled() || !reflect.DeepEqual(r.TrackingFields(), []string{"browser", "device_type"}) ||
			!r.ActivatedAt.Equal(activate) || r.DeactivatedAt == nil || !r.DeactivatedAt.Equal(deactivate) {
			t.Fatalf("unexpected record: %+v", r)
		}
	}
	preview, err := b.ToRecord()
	if err != nil || preview.ID != 0 || callbackRuns != 0 {
		t.Fatalf("ToRecord: %+v, %v, callback runs %d", preview, err, callbackRuns)
	}
	check(preview)
	*preview.DeactivatedAt = testTime
	record, err := b.Make(t.Context())
	if err != nil || record.ID == 0 || callbackRuns != 1 {
		t.Fatalf("Make: %+v, %v, callback runs %d", record, err, callbackRuns)
	}
	check(record)

	record, err = b.DestinationURL("http://example.com").URLKey("new").Make(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if record.SingleUse || record.ForwardQueryParams || record.RedirectStatusCode != 301 ||
		!record.TrackingEnabled() || len(record.TrackingFields()) != 7 || !record.TrackOperatingSystemVersion ||
		record.DestinationURL != "https://example.com" || !record.ActivatedAt.Equal(testTime) ||
		record.DeactivatedAt != nil || callbackRuns != 1 {
		t.Fatalf("defaults were not restored: %+v", record)
	}
}

func TestBuilderValidation(t *testing.T) {
	cfg := DefaultConfig()
	if _, err := NewBuilder(nil, cfg); !errors.Is(err, ErrNilStore) {
		t.Fatal(err)
	}
	if _, err := NewBuilder((*MemoryStore)(nil), cfg); !errors.Is(err, ErrNilStore) {
		t.Fatal(err)
	}
	if _, err := NewBuilder(NewMemoryStore(), Config{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		set  func(*Builder)
		want error
	}{
		{"missing destination", func(*Builder) {}, ErrMissingDestinationURL},
		{"unsafe destination", func(b *Builder) { b.DestinationURL("javascript:alert(1)").RedirectStatusCode(200) }, ErrInvalidDestinationURL},
		{"invalid status", func(b *Builder) { b.RedirectStatusCode(400) }, ErrInvalidRedirectStatusCode},
		{"past activation", func(b *Builder) { b.ActivateAt(testTime.Add(-time.Nanosecond)) }, ErrInvalidActivationTime},
		{"past deactivation", func(b *Builder) { b.DeactivateAt(testTime.Add(-time.Nanosecond)) }, ErrInvalidDeactivationTime},
		{"reversed window", func(b *Builder) { b.DeactivateAt(testTime).ActivateAt(testTime.Add(time.Second)) }, ErrInvalidDeactivationTime},
		{"path key", func(b *Builder) { b.URLKey("../bad") }, ErrInvalidURLKey},
		{"negative seed", func(b *Builder) { b.GenerateKeyUsing(-1) }, ErrInvalidSeed},
		{"nil generator", func(b *Builder) { b.KeyGenerator(nil) }, ErrKeyGenerationFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg.AppURL = "https://fallback.example/"
			b := builderForTest(t, NewMemoryStore(), cfg)
			tc.set(b)
			if _, err := b.ToRecord(); !errors.Is(err, tc.want) {
				t.Errorf("ToRecord = %v, want %v", err, tc.want)
			}
			if _, err := b.Make(t.Context()); !errors.Is(err, tc.want) {
				t.Errorf("Make = %v, want %v", err, tc.want)
			}
			record, err := b.ResetOptions().DestinationURL("http://example.com").Secure(false).URLKey("key").ToRecord()
			if err != nil || record.DestinationURL != "http://example.com" || record.DefaultShortURL != "https://fallback.example/short/key" {
				t.Fatalf("ResetOptions = %+v, %v", record, err)
			}
		})
	}
}

func TestBuilderBeforeCreateValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*ShortURL)
		want error
	}{
		{"destination", func(r *ShortURL) { r.DestinationURL = "data:text/html,Example" }, ErrInvalidDestinationURL},
		{"status", func(r *ShortURL) { r.RedirectStatusCode = 200 }, ErrInvalidRedirectStatusCode},
		{"key", func(r *ShortURL) { r.URLKey = "%2e%2e" }, ErrInvalidURLKey},
		{"escaped slash", func(r *ShortURL) { r.URLKey = "%2F" }, ErrInvalidURLKey},
		{"window", func(r *ShortURL) { past := testTime.Add(-time.Second); r.DeactivatedAt = &past }, ErrInvalidDeactivationTime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := NewMemoryStore()
			b := builderForTest(t, store, DefaultConfig())
			_, err := b.DestinationURL("https://example.com").URLKey("key").BeforeCreate(tc.edit).Make(t.Context())
			if !errors.Is(err, tc.want) {
				t.Fatalf("Make = %v, want %v", err, tc.want)
			}
			if _, err := store.FindByKey(t.Context(), "key"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("unexpected store state: %v", err)
			}
		})
	}
	b := builderForTest(t, NewMemoryStore(), DefaultConfig())
	record, err := b.DestinationURL("https://example.com").URLKey("key").
		BeforeCreate(func(r *ShortURL) {
			r.URLKey = "edited+key"
			r.DestinationURL = "http://other.example"
		}).Make(t.Context())
	if err != nil || record.URLKey != "edited+key" || record.DefaultShortURL != "/short/edited+key" ||
		record.DestinationURL != "https://other.example" {
		t.Fatalf("callback result = %+v, %v", record, err)
	}
}

type sequenceGenerator struct {
	random []string
	calls  int
	seeds  []int64
}

func (g *sequenceGenerator) GenerateRandom() (string, error) {
	index := g.calls
	g.calls++
	if index >= len(g.random) {
		return "", ErrKeyGenerationFailed
	}
	return g.random[index], nil
}

func (g *sequenceGenerator) GenerateKeyUsing(seed int64) (string, error) {
	g.seeds = append(g.seeds, seed)
	return "seeded", nil
}

type raceStore struct {
	*MemoryStore
	creates int
	fail    func(int) error
}

func (s *raceStore) Create(ctx context.Context, record *ShortURL) error {
	s.creates++
	if err := s.fail(s.creates); err != nil {
		return err
	}
	return s.MemoryStore.Create(ctx, record)
}

func TestBuilderCollisionRetries(t *testing.T) {
	ctx := t.Context()
	store := &raceStore{
		MemoryStore: NewMemoryStore(),
		fail: func(attempt int) error {
			if attempt == 1 {
				return errors.Join(errors.New("simulated unique constraint race"), ErrKeyExists)
			}
			return nil
		},
	}
	if err := store.MemoryStore.Create(ctx, &ShortURL{URLKey: "taken"}); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.MaxKeyRetries = 3
	g := &sequenceGenerator{random: []string{"taken", "raced", "fresh"}}
	b := builderForTest(t, store, cfg, WithKeyGenerator(g))
	b.DestinationURL("https://example.com").BeforeCreate(func(record *ShortURL) {
		if record.RedirectStatusCode != 301 {
			t.Error("callback edits leaked into retry")
		}
		record.RedirectStatusCode = 308
	})
	record, err := b.Make(ctx)
	if err != nil || record.URLKey != "fresh" || record.RedirectStatusCode != 308 || g.calls != 3 || store.creates != 2 {
		t.Fatalf("record=%+v err=%v generator calls=%d creates=%d", record, err, g.calls, store.creates)
	}

	// Explicit and seeded keys use exactly one attempt, including insert-time races.
	store.fail = func(int) error { return ErrKeyExists }
	if _, err := b.DestinationURL("https://example.com").URLKey("explicit").Make(ctx); !errors.Is(err, ErrKeyExists) || store.creates != 3 {
		t.Fatalf("explicit insert race: %v, creates %d", err, store.creates)
	}
	if _, err := b.ResetOptions().DestinationURL("https://example.com").GenerateKeyUsing(7).Make(ctx); !errors.Is(err, ErrKeyExists) ||
		store.creates != 4 || !reflect.DeepEqual(g.seeds, []int64{7}) {
		t.Fatalf("seeded insert race: %v, creates %d, seeds %v", err, store.creates, g.seeds)
	}
	repeating := &sequenceGenerator{random: []string{"taken", "taken", "taken", "unreachable"}}
	_, err = b.ResetOptions().DestinationURL("https://example.com").KeyGenerator(repeating).GenerateKeyUsing(0).Make(ctx)
	if !errors.Is(err, ErrKeyGenerationFailed) || !errors.Is(err, ErrKeyExists) || repeating.calls != 3 || store.creates != 4 {
		t.Fatalf("retry exhaustion: %v, calls %d, creates %d", err, repeating.calls, store.creates)
	}

	failure := errors.New("storage unavailable")
	store.fail = func(int) error { return failure }
	_, err = b.ResetOptions().DestinationURL("https://example.com").
		KeyGenerator(&sequenceGenerator{random: []string{"fresh2"}}).Make(ctx)
	if !errors.Is(err, failure) || store.creates != 5 {
		t.Fatalf("unexpected storage error: %v, creates %d", err, store.creates)
	}
}
