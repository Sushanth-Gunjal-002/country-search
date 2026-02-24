package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"adsremedy-country-search/internal/cache"
	"adsremedy-country-search/internal/country"
	"adsremedy-country-search/internal/restcountries"
	"adsremedy-country-search/internal/service"

	"github.com/stretchr/testify/require"
)

type testClient struct {
	calls  int32
	result country.Country
	err    error
}

func (c *testClient) SearchByName(_ context.Context, _ string) (country.Country, error) {
	atomic.AddInt32(&c.calls, 1)
	return c.result, c.err
}

func TestHandler_Search_BadRequest(t *testing.T) {
	// Use real service behavior for validation.
	svc, err := service.New(cache.NewMemoryCache(), &testClient{result: country.Country{Name: "X"}})
	require.NoError(t, err)
	h := NewHandler(svc)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/countries/search", nil)
	h.Routes().ServeHTTP(rr, req)

	require.Equal(t, http.StatusBadRequest, rr.Code)
	var body map[string]string
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	require.Contains(t, body["error"], "name is required")
}

func TestHandler_Search_SuccessAndCaches(t *testing.T) {
	tc := &testClient{result: country.Country{Name: "India", Capital: "New Delhi", Currency: "₹", Population: 1}}
	svc, err := service.New(cache.NewMemoryCache(), tc)
	require.NoError(t, err)
	h := NewHandler(svc)

	// First call => hits client.
	rr1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/api/countries/search?name=India", nil)
	h.Routes().ServeHTTP(rr1, req1)
	require.Equal(t, http.StatusOK, rr1.Code)

	// Second call => served from cache.
	rr2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/countries/search?name=India", nil)
	h.Routes().ServeHTTP(rr2, req2)
	require.Equal(t, http.StatusOK, rr2.Code)

	require.EqualValues(t, 1, atomic.LoadInt32(&tc.calls))
}

func TestHandler_Search_NotFound(t *testing.T) {
	tc := &testClient{err: restcountries.ErrNotFound}
	svc, err := service.New(cache.NewMemoryCache(), tc)
	require.NoError(t, err)
	h := NewHandler(svc)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/countries/search?name=Atlantis", nil)
	h.Routes().ServeHTTP(rr, req)

	require.Equal(t, http.StatusNotFound, rr.Code)
}

type blockingClient struct{}

func (blockingClient) SearchByName(ctx context.Context, _ string) (country.Country, error) {
	<-ctx.Done()
	return country.Country{}, ctx.Err()
}

func TestHandler_Search_Timeout(t *testing.T) {
	svc, err := service.New(cache.NewMemoryCache(), blockingClient{})
	require.NoError(t, err)
	h := NewHandler(svc, WithTimeout(10*time.Millisecond))

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/countries/search?name=India", nil)
	h.Routes().ServeHTTP(rr, req)

	require.Equal(t, http.StatusGatewayTimeout, rr.Code)
}

func TestHandler_Search_UpstreamError(t *testing.T) {
	tc := &testClient{err: errors.New("boom")}
	svc, err := service.New(cache.NewMemoryCache(), tc)
	require.NoError(t, err)
	h := NewHandler(svc)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/countries/search?name=India", nil)
	h.Routes().ServeHTTP(rr, req)

	require.Equal(t, http.StatusBadGateway, rr.Code)
}
