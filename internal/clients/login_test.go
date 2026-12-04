package clients

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// authAPI is a fake of the Cleura login and token check for user u with
// password pw. Each login issues a new token; validTokens lists those the
// API accepts.
type authAPI struct {
	t     *testing.T
	twoFA bool
	// started, if set, receives a value when a login arrives, and the login
	// is answered only once release is closed.
	started  chan struct{}
	release  chan struct{}
	logins   atomic.Int32
	checks   atomic.Int32
	mu       sync.Mutex
	accepted map[string]bool
}

func newAuthAPI(t *testing.T) (*authAPI, string) {
	a := &authAPI{t: t, accepted: map[string]bool{}}
	srv := httptest.NewServer(a)
	t.Cleanup(srv.Close)
	return a, srv.URL
}

func (a *authAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/auth/v2/tokens":
		n := a.logins.Add(1)
		if a.started != nil {
			a.started <- struct{}{}
			<-a.release
		}
		var req struct {
			Login    string `json:"login"`
			Password string `json:"password"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Login != "u" || req.Password != "pw" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":403,"message":"Invalid login"}}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		if a.twoFA {
			_, _ = w.Write([]byte(`{"result":"twofactor_required","type":"sms","verification":"v"}`))
			return
		}
		tok := "tok-" + strconv.Itoa(int(n))
		a.mu.Lock()
		a.accepted[tok] = true
		a.mu.Unlock()
		_, _ = w.Write([]byte(`{"result":"login_ok","token":"` + tok + `"}`))
	case "/auth/v2/tokens/validate":
		a.checks.Add(1)
		a.mu.Lock()
		ok := a.accepted[r.Header.Get("X-AUTH-TOKEN")] && r.Header.Get("X-AUTH-LOGIN") == "u"
		a.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		a.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

// expire makes the API reject every token issued so far, as after an hour
// without use.
func (a *authAPI) expire() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.accepted = map[string]bool{}
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func testSource(c *clock) *tokenSource   { s := newTokenSource(); s.now = c.now; return s }
func mustToken(t *testing.T, s *tokenSource, url, pw string) string {
	t.Helper()
	tok, err := s.Token(context.Background(), url, "u", pw)
	if err != nil {
		t.Fatalf("Token() error = %v", err)
	}
	return tok
}

func TestTokenSource(t *testing.T) {
	t.Run("LogsInOnceAndReusesTheToken", func(t *testing.T) {
		api, url := newAuthAPI(t)
		c := &clock{t: time.Unix(0, 0)}
		s := testSource(c)
		first := mustToken(t, s, url, "pw")
		if again := mustToken(t, s, url, "pw"); again != first {
			t.Errorf("second token = %q, want the cached %q", again, first)
		}
		if api.logins.Load() != 1 || api.checks.Load() != 0 {
			t.Errorf("logins = %d, checks = %d; want one login and no check within %s", api.logins.Load(), api.checks.Load(), checkAfter)
		}
	})

	t.Run("ChecksAgainAfterAWhile", func(t *testing.T) {
		api, url := newAuthAPI(t)
		c := &clock{t: time.Unix(0, 0)}
		s := testSource(c)
		first := mustToken(t, s, url, "pw")
		c.advance(checkAfter)
		if again := mustToken(t, s, url, "pw"); again != first {
			t.Errorf("token = %q, want %q, which the API still accepts", again, first)
		}
		if api.logins.Load() != 1 || api.checks.Load() != 1 {
			t.Errorf("logins = %d, checks = %d; want one login and one check", api.logins.Load(), api.checks.Load())
		}
	})

	t.Run("LogsInAgainOnceTheTokenIsRejected", func(t *testing.T) {
		api, url := newAuthAPI(t)
		c := &clock{t: time.Unix(0, 0)}
		s := testSource(c)
		first := mustToken(t, s, url, "pw")
		api.expire()
		c.advance(time.Hour)
		if again := mustToken(t, s, url, "pw"); again == first {
			t.Errorf("token = %q, want a new one after the old was rejected", again)
		}
		if api.logins.Load() != 2 {
			t.Errorf("logins = %d, want 2", api.logins.Load())
		}
	})

	t.Run("ConcurrentCallersShareOneLogin", func(t *testing.T) {
		api, url := newAuthAPI(t)
		s := testSource(&clock{t: time.Unix(0, 0)})
		var wg sync.WaitGroup
		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := s.Token(context.Background(), url, "u", "pw"); err != nil {
					t.Errorf("Token() error = %v", err)
				}
			}()
		}
		wg.Wait()
		if n := api.logins.Load(); n != 1 {
			t.Errorf("logins = %d, want 1 for 20 concurrent callers", n)
		}
	})

	t.Run("WrongPasswordIsNotRetriedRightAway", func(t *testing.T) {
		api, url := newAuthAPI(t)
		c := &clock{t: time.Unix(0, 0)}
		s := testSource(c)
		for range 3 {
			_, err := s.Token(context.Background(), url, "u", "wrong")
			if err == nil || !strings.Contains(err.Error(), "rejected the username or password") {
				t.Fatalf("Token() error = %v, want the rejected login explained", err)
			}
			if strings.Contains(err.Error(), "wrong") {
				t.Fatalf("Token() error = %q contains the password", err)
			}
		}
		if n := api.logins.Load(); n != 1 {
			t.Errorf("logins = %d, want 1: a rejected login is not retried for %s", n, loginBackoff)
		}
		c.advance(loginBackoff)
		_, _ = s.Token(context.Background(), url, "u", "wrong")
		if n := api.logins.Load(); n != 2 {
			t.Errorf("logins = %d, want a retry after %s", n, loginBackoff)
		}
		// A corrected password is tried at once.
		mustToken(t, s, url, "pw")
	})

	t.Run("TwoFactorUser", func(t *testing.T) {
		api, url := newAuthAPI(t)
		api.twoFA = true
		s := testSource(&clock{t: time.Unix(0, 0)})
		_, err := s.Token(context.Background(), url, "u", "pw")
		if err == nil || !strings.Contains(err.Error(), "two-factor authentication") {
			t.Fatalf("Token() error = %v, want it to explain the two-factor user", err)
		}
		_, _ = s.Token(context.Background(), url, "u", "pw")
		if n := api.logins.Load(); n != 1 {
			t.Errorf("logins = %d, want 1: a two-factor answer is not retried right away", n)
		}
	})
}

func TestTokenSourceWaiting(t *testing.T) {
	api, url := newAuthAPI(t)
	api.started, api.release = make(chan struct{}, 1), make(chan struct{})
	s := testSource(&clock{t: time.Unix(0, 0)})

	// The first caller starts the login, then gives up while it is running.
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() {
		_, err := s.Token(ctx, url, "u", "pw")
		first <- err
	}()
	<-api.started
	second := make(chan string, 1)
	go func() {
		tok, err := s.Token(context.Background(), url, "u", "pw")
		if err != nil {
			t.Errorf("second caller: Token() error = %v", err)
		}
		second <- tok
	}()
	cancel()
	if err := <-first; err == nil {
		t.Error("first caller: Token() error = nil, want it to give up")
	}
	close(api.release)
	if tok := <-second; tok == "" {
		t.Error("second caller got no token, want the one from the shared login")
	}
	if n := api.logins.Load(); n != 1 {
		t.Errorf("logins = %d, want 1: the login is not abandoned when one caller gives up", n)
	}
}

func TestTokenSourceDropsStaleEntries(t *testing.T) {
	_, url1 := newAuthAPI(t)
	_, url2 := newAuthAPI(t)
	c := &clock{t: time.Unix(0, 0)}
	s := testSource(c)
	mustToken(t, s, url1, "pw")
	_, _ = s.Token(context.Background(), url1, "u", "wrong")
	c.advance(tokenIdleExpiry)
	mustToken(t, s, url2, "pw")
	if len(s.entries) != 1 {
		t.Errorf("entries = %d, want 1: the idle token and the old failed login are dropped", len(s.entries))
	}
}

func TestWithToken(t *testing.T) {
	_, url := newAuthAPI(t)
	s := testSource(&clock{t: time.Unix(0, 0)})

	t.Run("PasswordBecomesToken", func(t *testing.T) {
		creds, err := withToken(context.Background(), s, map[string]string{"cloud": "public", "url": url, keyUsername: "u", "password": "pw", "token": "old"})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := creds["password"]; ok || !strings.HasPrefix(creds["token"], "tok-") {
			t.Errorf("credentials = %v, want the password replaced by a fresh token", creds)
		}
	})
	t.Run("TokenWithoutPasswordIsKept", func(t *testing.T) {
		creds, err := withToken(context.Background(), s, map[string]string{keyUsername: "u", "token": "mine"})
		if err != nil || creds["token"] != "mine" {
			t.Errorf("withToken() = %v, %v; want the token unchanged", creds, err)
		}
	})
	t.Run("PasswordWithoutUsername", func(t *testing.T) {
		if _, err := withToken(context.Background(), s, map[string]string{"url": url, "password": "pw"}); err == nil {
			t.Error("withToken() error = nil, want the missing username reported")
		}
	})
}
