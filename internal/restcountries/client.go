package restcountries

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"adsremedy-country-search/internal/country"
	ihttputil "adsremedy-country-search/internal/httputil"
)

var (
	ErrNotFound = errors.New("country not found")
)

type CountryClient interface {
	SearchByName(ctx context.Context, name string) (country.Country, error)
}

type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
	logger     *slog.Logger
}

type Option func(*Client)

func WithBaseURL(raw string) Option {
	return func(c *Client) {
		if u, err := url.Parse(raw); err == nil {
			c.baseURL = u
		}
	}
}

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

func WithLogger(l *slog.Logger) Option {
	return func(c *Client) {
		if l != nil {
			c.logger = l
		}
	}
}

func New(opts ...Option) (*Client, error) {
	u, _ := url.Parse("https://restcountries.com/")
	c := &Client{
		baseURL: u,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		logger: slog.Default(),
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.baseURL == nil || c.baseURL.Scheme == "" || c.baseURL.Host == "" {
		return nil, fmt.Errorf("invalid base url")
	}
	return c, nil
}

func (c *Client) SearchByName(ctx context.Context, name string) (country.Country, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return country.Country{}, fmt.Errorf("name is required")
	}

	// Prefer deterministic matches, but fall back to broader search.
	out, err := c.search(ctx, name, true)
	if err == nil {
		return out, nil
	}
	if errors.Is(err, ErrNotFound) {
		return c.search(ctx, name, false)
	}
	return country.Country{}, err
}

func (c *Client) search(ctx context.Context, name string, fullText bool) (country.Country, error) {
	u := *c.baseURL
	u.Path = path.Join(u.Path, "/v3.1/name/", url.PathEscape(name))
	q := u.Query()
	if fullText {
		q.Set("fullText", "true")
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return country.Country{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return country.Country{}, fmt.Errorf("request restcountries: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return country.Country{}, ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		b, readErr := ihttputil.ReadAllLimit(resp.Body, 64*1024)
		if readErr != nil {
			return country.Country{}, fmt.Errorf("restcountries status %d (and failed reading body): %w", resp.StatusCode, readErr)
		}
		return country.Country{}, fmt.Errorf("restcountries status %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}

	var decoded []restCountry
	dec := json.NewDecoder(resp.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&decoded); err != nil {
		// REST Countries occasionally adds fields; keep decoding resilient by retrying without DisallowUnknownFields.
		// This avoids brittle failures while keeping strong typing on the parts we care about.
		_ = resp.Body.Close()
		return c.decodeLenient(ctx, u.String())
	}
	return toCountry(decoded)
}

func (c *Client) decodeLenient(ctx context.Context, urlStr string) (country.Country, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, urlStr, nil)
	if err != nil {
		return country.Country{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return country.Country{}, fmt.Errorf("request restcountries: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return country.Country{}, fmt.Errorf("restcountries status %d", resp.StatusCode)
	}
	var decoded []restCountry
	dec := json.NewDecoder(resp.Body)
	if err := dec.Decode(&decoded); err != nil {
		return country.Country{}, fmt.Errorf("decode restcountries response: %w", err)
	}
	return toCountry(decoded)
}

type restCountry struct {
	Name struct {
		Common string `json:"common"`
	} `json:"name"`
	Capital    []string                    `json:"capital"`
	Currencies map[string]restCurrency     `json:"currencies"`
	Population int64                       `json:"population"`
}

type restCurrency struct {
	Name   string `json:"name"`
	Symbol string `json:"symbol"`
}

func toCountry(decoded []restCountry) (country.Country, error) {
	if len(decoded) == 0 {
		return country.Country{}, ErrNotFound
	}
	rc := decoded[0]
	out := country.Country{
		Name:       strings.TrimSpace(rc.Name.Common),
		Population: rc.Population,
	}
	if len(rc.Capital) > 0 {
		out.Capital = strings.TrimSpace(rc.Capital[0])
	}
	out.Currency = pickCurrency(rc.Currencies)

	if out.Name == "" {
		return country.Country{}, fmt.Errorf("invalid restcountries response: missing name")
	}
	return out, nil
}

func pickCurrency(m map[string]restCurrency) string {
	for code, cur := range m {
		if s := strings.TrimSpace(cur.Symbol); s != "" {
			return s
		}
		return code
	}
	return ""
}

