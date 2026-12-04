package clients

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	capi "github.com/cleura/cleura-client-go/api"
	"github.com/cleura/cleura-client-go/cleura"
	"github.com/pkg/errors"
	"golang.org/x/sync/singleflight"
	"k8s.io/utils/ptr"
)

const (
	// checkAfter is how long a token is handed out without asking the API
	// whether it is still valid. A token expires after an hour without use,
	// and can be revoked, so it is checked again after this long.
	checkAfter = time.Minute
	// loginBackoff is how long a failed login is not retried. Every resource
	// of a ProviderConfig reconciles with the same credentials; without it, a
	// wrong password would be tried over and over, and could lock the user.
	// Changing the password in the Secret retries at once.
	loginBackoff = 5 * time.Minute
	// tokenIdleExpiry is how long Cleura keeps a token without use. An entry
	// not checked for this long holds nothing worth keeping, and is dropped.
	tokenIdleExpiry = time.Hour
	// requestTimeout bounds a shared check or login, which runs on behalf of
	// every waiting reconcile and so does not end with any one of them.
	requestTimeout = 30 * time.Second
)

// tokenSource logs in with a username and password, and keeps the token for
// every reconcile with the same credentials. It hands out the token while the
// API accepts it, and logs in again once the API rejects it.
type tokenSource struct {
	now   func() time.Time
	group singleflight.Group

	mu      sync.Mutex
	entries map[string]*tokenEntry
}

type tokenEntry struct {
	token   string
	checked time.Time
	// failed and failedAt record a failed login, which is not retried
	// before loginBackoff has passed.
	failed   error
	failedAt time.Time
}

func newTokenSource() *tokenSource {
	return &tokenSource{now: time.Now, entries: map[string]*tokenEntry{}}
}

// tokens is shared by all controllers of the provider.
var tokens = newTokenSource()

// Token returns a token for the user, logging in when there is none yet or
// the API no longer accepts the one there is.
func (s *tokenSource) Token(ctx context.Context, url, username, password string) (string, error) {
	sum := sha256.Sum256([]byte(password))
	key := url + "\x00" + username + "\x00" + hex.EncodeToString(sum[:])

	if t, ok := s.fresh(key); ok {
		return t, nil
	}
	// Concurrent reconciles with the same credentials share one check or
	// login. It runs on its own deadline, so a reconcile that gives up ends
	// only its own wait, not the request the others are waiting for.
	ch := s.group.DoChan(key, func() (any, error) {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), requestTimeout)
		defer cancel()
		return s.refresh(rctx, key, url, username, password)
	})
	select {
	case <-ctx.Done():
		return "", errors.Wrap(ctx.Err(), "gave up waiting for the Cleura login")
	case r := <-ch:
		if r.Err != nil {
			return "", r.Err
		}
		return r.Val.(string), nil
	}
}

// fresh returns the token if it was checked or issued within checkAfter.
func (s *tokenSource) fresh(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[key]
	if e == nil || e.token == "" || s.now().Sub(e.checked) >= checkAfter {
		return "", false
	}
	return e.token, true
}

func (s *tokenSource) refresh(ctx context.Context, key, url, username, password string) (string, error) {
	if t, ok := s.fresh(key); ok {
		return t, nil
	}
	s.mu.Lock()
	e := s.entries[key]
	s.mu.Unlock()

	if e != nil && e.failed != nil && s.now().Sub(e.failedAt) < loginBackoff {
		return "", e.failed
	}
	if e != nil && e.token != "" {
		valid, err := validate(ctx, url, username, e.token)
		if err != nil {
			return "", err
		}
		if valid {
			s.store(key, &tokenEntry{token: e.token, checked: s.now()})
			return e.token, nil
		}
	}
	return s.login(ctx, key, url, username, password)
}

// login logs in and keeps the token, or the failure if retrying it does not
// help.
func (s *tokenSource) login(ctx context.Context, key, url, username, password string) (string, error) {
	token, err := login(ctx, url, username, password)
	var rejected *loginRejectedError
	switch {
	case errors.As(err, &rejected):
		s.store(key, &tokenEntry{failed: err, failedAt: s.now()})
		return "", err
	case err != nil:
		// Not the credentials' fault, such as the API being unreachable:
		// retried on the next reconcile.
		return "", err
	}
	s.store(key, &tokenEntry{token: token, checked: s.now()})
	return token, nil
}

// store keeps the entry, and drops the entries that are no longer of use:
// tokens Cleura has invalidated for lack of use, and failed logins that may be
// retried. Such entries are left behind when credentials change.
func (s *tokenSource) store(key string, e *tokenEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, old := range s.entries {
		if (old.token != "" && now.Sub(old.checked) >= tokenIdleExpiry) ||
			(old.failed != nil && now.Sub(old.failedAt) >= loginBackoff) {
			delete(s.entries, k)
		}
	}
	s.entries[key] = e
}

// validate reports whether the API accepts the token.
func validate(ctx context.Context, url, username, token string) (bool, error) {
	c, err := cleura.NewClientWithCredentials(url, username, token)
	if err != nil {
		return false, errors.Wrap(err, "cannot create the Cleura API client")
	}
	resp, err := c.AuthValidateTokenWithResponse(ctx)
	if err != nil {
		return false, errors.Wrap(err, "cannot check the Cleura API token")
	}
	switch resp.StatusCode() {
	case http.StatusOK, http.StatusNoContent:
		return true, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return false, nil
	}
	return false, errors.Errorf("cannot check the Cleura API token: API status %d: %s", resp.StatusCode(), strings.TrimSpace(string(resp.Body)))
}

// loginRejectedError is a login the API refused because of the credentials or
// the user's settings; retrying it does not help.
type loginRejectedError struct{ msg string }

func (e *loginRejectedError) Error() string { return e.msg }

// login creates a token for the user. The password is never part of an error.
func login(ctx context.Context, url, username, password string) (string, error) {
	c, err := cleura.NewClient(url)
	if err != nil {
		return "", errors.Wrap(err, "cannot create the Cleura API client")
	}
	resp, err := c.AuthCreateTokenWithResponse(ctx, capi.AuthCreateTokenRequest{Login: username, Password: password})
	if err != nil {
		return "", errors.Wrapf(err, "cannot log in to Cleura as %s", username)
	}
	body := strings.TrimSpace(string(resp.Body))
	if r := resp.JSON201; r != nil {
		switch r.Result {
		case capi.TwofactorRequired, capi.TwofactorOptions:
			return "", &loginRejectedError{msg: "cannot log in to Cleura as " + username + ": the user has two-factor authentication. " +
				"The provider logs in with a password only for a user without it; use such a user, or put a token in the ProviderConfig credentials instead of the password"}
		case capi.LoginOk:
			if t := ptr.Deref(r.Token, ""); t != "" {
				return t, nil
			}
		}
		return "", errors.Errorf("cannot log in to Cleura as %s: unexpected answer from the API: result %q", username, r.Result)
	}
	switch resp.StatusCode() {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden:
		return "", &loginRejectedError{msg: "cannot log in to Cleura as " + username + ": the API rejected the username or password (" + body + "); " +
			"fix the ProviderConfig credentials. Logging in is not retried for " + loginBackoff.String() + ", unless the password changes"}
	}
	return "", errors.Errorf("cannot log in to Cleura as %s: API status %d: %s", username, resp.StatusCode(), body)
}
