package restcountries

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNew_InvalidBaseURL(t *testing.T) {
	_, err := New(WithBaseURL("http://"))
	require.Error(t, err)
}

func TestClient_SearchByName_EmptyName(t *testing.T) {
	c, err := New()
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "   ")
	require.Error(t, err)
}

func TestClient_SearchByName_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v3.1/name/India", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
		  {
			"name": {"common": "India"},
			"capital": ["New Delhi"],
			"currencies": {"INR": {"name": "Indian rupee", "symbol": "₹"}},
			"population": 1380004385
		  }
		]`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(
		WithBaseURL(srv.URL),
		WithHTTPClient(&http.Client{Timeout: 2 * time.Second}),
	)
	require.NoError(t, err)

	got, err := c.SearchByName(context.Background(), "India")
	require.NoError(t, err)
	require.Equal(t, "India", got.Name)
	require.Equal(t, "New Delhi", got.Capital)
	require.Equal(t, "₹", got.Currency)
	require.EqualValues(t, 1380004385, got.Population)
}

func TestClient_SearchByName_StrictDecodeFallsBackToLenient(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		// "extra" field triggers DisallowUnknownFields() failure on the first decode attempt.
		_, _ = w.Write([]byte(`[
		  {
			"name": {"common": "India"},
			"capital": ["New Delhi"],
			"currencies": {"INR": {"name": "Indian rupee", "symbol": "₹"}},
			"population": 1,
			"extra": 123
		  }
		]`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "India")
	require.NoError(t, err)
	require.EqualValues(t, 2, atomic.LoadInt32(&calls))
}

func TestClient_SearchByName_CurrencyFallsBackToCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
		  {
			"name": {"common": "X"},
			"capital": ["Y"],
			"currencies": {"AAA": {"name": "A", "symbol": ""}},
			"population": 1
		  }
		]`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	got, err := c.SearchByName(context.Background(), "X")
	require.NoError(t, err)
	require.Equal(t, "AAA", got.Currency)
}

func TestClient_SearchByName_MissingName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
		  {
			"name": {"common": ""},
			"capital": ["Y"],
			"currencies": {"AAA": {"name": "A", "symbol": ""}},
			"population": 1
		  }
		]`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "X")
	require.Error(t, err)
}

func TestClient_SearchByName_NotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "Atlantis")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestClient_SearchByName_EmptyArrayIsNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "Anything")
	require.ErrorIs(t, err, ErrNotFound)
}

func TestClient_SearchByName_LenientDecodeError(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.Header().Set("Content-Type", "application/json")
		// Unknown field forces strict decode to fail, then lenient decode also fails due to invalid JSON.
		_, _ = w.Write([]byte(`[{"name":{"common":"X"},"extra":1,`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "X")
	require.Error(t, err)
	require.EqualValues(t, 2, atomic.LoadInt32(&calls))
}

func TestClient_SearchByName_LenientNon2xx(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if n == 1 {
			w.Header().Set("Content-Type", "application/json")
			// Strict decode fails due to unknown field.
			_, _ = w.Write([]byte(`[{"name":{"common":"X"},"extra":1}]`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "X")
	require.Error(t, err)
	require.Contains(t, err.Error(), "restcountries status 500")
}

func TestClient_SearchByName_EmptyCurrenciesAllowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
		  {
			"name": {"common": "X"},
			"capital": ["Y"],
			"currencies": {},
			"population": 1
		  }
		]`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	got, err := c.SearchByName(context.Background(), "X")
	require.NoError(t, err)
	require.Equal(t, "", got.Currency)
}

func TestClient_SearchByName_FallbackFromFullText(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Query().Get("fullText") == "true" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
		  {
			"name": {"common": "India"},
			"capital": ["New Delhi"],
			"currencies": {"INR": {"name": "Indian rupee", "symbol": "₹"}},
			"population": 1
		  }
		]`))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "India")
	require.NoError(t, err)
	require.EqualValues(t, 2, atomic.LoadInt32(&calls))
}

func TestClient_SearchByName_Non2xxIncludesBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("rate limited"))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "India")
	require.Error(t, err)
	require.Contains(t, err.Error(), "rate limited")
}

func TestClient_SearchByName_Non2xxBodyTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(make([]byte, 70*1024)))
	}))
	t.Cleanup(srv.Close)

	c, err := New(WithBaseURL(srv.URL))
	require.NoError(t, err)

	_, err = c.SearchByName(context.Background(), "India")
	require.Error(t, err)
	require.Contains(t, err.Error(), "failed reading body")
}

