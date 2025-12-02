package core

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"shorter-url/internal/store"
)

const (
	defaultAliasLength = 7
	maxAliasLength     = 64
	minAliasLength     = 3
	dateFormat         = "2006-01-02"
)

var (
	// ErrInvalidURL indicates a malformed or unsupported URL.
	ErrInvalidURL = errors.New("invalid url")
	// ErrAliasTaken indicates a collision for the requested alias.
	ErrAliasTaken = errors.New("alias already in use")
	// ErrAliasInvalid indicates alias violates validation rules.
	ErrAliasInvalid = errors.New("alias is invalid")
	// ErrNotFound indicates a missing link.
	ErrNotFound = errors.New("link not found")
	// ErrExpired indicates the requested link has expired.
	ErrExpired = errors.New("link expired")
	// ErrInvalidExpiry indicates the supplied expiry is invalid.
	ErrInvalidExpiry = errors.New("invalid expireAt value")
	// ErrGenerationFailed indicates alias generation failed after retries.
	ErrGenerationFailed = errors.New("failed to generate alias")
)

// Service orchestrates business logic for the URL shortener.
type Service struct {
	store *store.MemoryStore
	clock func() time.Time
}

// NewService wires dependencies for the core service layer.
func NewService(store *store.MemoryStore) *Service {
	return &Service{
		store: store,
		clock: time.Now,
	}
}

// ShortenParams describes the inputs for creating a shortened link.
type ShortenParams struct {
	URL      string
	Alias    string
	ExpireAt *time.Time
}

// Shorten creates a new shortened link.
func (s *Service) Shorten(ctx context.Context, params ShortenParams) (store.Link, error) {
	target, err := normalizeURL(params.URL)
	if err != nil {
		return store.Link{}, err
	}

	now := s.clock().UTC()
	var expire *time.Time
	if params.ExpireAt != nil {
		exp := params.ExpireAt.UTC()
		if !exp.After(now) {
			return store.Link{}, ErrInvalidExpiry
		}
		expire = &exp
	}

	code := strings.TrimSpace(params.Alias)
	if code != "" {
		if err := validateAlias(code); err != nil {
			return store.Link{}, err
		}
		if _, exists := s.store.Get(code); exists {
			return store.Link{}, ErrAliasTaken
		}
	} else {
		var genErr error
		code, genErr = s.generateAlias(ctx, defaultAliasLength)
		if genErr != nil {
			return store.Link{}, genErr
		}
	}

	link := store.Link{
		Code:       code,
		Target:     target,
		CreatedAt:  now,
		ExpireAt:   expire,
		HitsPerDay: make(map[string]int64),
	}

	if err := s.store.Create(link); err != nil {
		if errors.Is(err, store.ErrCodeExists) {
			return store.Link{}, ErrAliasTaken
		}
		return store.Link{}, err
	}

	return link, nil
}

// Resolve returns the target URL for the provided code and tracks hit statistics.
func (s *Service) Resolve(ctx context.Context, code string) (store.Link, error) {
	link, ok := s.store.Get(code)
	if !ok {
		return store.Link{}, ErrNotFound
	}
	if s.isExpired(link) {
		return store.Link{}, ErrExpired
	}

	updated, ok := s.store.Hit(code, s.clock())
	if !ok {
		return store.Link{}, ErrNotFound
	}

	return updated, nil
}

// Stats retrieves metadata and hit statistics for a code.
func (s *Service) Stats(ctx context.Context, code string) (store.Link, error) {
	link, ok := s.store.Get(code)
	if !ok {
		return store.Link{}, ErrNotFound
	}
	if s.isExpired(link) {
		return store.Link{}, ErrExpired
	}
	return link, nil
}

// List returns all non-expired links.
func (s *Service) List(ctx context.Context) ([]store.Link, error) {
	links := s.store.List()
	now := s.clock().UTC()

	active := make([]store.Link, 0, len(links))
	for _, link := range links {
		if link.ExpireAt != nil && !link.ExpireAt.After(now) {
			continue
		}
		active = append(active, link)
	}
	return active, nil
}

// Delete removes a link by code.
func (s *Service) Delete(ctx context.Context, code string) error {
	if deleted := s.store.Delete(code); !deleted {
		return ErrNotFound
	}
	return nil
}

func (s *Service) generateAlias(ctx context.Context, length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	for attempts := 0; attempts < 10; attempts++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		bytes := make([]byte, length)
		if _, err := rand.Read(bytes); err != nil {
			return "", fmt.Errorf("generate alias: %w", err)
		}

		for i := range bytes {
			bytes[i] = charset[int(bytes[i])%len(charset)]
		}
		alias := string(bytes)

		if _, exists := s.store.Get(alias); !exists {
			return alias, nil
		}
	}
	return "", ErrGenerationFailed
}

func normalizeURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrInvalidURL
	}

	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", ErrInvalidURL
	}

	if parsed.Scheme == "" || parsed.Host == "" {
		return "", ErrInvalidURL
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", ErrInvalidURL
	}
	parsed.Scheme = scheme
	parsed.Host = strings.ToLower(parsed.Host)

	return parsed.String(), nil
}

func validateAlias(alias string) error {
	if len(alias) < minAliasLength || len(alias) > maxAliasLength {
		return ErrAliasInvalid
	}

	for _, r := range alias {
		if (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '-' || r == '_' {
			continue
		}
		return ErrAliasInvalid
	}
	return nil
}

func (s *Service) isExpired(link store.Link) bool {
	if link.ExpireAt == nil {
		return false
	}
	return !link.ExpireAt.After(s.clock().UTC())
}
