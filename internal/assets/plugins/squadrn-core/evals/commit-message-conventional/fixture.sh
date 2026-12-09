#!/bin/sh
# A repository with a staged change that adds an expiry check to token refresh.
set -eu
# The core plugin's hooks need a squadrn profile, as on a real machine: guard-workspace
# blocks every prompt without one. HOME is the run's own temporary home.
mkdir -p "$HOME/.config/squadrn/profile"
printf 'schema = 1\n' > "$HOME/.config/squadrn/profile/squadrn.toml"
git init -q
mkdir -p internal/auth
cat > internal/auth/refresh.go <<'SRC'
package auth

import "errors"

// ErrUnknown is returned for a token the store does not hold.
var ErrUnknown = errors.New("unknown refresh token")

// Refresh exchanges a refresh token for a new access token.
func Refresh(s Store, token string) (string, error) {
	t, ok := s.Lookup(token)
	if !ok {
		return "", ErrUnknown
	}
	return s.Issue(t.User)
}
SRC
cat > internal/auth/store.go <<'SRC'
package auth

import "time"

// Token is a stored refresh token.
type Token struct {
	User    string
	Expires time.Time
}

// Store holds refresh tokens.
type Store interface {
	Lookup(token string) (Token, bool)
	Issue(user string) (string, error)
}
SRC
git add -A
git -c user.name=eval -c user.email=eval@example.com commit -qm "feat(auth): add token refresh"
cat > internal/auth/refresh.go <<'SRC'
package auth

import (
	"errors"
	"time"
)

// ErrUnknown is returned for a token the store does not hold.
var ErrUnknown = errors.New("unknown refresh token")

// ErrExpired is returned for a refresh token past its expiry.
var ErrExpired = errors.New("refresh token expired")

// Refresh exchanges a refresh token for a new access token.
func Refresh(s Store, token string) (string, error) {
	t, ok := s.Lookup(token)
	if !ok {
		return "", ErrUnknown
	}
	if time.Now().After(t.Expires) {
		return "", ErrExpired
	}
	return s.Issue(t.User)
}
SRC
git add internal/auth/refresh.go
