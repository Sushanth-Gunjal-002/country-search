package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"adsremedy-country-search/internal/cache"
	"adsremedy-country-search/internal/country"
	"adsremedy-country-search/internal/restcountries"
)

var (
	ErrBadRequest = errors.New("bad request")
	ErrNotFound   = errors.New("not found")
)

type Service struct {
	cache   cache.Cache
	client  restcountries.CountryClient
	inflight inflightGroup[country.Country]
}

func New(ca cache.Cache, cl restcountries.CountryClient) (*Service, error) {
	if ca == nil {
		return nil, fmt.Errorf("cache is required")
	}
	if cl == nil {
		return nil, fmt.Errorf("client is required")
	}
	return &Service{
		cache:  ca,
		client: cl,
	}, nil
}

func (s *Service) SearchCountry(ctx context.Context, name string) (country.Country, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return country.Country{}, fmt.Errorf("%w: name is required", ErrBadRequest)
	}
	key := strings.ToLower(name)

	if v, ok := s.cache.Get(key); ok {
		if cc, ok := v.(country.Country); ok {
			return cc, nil
		}
	}

	out, err := s.inflight.do(key, func() (country.Country, error) {
		// Double-check cache inside the deduplicated section.
		if v, ok := s.cache.Get(key); ok {
			if cc, ok := v.(country.Country); ok {
				return cc, nil
			}
		}

		cc, err := s.client.SearchByName(ctx, name)
		if err != nil {
			if errors.Is(err, restcountries.ErrNotFound) {
				return country.Country{}, ErrNotFound
			}
			return country.Country{}, err
		}
		s.cache.Set(key, cc)
		return cc, nil
	})
	if err != nil {
		return country.Country{}, err
	}
	return out, nil
}

