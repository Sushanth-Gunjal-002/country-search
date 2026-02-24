package service

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"adsremedy-country-search/internal/cache"
	"adsremedy-country-search/internal/country"
	"adsremedy-country-search/internal/restcountries"

	"github.com/stretchr/testify/require"
)

type mockCountryClient struct {
	calls        int32
	block        chan struct{}
	result       country.Country
	err          error
}

func (m *mockCountryClient) SearchByName(ctx context.Context, name string) (country.Country, error) {
	atomic.AddInt32(&m.calls, 1)
	if m.block != nil {
		select {
		case <-m.block:
		case <-ctx.Done():
			return country.Country{}, ctx.Err()
		}
	}
	return m.result, m.err
}

func TestService_SearchCountry_BadRequest(t *testing.T) {
	svc, err := New(cache.NewMemoryCache(), &mockCountryClient{})
	require.NoError(t, err)

	_, err = svc.SearchCountry(context.Background(), "   ")
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrBadRequest))
}

func TestService_New_RequiresDeps(t *testing.T) {
	_, err := New(nil, &mockCountryClient{})
	require.Error(t, err)

	_, err = New(cache.NewMemoryCache(), nil)
	require.Error(t, err)
}

func TestService_SearchCountry_CachesResult(t *testing.T) {
	m := &mockCountryClient{
		result: country.Country{Name: "India"},
	}
	svc, err := New(cache.NewMemoryCache(), m)
	require.NoError(t, err)

	_, err = svc.SearchCountry(context.Background(), "India")
	require.NoError(t, err)
	require.EqualValues(t, 1, atomic.LoadInt32(&m.calls))

	_, err = svc.SearchCountry(context.Background(), "India")
	require.NoError(t, err)
	require.EqualValues(t, 1, atomic.LoadInt32(&m.calls))
}

func TestService_SearchCountry_IgnoresWrongTypeInCache(t *testing.T) {
	ca := cache.NewMemoryCache()
	ca.Set("india", "not a country struct")

	m := &mockCountryClient{result: country.Country{Name: "India"}}
	svc, err := New(ca, m)
	require.NoError(t, err)

	_, err = svc.SearchCountry(context.Background(), "India")
	require.NoError(t, err)
	require.EqualValues(t, 1, atomic.LoadInt32(&m.calls))
}

func TestService_SearchCountry_NotFound(t *testing.T) {
	m := &mockCountryClient{
		err: restcountries.ErrNotFound,
	}
	svc, err := New(cache.NewMemoryCache(), m)
	require.NoError(t, err)

	_, err = svc.SearchCountry(context.Background(), "Atlantis")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestService_SearchCountry_DedupesConcurrentMisses(t *testing.T) {
	release := make(chan struct{})
	m := &mockCountryClient{
		block:  release,
		result: country.Country{Name: "India"},
	}
	svc, err := New(cache.NewMemoryCache(), m)
	require.NoError(t, err)

	const n = 25
	var wg sync.WaitGroup
	wg.Add(n)

	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_, err := svc.SearchCountry(ctx, "India")
			errs <- err
		}()
	}

	// Allow goroutines to queue up behind the first request.
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
	require.EqualValues(t, 1, atomic.LoadInt32(&m.calls))
}

