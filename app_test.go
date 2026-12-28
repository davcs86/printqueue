package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc/oidctest"
)

const (
	origin = "https://print.example.com"
	secret = "0123456789abcdef0123456789abcdef"
)

// signInServer is a sign-in server that has already asked the person; claims are what its next ID token says.
type signInServer struct {
	*httptest.Server
	mu        sync.Mutex
	claims    map[string]any
	challenge string
	key       *rsa.PrivateKey
	signer    *rsa.PrivateKey
}

func newSignInServer(t *testing.T) *signInServer {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s := &signInServer{key: key, signer: key}
	keys := &oidctest.Server{PublicKeys: []oidctest.PublicKey{{PublicKey: key.Public(), KeyID: "k", Algorithm: "RS256"}}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			keys.ServeHTTP(w, r)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		id, password, _ := r.BasicAuth()
		if id != "client" || password != "client-secret" || r.PostFormValue("code") != "good" ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != s.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		claims, _ := json.Marshal(s.claims)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":"a","token_type":"Bearer","id_token":%q}`, oidctest.SignIDToken(s.signer, "k", "RS256", string(claims)))
	}))
	keys.SetIssuer(s.URL)
	t.Cleanup(s.Close)
	return s
}

type fakeAgent struct {
	*httptest.Server
	mu    sync.Mutex
	calls []string
	reply func(w http.ResponseWriter, r *http.Request)
}

func newFakeAgent(t *testing.T) *fakeAgent {
	f := &fakeAgent{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+secret {
			t.Errorf("agent called without its token")
		}
		f.calls = append(f.calls, r.Method+" "+r.URL.Path+" "+string(body))
		if f.reply != nil {
			f.reply(w, r)
			return
		}
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"time":1000,"printers":[{"name":"office","model":"M","address":"192.0.2.76","state":"stopped","message":"",
				"warnings":["media-empty-error"],"supplies":[{"name":"Black","percent":40}],
				"jobs":[{"id":2,"title":"<script>x</script>","user":"alice","state":"waiting","created":400}],
				"finished":[{"id":1,"title":null,"user":"bob","state":"done","created":null,"finished":990,"pages":3}]}]}`)
			return
		}
		fmt.Fprint(w, `{}`)
	}))
	t.Cleanup(f.Close)
	return f
}

type fixture struct {
	t       *testing.T
	app     *app
	sso     *signInServer
	agent   *fakeAgent
	handler http.Handler
	log     *bytes.Buffer
}

func setup(t *testing.T) *fixture {
	f := &fixture{t: t, sso: newSignInServer(t), agent: newFakeAgent(t), log: &bytes.Buffer{}}
	f.app = newApp(config{origin: origin, issuer: f.sso.URL, clientID: "client", clientSecret: "client-secret", group: "printqueue",
		sealKey: secret, agentURL: f.agent.URL, agentToken: secret, printServer: "print.ts.example.com"}, slog.New(slog.NewJSONHandler(f.log, nil)))
	f.handler = f.app.routes()
	return f
}

func (f *fixture) do(method, path string, form url.Values, from string, cookies ...*http.Cookie) *http.Response {
	r := httptest.NewRequest(method, origin+path, strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if from != "" {
		r.Header.Set("Origin", from)
	}
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	return w.Result()
}

func body(r *http.Response) string {
	data, _ := io.ReadAll(r.Body)
	return string(data)
}

func cookie(r *http.Response, name string) *http.Cookie {
	for _, c := range r.Cookies() {
		if c.Name == name && c.MaxAge > 0 {
			return c
		}
	}
	return nil
}

// begin starts a sign-in and sets the claims a member of the group gets.
func (f *fixture) begin() (url.Values, *http.Cookie) { return f.beginAt("/auth/sign-in") }

func (f *fixture) beginAt(path string) (url.Values, *http.Cookie) {
	res := f.do("GET", path, nil, "")
	to, err := url.Parse(res.Header.Get("Location"))
	if err != nil || res.StatusCode != http.StatusFound {
		f.t.Fatalf("sign-in: %d %v", res.StatusCode, err)
	}
	q := to.Query()
	f.sso.challenge = q.Get("code_challenge")
	f.sso.claims = map[string]any{"iss": f.sso.URL, "aud": "client", "sub": "1", "exp": time.Now().Add(time.Hour).Unix(),
		"iat": time.Now().Unix(), "nonce": q.Get("nonce"), "preferred_username": "alice", "groups": []string{"other", "printqueue"}}
	return q, cookie(res, loginCookie)
}

func (f *fixture) finish(state, code string, c *http.Cookie) *http.Response {
	path := callbackPath + "?" + url.Values{"state": {state}, "code": {code}}.Encode()
	if c == nil {
		return f.do("GET", path, nil, "")
	}
	return f.do("GET", path, nil, "", c)
}

func (f *fixture) session() *http.Cookie {
	q, c := f.begin()
	res := f.finish(q.Get("state"), "good", c)
	s := cookie(res, sessionCookie)
	if res.StatusCode != http.StatusSeeOther || s == nil {
		f.t.Fatalf("sign-in failed: %d %s", res.StatusCode, body(res))
	}
	return s
}

func TestSignInAsksForPKCEANonceAndTheGroups(t *testing.T) {
	f := setup(t)
	q, _ := f.begin()
	if q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("state") == "" ||
		q.Get("scope") != "openid profile groups" || q.Get("redirect_uri") != origin+"/auth/callback" {
		t.Fatalf("authorization request: %v", q)
	}
	c := f.session()
	if !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("session cookie: %+v", c)
	}
}

func TestSignInRefusals(t *testing.T) {
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	for name, tc := range map[string]struct {
		change func(*fixture, url.Values)
		state  string
		code   string
		drop   bool
		status int
	}{
		"outside the group":   {change: func(f *fixture, _ url.Values) { f.sso.claims["groups"] = []string{"printqueue-x"} }, status: 403},
		"no groups claim":     {change: func(f *fixture, _ url.Values) { delete(f.sso.claims, "groups") }, status: 403},
		"no name":             {change: func(f *fixture, _ url.Values) { delete(f.sso.claims, "preferred_username") }, status: 502},
		"another nonce":       {change: func(f *fixture, _ url.Values) { f.sso.claims["nonce"] = "x" }, status: 502},
		"another audience":    {change: func(f *fixture, _ url.Values) { f.sso.claims["aud"] = "x" }, status: 502},
		"another issuer":      {change: func(f *fixture, _ url.Values) { f.sso.claims["iss"] = "https://x" }, status: 502},
		"an expired token":    {change: func(f *fixture, _ url.Values) { f.sso.claims["exp"] = 1 }, status: 502},
		"another signing key": {change: func(f *fixture, _ url.Values) { f.sso.signer = other }, status: 502},
		"another state":       {state: "x", status: 400},
		"a bad code":          {code: "bad", status: 502},
		"no login cookie":     {drop: true, status: 400},
		"a stale login": {change: func(f *fixture, _ url.Values) {
			f.app.now = func() time.Time { return time.Now().Add(loginLength + time.Second) }
		}, status: 400},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			q, c := f.begin()
			if tc.change != nil {
				tc.change(f, q)
			}
			state, code := q.Get("state"), "good"
			if tc.state != "" {
				state = tc.state
			}
			if tc.code != "" {
				code = tc.code
			}
			if tc.drop {
				c = nil
			}
			res := f.finish(state, code, c)
			if res.StatusCode != tc.status || cookie(res, sessionCookie) != nil {
				t.Fatalf("status %d, session %v", res.StatusCode, cookie(res, sessionCookie))
			}
		})
	}
}

func TestNothingWithoutASession(t *testing.T) {
	f := setup(t)
	good := f.session()
	q, loginC := f.begin()
	_ = q
	forged := *good
	forged.Value = good.Value[:len(good.Value)-2] + "AA"
	swapped := &http.Cookie{Name: sessionCookie, Value: loginC.Value}
	for name, c := range map[string]*http.Cookie{"none": nil, "forged": &forged, "a login cookie": swapped, "text": {Name: sessionCookie, Value: "x"}} {
		for path, signIn := range map[string]string{"/": "/auth/sign-in", "/?jobs=office": "/auth/sign-in", "/add": "/auth/sign-in?to=%2Fadd",
			"/printers/office/remove": "/auth/sign-in?to=%2Fprinters%2Foffice%2Fremove"} {
			var cookies []*http.Cookie
			if c != nil {
				cookies = append(cookies, c)
			}
			if res := f.do("GET", path, nil, "", cookies...); res.StatusCode != 302 || res.Header.Get("Location") != signIn {
				t.Errorf("%s: GET %s: %d %s", name, path, res.StatusCode, res.Header.Get("Location"))
			}
			if strings.HasPrefix(path, "/?") || path == "/" {
				continue
			}
			if res := f.do("POST", path, url.Values{"name": {"a"}, "address": {"192.0.2.1"}}, origin, cookies...); res.StatusCode != 401 {
				t.Errorf("%s: POST %s: %d", name, path, res.StatusCode)
			}
		}
	}
	if res := f.do("POST", "/printers/office/test-page", nil, origin); res.StatusCode != 401 {
		t.Errorf("POST a test page: %d", res.StatusCode)
	}
	f.app.now = func() time.Time { return time.Now().Add(sessionLength + time.Second) }
	if res := f.do("GET", "/", nil, "", good); res.StatusCode != 302 {
		t.Errorf("an expired session: %d", res.StatusCode)
	}
	if len(f.agent.calls) != 0 {
		t.Errorf("the agent was called: %v", f.agent.calls)
	}
}

func TestSignInLeadsBackToThreePagesOnly(t *testing.T) {
	f := setup(t)
	for to, want := range map[string]string{
		"/":    "/",
		"/add": "/add",
		"/add?name=office-2&address=192.168.1.30&x=1": "/add?address=192.168.1.30&name=office-2",
		"/add?name=" + strings.Repeat("a", 33):        "/add",
		"/printers/office/remove":                     "/printers/office/remove",
		"/printers/office/remove?x=1":                 "/printers/office/remove",
		"/printers/Office/remove":                     "/",
		"/printers/a%2F..%2Fb/remove":                 "/",
		"/printers//remove":                           "/",
		"/?jobs=office":                               "/",
		"office/remove":                               "/",
		"/signed-out":                                 "/",
		"add":                                         "/",
		"https://evil.example.com/add":                "/",
		"//evil.example.com/add":                      "/",
		"//evil.example.com/printers/office/remove":   "/",
		`/\evil.example.com/add`:                      "/",
		"https:/add":                                  "/",
		"javascript:alert(1)":                         "/",
		"/add\r\nSet-Cookie: x=y":                     "/",
	} {
		q, c := f.beginAt("/auth/sign-in?" + url.Values{"to": {to}}.Encode())
		if res := f.finish(q.Get("state"), "good", c); res.StatusCode != 303 || res.Header.Get("Location") != want {
			t.Errorf("%q leads to %d %q", to, res.StatusCode, res.Header.Get("Location"))
		}
	}
}

func TestAnEndedSessionKeepsWhatWasTyped(t *testing.T) {
	f := setup(t)
	for path, signIn := range map[string]string{"/add": "/auth/sign-in?to=%2Fadd%3Faddress%3D192.0.2.9%26name%3DDen%2B1",
		"/printers/office/remove": "/auth/sign-in?to=%2Fprinters%2Foffice%2Fremove"} {
		res := f.do("POST", path, url.Values{"name": {"Den 1"}, "address": {"192.0.2.9"}}, origin)
		if err := inOrder(body(res), "<h1>Your session ended, sign in again.</h1>", "<p>Nothing was changed.</p>", `<a class="button" href="`+signIn+`">Sign in</a>`); err != nil || res.StatusCode != 401 {
			t.Errorf("%s: %d %v", path, res.StatusCode, err)
		}
	}
	page := body(f.do("GET", "/add?address=192.0.2.9&name=Den+1", nil, "", f.session()))
	if !strings.Contains(field(t, page, "name"), `value="Den 1"`) || !strings.Contains(field(t, page, "address"), `value="192.0.2.9"`) || marked(t, page, "name") != "" {
		t.Errorf("the form is not filled in: %s", page)
	}
}

const someoneElse = `href="/auth/sign-in?other=1">Sign in as someone else</a>`

func TestAPersonWhoIsRefusedCanSignInAsSomeoneElse(t *testing.T) {
	f := setup(t)
	q, c := f.begin()
	f.sso.claims["groups"], f.sso.claims["preferred_username"] = []string{"other"}, "morgan"
	page := body(f.finish(q.Get("state"), "good", c))
	if err := inOrder(page, "<h1>Not allowed</h1>", "<p>You are signed in as morgan. Only members of the group printqueue can use this page. Ask the person who runs it to add you.</p>", someoneElse); err != nil ||
		strings.Contains(page, ">Printers</a>") {
		t.Errorf("not allowed: %s", page)
	}
	q, c = f.begin()
	page = body(f.do("GET", callbackPath+"?"+url.Values{"state": {q.Get("state")}, "error": {"access_denied"}}.Encode(), nil, "", c))
	if err := inOrder(page, "<h1>Not signed in</h1>", "<p>The sign-in server did not let this account in. Only members of the group printqueue can use this page. Ask the person who runs it to add you.</p>", someoneElse); err != nil ||
		strings.Contains(page, ">Sign in</a>") {
		t.Errorf("refused: %s", page)
	}
	if q.Has("prompt") {
		t.Error("an ordinary sign-in asks for the password again")
	}
	if q, _ := f.beginAt("/auth/sign-in?other=1"); q.Get("prompt") != "login" {
		t.Errorf("another person: %v", q)
	}
}

func TestSigningOutHoldsInEveryTab(t *testing.T) {
	f := setup(t)
	c := f.session()
	res := f.do("POST", "/sign-out", nil, origin, c)
	marker := cookie(res, signedOutCookie)
	if res.StatusCode != 303 || res.Header.Get("Location") != "/signed-out" || cookie(res, sessionCookie) != nil || marker == nil {
		t.Fatalf("sign out: %d %v", res.StatusCode, res.Cookies())
	}
	if marker.MaxAge != 365*24*60*60 || !marker.Secure || !marker.HttpOnly || marker.SameSite != http.SameSiteLaxMode || marker.Path != "/" || marker.Domain != "" {
		t.Errorf("marker: %+v", marker)
	}
	for path, want := range map[string]string{"/": "/signed-out", "/?jobs=office": "/signed-out", "/add": "/signed-out?to=%2Fadd"} {
		if res := f.do("GET", path, nil, "", marker); res.StatusCode != 302 || res.Header.Get("Location") != want {
			t.Errorf("GET %s: %d %s", path, res.StatusCode, res.Header.Get("Location"))
		}
	}
	if res := f.do("POST", "/add", nil, origin, marker); res.StatusCode != 401 {
		t.Errorf("POST /add: %d", res.StatusCode)
	}
	for path, signIn := range map[string]string{"/signed-out": "/auth/sign-in", "/signed-out?to=%2Fadd": "/auth/sign-in?to=%2Fadd", "/signed-out?to=https%3A%2F%2Fevil.example.com": "/auth/sign-in"} {
		page := body(f.do("GET", path, nil, "", marker))
		if err := inOrder(page, "<h1>Signed out</h1>", "<p>You are signed out of Print queue. The sign-in server may still know you on this device.</p>",
			`<a class="button" href="`+signIn+`">Sign in</a>`, `<a class="button quiet" `+someoneElse); err != nil || strings.Contains(page, "http-equiv") {
			t.Errorf("%s: %v in %s", path, err, page)
		}
	}
	if res := f.do("GET", "/signed-out", nil, "", marker, c); res.StatusCode != 302 || res.Header.Get("Location") != "/" {
		t.Errorf("signed out with a session: %d", res.StatusCode)
	}
	cleared := func(res *http.Response) bool {
		return slices.ContainsFunc(res.Cookies(), func(c *http.Cookie) bool { return c.Name == signedOutCookie && c.MaxAge < 0 })
	}
	if res := f.do("GET", "/auth/sign-in", nil, "", marker); cleared(res) {
		t.Error("starting to sign in undoes the sign-out")
	}
	q, login := f.begin()
	if res := f.finish(q.Get("state"), "bad", login); cleared(res) {
		t.Error("a sign-in that failed undoes the sign-out")
	}
	q, login = f.begin()
	if res := f.finish(q.Get("state"), "good", login); !cleared(res) || cookie(res, sessionCookie) == nil {
		t.Errorf("a sign-in leaves the marker: %v", res.Cookies())
	}
}

func TestMessagePagesKeepThePerson(t *testing.T) {
	f := setup(t)
	c := f.session()
	const person = `<span class="meta">alice</span> <button class="quiet">Sign out</button>`
	for _, tc := range []struct{ method, path, from string }{{"GET", "/nope", ""}, {"GET", "/printers/nope/remove", ""}, {"POST", "/printers/No/remove", origin}, {"POST", "/add", "https://evil.example.com"}} {
		if page := body(f.do(tc.method, tc.path, nil, tc.from, c)); !strings.Contains(page, person) {
			t.Errorf("%s %s: %s", tc.method, tc.path, page)
		}
	}
	f.agent.reply = answer(500, "{}")
	if page := body(f.do("GET", "/printers/office/remove", nil, "", c)); !strings.Contains(page, person) {
		t.Errorf("the print server is down: %s", page)
	}
	if page := body(f.do("GET", "/nope", nil, "")); strings.Contains(page, "Sign out") {
		t.Error("a page for nobody has a Sign out button")
	}
	f.app.now = func() time.Time { return time.Now().Add(sessionLength + time.Second) }
	if page := body(f.do("GET", "/nope", nil, "", c)); strings.Contains(page, "alice") {
		t.Error("a session that has ended still names the person")
	}
}

func TestAnotherSitesFormIsRefused(t *testing.T) {
	f := setup(t)
	c := f.session()
	for _, from := range []string{"", "null", "https://evil.example.com", "http://print.example.com", origin + ".evil.example"} {
		for _, path := range []string{"/add", "/printers/office/remove", "/printers/office/test-page", "/sign-out"} {
			if res := f.do("POST", path, url.Values{"name": {"a"}}, from, c); res.StatusCode != 403 {
				t.Errorf("Origin %q: POST %s: %d", from, path, res.StatusCode)
			}
		}
	}
	if len(f.agent.calls) != 0 {
		t.Errorf("the agent was called: %v", f.agent.calls)
	}
}

func TestThePageShowsPrintersAndEscapesTitles(t *testing.T) {
	f := setup(t)
	res := f.do("GET", "/?jobs=office", nil, "", f.session())
	page := body(res)
	for _, want := range []string{"ipp://print.ts.example.com<wbr>/printers/<wbr>office", "Out of paper", "&lt;script&gt;x&lt;/script&gt;", ">1 waiting<",
		"10 min ago", "3 pages", "Untitled", "40%", `http-equiv="refresh" content="10;url=/?jobs=office"`, "/printers/office/remove"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(page, "<script") {
		t.Error("a title reached the page unescaped")
	}
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") || strings.Contains(csp, "unsafe") {
		t.Errorf("policy: %s", csp)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Error("the page may be cached")
	}
}

// inOrder says which of the texts is missing from page, or stands before the one named ahead of it.
func inOrder(page string, texts ...string) error {
	for _, text := range texts {
		_, after, found := strings.Cut(page, text)
		if !found {
			return fmt.Errorf("%q is missing or too early", text)
		}
		page = after
	}
	return nil
}

func answer(status int, text string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, text)
	}
}

func TestACardSaysFirstWhatIsWrongAndWhatPrints(t *testing.T) {
	f := setup(t)
	f.agent.reply = answer(200, `{"time":1000,"printers":[{"name":"office","model":"HP 9010","address":"192.0.2.76","state":"printing",
		"message":"Load A4","warnings":["marker-supply-low-warning","media-empty-error"],"supplies":[{"name":"Black ink","percent":40}],
		"jobs":[{"id":2,"title":"One","user":"alice","state":"printing","created":990},{"id":3,"title":"Two","user":"bob","state":"waiting","created":990},
			{"id":4,"title":"Three","user":"bob","state":"waiting","created":990}],
		"finished":[{"id":1,"title":"Old","user":"bob","state":"done","finished":990}]}]}`)
	page := body(f.do("GET", "/", nil, "", f.session()))
	if err := inOrder(page, `<h2 id="p-office">office</h2>`, `<span class="state printing">Printing</span>`,
		`<p class="error"><strong>Out of paper</strong></p>`, `<p class="warning">Ink or toner low</p>`, "Load A4", "1 printing, 2 waiting",
		"One", "Printing · alice", "Two", "Waiting · bob", "Last 1 job", "Black ink", "40%", "Address to add on a device", "/printers/<wbr>office",
		"Address on the home network", "HP 9010 · 192.0.2.76", `href="/printers/office/remove" aria-label="Remove office"`); err != nil {
		t.Errorf("%v in %s", err, page)
	}
}

func TestAReasonIsSaidWithItsWeight(t *testing.T) {
	f := setup(t)
	c := f.session()
	for name, tc := range map[string]struct{ state, message, warnings, want, not string }{
		"a warning":            {state: "idle", warnings: `"toner-low-warning"`, want: `<p class="warning">Toner low</p>`},
		"a report":             {state: "idle", warnings: `"marker-supply-empty-report"`, want: `<p class="warning">Out of ink or toner</p>`},
		"an error":             {state: "idle", warnings: `"toner-empty-error"`, want: `<p class="error"><strong>Out of toner</strong></p>`},
		"no ending":            {state: "idle", warnings: `"offline"`, want: `<p class="error"><strong>Not answering</strong></p>`},
		"a job that starts":    {state: "printing", warnings: `"connecting-to-device"`, want: `<p class="warning">Connecting</p>`},
		"stopped, no reason":   {state: "stopped", message: "Paused by hand", want: `<p class="error">Paused by hand</p>`},
		"idle, only a message": {state: "idle", message: "Sleeping", not: "Sleeping"},
	} {
		f.agent.reply = answer(200, fmt.Sprintf(`{"time":1000,"printers":[{"name":"office","state":%q,"message":%q,"warnings":[%s]}]}`, tc.state, tc.message, tc.warnings))
		page := body(f.do("GET", "/", nil, "", c))
		if !strings.Contains(page, tc.want) || tc.not != "" && strings.Contains(page, tc.not) {
			t.Errorf("%s: %s", name, page)
		}
	}
}

func TestPrintersThatNeedAHandComeFirst(t *testing.T) {
	f := setup(t)
	f.agent.reply = answer(200, `{"time":1000,"printers":[{"name":"d","state":"idle","warnings":["toner-low-warning"]},{"name":"c","state":"stopped"},
		{"name":"b","state":"printing","warnings":["connecting-to-device"]},{"name":"e","state":"idle","warnings":["media-jam-error"]},{"name":"a","state":"idle"}]}`)
	if page := body(f.do("GET", "/", nil, "", f.session())); inOrder(page, `id="p-c"`, `id="p-e"`, `id="p-a"`, `id="p-b"`, `id="p-d"`) != nil {
		t.Errorf("the order is wrong: %s", page)
	}
}

func TestTheListsAddressSaysWhatItShowsAndWhereTheRefreshGoes(t *testing.T) {
	f := setup(t)
	c := f.session()
	const refresh, stop, start = `<meta http-equiv="refresh" content="10;url=%s">`, `Refreshes every 10 seconds. <a class="link" href="%s">Stop refreshing</a>`,
		`Not refreshing. <a class="link" href="%s">Start refreshing</a>`
	const added, removed, open = `role="status">office is added.</p>`, `role="status">photo is removed.</p>`, "3 pages"
	const cannot, add = `role="alert">Can&#39;t reach the print server.</p>`, `href="/add"`
	const tested = `role="status">office has a test page to print. If it is off, it prints once it is on again.</p>`
	for _, tc := range []struct {
		path         string
		down         bool
		target       string
		line, change string
		want, not    []string
	}{
		{path: "/", target: "/", line: stop, change: "/?refresh=off", want: []string{add, `href="/?jobs=office#p-office">Last 1 job</a>`}, not: []string{open, "role="}},
		{path: "/?jobs=office", target: "/?jobs=office", line: stop, change: "/?jobs=office&amp;refresh=off", want: []string{open, `href="/#p-office">Hide</a>`}},
		{path: "/?jobs=photo", target: "/?jobs=photo", line: stop, change: "/?jobs=photo&amp;refresh=off", not: []string{open}},
		{path: "/?added=office", target: "/", line: stop, change: "/?added=office&amp;refresh=off", want: []string{added, `href="/?added=office&amp;jobs=office#p-office"`}},
		{path: "/?added=office&jobs=office", target: "/?jobs=office", line: stop, change: "/?added=office&amp;jobs=office&amp;refresh=off", want: []string{added, open, `href="/?added=office#p-office">Hide</a>`}},
		{path: "/?added=photo", target: "/", line: stop, change: "/?added=photo&amp;refresh=off", not: []string{"is added", "role="}},
		{path: "/?removed=photo", target: "/", line: stop, change: "/?refresh=off&amp;removed=photo", want: []string{removed}},
		{path: "/?removed=office", target: "/", line: stop, change: "/?refresh=off&amp;removed=office", not: []string{"is removed", "role="}},
		{path: "/?tested=office", target: "/", line: stop, change: "/?refresh=off&amp;tested=office", want: []string{tested, `href="/?jobs=office&amp;tested=office#p-office"`}},
		{path: "/?tested=photo", target: "/", line: stop, change: "/?refresh=off&amp;tested=photo", not: []string{"has a test page", "role="}},
		{path: "/?tested=office", down: true, target: "/?tested=office", line: stop, change: "/?refresh=off&amp;tested=office", want: []string{cannot}, not: []string{"has a test page"}},
		{path: "/?refresh=off", line: start, change: "/", want: []string{`href="/?jobs=office&amp;refresh=off#p-office"`}},
		{path: "/?jobs=office&refresh=off&removed=photo", line: start, change: "/?jobs=office", want: []string{open, removed, `href="/?refresh=off&amp;removed=photo#p-office">Hide</a>`}},
		{path: "/?added=%3Cscript%3E&jobs=..%2Fx&refresh=on&to=https://evil.example.com", target: "/", line: stop, change: "/?refresh=off", not: []string{"%3Cscript", "evil", "..", "role="}},
		{path: "/", down: true, target: "/", line: stop, change: "/?refresh=off", want: []string{cannot}, not: []string{add, "No printers yet"}},
		{path: "/?added=office&jobs=office", down: true, target: "/?added=office&amp;jobs=office", line: stop, change: "/?added=office&amp;jobs=office&amp;refresh=off", want: []string{cannot}, not: []string{"is added", add}},
		{path: "/?refresh=off&removed=photo", down: true, line: start, change: "/?removed=photo", want: []string{cannot}, not: []string{"is removed", add}},
	} {
		if f.agent.reply = nil; tc.down {
			f.agent.reply = answer(500, `{}`)
		}
		page := body(f.do("GET", tc.path, nil, "", c))
		want := append(tc.want, "Printers</h1>", fmt.Sprintf(tc.line, tc.change))
		if tc.target != "" {
			want = append(want, fmt.Sprintf(refresh, tc.target))
		} else {
			tc.not = append(tc.not, "http-equiv")
		}
		for _, text := range want {
			if !strings.Contains(page, text) {
				t.Errorf("%s, down %v: the page lacks %q", tc.path, tc.down, text)
			}
		}
		for _, text := range tc.not {
			if strings.Contains(page, text) {
				t.Errorf("%s, down %v: the page has %q", tc.path, tc.down, text)
			}
		}
		if err := inOrder(page, "Printers</h1>", " refreshing</a>", "</main>"); err != nil || strings.Contains(page, "role=") && inOrder(page, " refreshing</a>", "role=") != nil {
			t.Errorf("%s, down %v: the refresh line is not under the title", tc.path, tc.down)
		}
	}
}

func TestAddAndRemove(t *testing.T) {
	f := setup(t)
	c := f.session()
	if res := f.do("POST", "/add", url.Values{"name": {" den "}, "address": {"192.0.2.9"}}, origin, c); res.StatusCode != 303 || res.Header.Get("Location") != "/?added=den" {
		t.Fatalf("add: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if page := body(f.do("GET", "/printers/office/remove", nil, "", c)); !strings.Contains(page, "1 job will be lost.") {
		t.Error("the confirmation does not say what is lost")
	}
	if res := f.do("GET", "/printers/nope/remove", nil, "", c); res.StatusCode != 404 {
		t.Errorf("confirming an unknown printer: %d", res.StatusCode)
	}
	if res := f.do("POST", "/printers/office/remove", nil, origin, c); res.StatusCode != 303 || res.Header.Get("Location") != "/?removed=office" {
		t.Fatalf("remove: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res := f.do("POST", "/printers/..%2Fx/remove", nil, origin, c); res.StatusCode != 404 {
		t.Errorf("a name that is no name: %d", res.StatusCode)
	}
	var changes []string
	for _, call := range f.agent.calls {
		if !strings.HasPrefix(call, "GET") {
			changes = append(changes, call)
		}
	}
	want := []string{`POST /v1/printers {"address":"192.0.2.9","name":"den"}`, "DELETE /v1/printers/office "}
	if fmt.Sprint(changes) != fmt.Sprint(want) {
		t.Errorf("changes %q", changes)
	}
	if !strings.Contains(f.log.String(), `"msg":"add","user":"alice","printer":"den"`) || !strings.Contains(f.log.String(), `"msg":"remove","user":"alice"`) {
		t.Errorf("log: %s", f.log)
	}
}

func TestARefusedAddKeepsTheFormAndSaysWhy(t *testing.T) {
	f := setup(t)
	c := f.session()
	for code, want := range map[string]string{"not_a_driverless_printer": "No driverless printer answered", "name_in_use": "exists", "bad_address": "IPv4", "surprise": "Can&#39;t reach"} {
		f.agent.reply = func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(422)
			fmt.Fprintf(w, `{"error":%q}`, code)
		}
		res := f.do("POST", "/add", url.Values{"name": {"den"}, "address": {"192.0.2.9"}}, origin, c)
		page := body(res)
		if res.StatusCode != 422 || !strings.Contains(page, want) || !strings.Contains(page, `value="192.0.2.9"`) {
			t.Errorf("%s: %d %s", code, res.StatusCode, page)
		}
	}
}

// field is the tag of one input of the add form.
func field(t *testing.T, page, id string) string {
	tag := regexp.MustCompile(`<input id="` + id + `"[^>]*>`).FindString(page)
	if tag == "" {
		t.Fatalf("no field %s in %s", id, page)
	}
	return tag
}

// marked says how a field of the add form is shown: as usual, refused, or refused with the focus.
func marked(t *testing.T, page, id string) string {
	tag := field(t, page, id)
	refused := strings.Contains(tag, `aria-invalid="true"`)
	if refused != strings.Contains(tag, `aria-describedby="`+id+`-error `+id+`-help"`) || refused != strings.Contains(page, `<p id="`+id+`-error" class="refused">`) ||
		!refused && !strings.Contains(tag, `aria-describedby="`+id+`-help"`) {
		t.Errorf("the field and its message do not agree: %s", tag)
	}
	switch focus := strings.Contains(tag, "autofocus"); {
	case refused && focus:
		return "refused, focus"
	case refused:
		return "refused"
	case focus:
		return "focus"
	}
	return ""
}

func TestARefusalIsShownWhereItBelongs(t *testing.T) {
	f := setup(t)
	c := f.session()
	for code, want := range map[string]struct{ text, name, address string }{
		"bad_name":                 {"starts and ends with a letter or digit.</p>", "refused, focus", ""},
		"name_in_use":              {"A printer with that name exists.", "refused, focus", ""},
		"bad_address":              {"The address must be an IPv4 address", "", "refused, focus"},
		"not_a_driverless_printer": {"No driverless printer answered there.", "", "refused, focus"},
		"busy":                     {`role="alert">Another change is running. Try again in a minute.</p>`, "", ""},
		"cups_failed":              {`role="alert">The print server could not do it. Try again in a minute.</p>`, "", ""},
		"cups_unreachable":         {`role="alert">The print server could not do it. Try again in a minute.</p>`, "", ""},
	} {
		f.agent.reply = answer(409, fmt.Sprintf(`{"error":%q}`, code))
		page := body(f.do("POST", "/add", url.Values{"name": {"den"}, "address": {"192.0.2.9"}}, origin, c))
		if !strings.Contains(page, want.text) || marked(t, page, "name") != want.name || marked(t, page, "address") != want.address ||
			strings.Contains(page, `role="alert"`) != (want.name+want.address == "") {
			t.Errorf("%s: %s", code, page)
		}
	}
}

func TestABlankOrMalformedFieldIsRefusedBeforeTheAgentIsAsked(t *testing.T) {
	f := setup(t)
	c := f.session()
	const badName, badAddress = "A name is 1 to 32 lowercase letters", "The address must be an IPv4 address"
	for _, tc := range []struct{ name, address, nameMark, addressMark string }{
		{"", "", "refused, focus", "refused"},
		{"Office 2", "printer.local", "refused, focus", "refused"},
		{"office-", "192.168.1.30", "refused, focus", ""},
		{"office", "192.168.1", "", "refused, focus"},
		{"office", "192.168.1.300", "", "refused, focus"},
		{"office", "::1", "", "refused, focus"},
	} {
		res := f.do("POST", "/add", url.Values{"name": {tc.name}, "address": {tc.address}}, origin, c)
		page := body(res)
		if res.StatusCode != 422 || marked(t, page, "name") != tc.nameMark || marked(t, page, "address") != tc.addressMark ||
			strings.Contains(page, badName) != (tc.nameMark != "") || strings.Contains(page, badAddress) != (tc.addressMark != "") ||
			!strings.Contains(field(t, page, "name"), `value="`+tc.name+`"`) || !strings.Contains(field(t, page, "address"), `value="`+tc.address+`"`) {
			t.Errorf("%q, %q: %d %s", tc.name, tc.address, res.StatusCode, page)
		}
	}
	if len(f.agent.calls) != 0 {
		t.Errorf("the agent was called: %v", f.agent.calls)
	}
}

func TestTheAddFormSaysWhatToExpect(t *testing.T) {
	f := setup(t)
	page := body(f.do("GET", "/add", nil, "", f.session()))
	if err := inOrder(page, " novalidate>", `id="address-help"`, "Adding can take two minutes. Press Add once and keep this page open.", "<button>Add</button>",
		`<a class="button quiet" href="/">Cancel</a>`); err != nil {
		t.Error(err)
	}
	if strings.Contains(page, "inputmode") || marked(t, page, "name")+marked(t, page, "address") != "" {
		t.Errorf("the empty form: %s", page)
	}
}

func TestTheListDecidesWhenAChangeIsNotConfirmed(t *testing.T) {
	f := setup(t)
	c := f.session()
	const lost, down = "{}", ""
	const den, other = `{"time":1000,"printers":[{"name":"den","address":"192.0.2.9","jobs":[{"id":1}]}]}`, `{"time":1000,"printers":[{"name":"den","address":"192.0.2.8"}]}`
	const none = `{"time":1000,"printers":[]}`
	const unconfirmed = `role="alert">The print server did not confirm it. Try again.</p>`
	const unknown = `role="alert">Can&#39;t reach the print server. It may or may not have made the change. <a class="link" href="/">Look at the list</a></p>`
	const busy, inUse = `role="alert">Another change is running. Try again in a minute.</p>`, "A printer with that name exists."
	for _, tc := range []struct {
		path, answer, list string
		location           string
		want, not          []string
	}{
		{path: "/add", answer: lost, list: den, location: "/?added=den"},
		{path: "/add", answer: lost, list: other, want: []string{unconfirmed}},
		{path: "/add", answer: lost, list: none, want: []string{unconfirmed}},
		{path: "/add", answer: lost, list: down, want: []string{unknown}},
		{path: "/add", answer: "name_in_use", list: den, location: "/?added=den"},
		{path: "/add", answer: "name_in_use", list: other, want: []string{inUse}},
		{path: "/add", answer: "name_in_use", list: down, want: []string{inUse}},
		{path: "/add", answer: "busy", list: den, want: []string{busy}},
		{path: "/printers/den/remove", answer: "no_such_printer", list: down, location: "/?removed=den"},
		{path: "/printers/den/remove", answer: lost, list: none, location: "/?removed=den"},
		{path: "/printers/den/remove", answer: lost, list: den, want: []string{unconfirmed, "1 job will be lost."}},
		{path: "/printers/den/remove", answer: lost, list: down, want: []string{unknown}, not: []string{"will be lost", "No job"}},
		{path: "/printers/den/remove", answer: "busy", list: none, location: "/?removed=den"},
		{path: "/printers/den/remove", answer: "busy", list: other, want: []string{busy, "No job is waiting."}},
		{path: "/printers/den/remove", answer: "busy", list: down, want: []string{busy}, not: []string{"will be lost", "No job"}},
	} {
		f.agent.reply = func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == http.MethodGet && tc.list != down:
				fmt.Fprint(w, tc.list)
			case r.Method == http.MethodGet || tc.answer == lost:
				answer(500, "{}")(w, r)
			default:
				answer(409, fmt.Sprintf(`{"error":%q}`, tc.answer))(w, r)
			}
		}
		res := f.do("POST", tc.path, url.Values{"name": {"den"}, "address": {"192.0.2.9"}}, origin, c)
		page := body(res)
		if tc.location != "" {
			if res.StatusCode != 303 || res.Header.Get("Location") != tc.location {
				t.Errorf("%s, %q, %q: %d %s", tc.path, tc.answer, tc.list, res.StatusCode, page)
			}
			continue
		}
		if tc.path == "/add" {
			tc.want = append(tc.want, `value="den"`, `value="192.0.2.9"`)
		} else {
			tc.want = append(tc.want, "Remove den?</h1>", `action="/printers/den/remove"`, "Devices that use it can't print until", `<button class="danger">Remove</button>`, `<a class="button quiet" href="/">Cancel</a>`)
		}
		for _, text := range tc.want {
			if res.StatusCode < 400 || !strings.Contains(page, text) {
				t.Errorf("%s, %q, %q: %d, the page lacks %q", tc.path, tc.answer, tc.list, res.StatusCode, text)
			}
		}
		for _, text := range append(tc.not, "Not removed") {
			if strings.Contains(page, text) {
				t.Errorf("%s, %q, %q: the page has %q", tc.path, tc.answer, tc.list, text)
			}
		}
	}
}

func TestAChangeIsFinishedWhateverTheBrowserDoes(t *testing.T) {
	f := setup(t)
	c := f.session()
	gone, leave := context.WithCancel(context.Background())
	leave()
	for path, want := range map[string]string{"/add": `POST /v1/printers {"address":"192.0.2.9","name":"den"}`, "/printers/office/remove": "DELETE /v1/printers/office ",
		"/printers/office/test-page": "POST /v1/printers/office/test-page "} {
		r := httptest.NewRequest("POST", origin+path, strings.NewReader("name=den&address=192.0.2.9")).WithContext(gone)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		r.AddCookie(c)
		f.agent.calls = nil
		f.handler.ServeHTTP(httptest.NewRecorder(), r)
		if fmt.Sprint(f.agent.calls) != fmt.Sprint([]string{want}) {
			t.Errorf("%s: the agent was asked %q", path, f.agent.calls)
		}
	}
}

func TestEachPrinterHasAButtonForATestPage(t *testing.T) {
	f := setup(t)
	f.agent.reply = answer(200, `{"time":1000,"printers":[{"name":"den","state":"idle"},{"name":"office","state":"idle"}]}`)
	page := body(f.do("GET", "/?jobs=den&refresh=off", nil, "", f.session()))
	const button = `<a class="button quiet" href="/?jobs=den&amp;refresh=off&amp;test=%s" aria-label="Print test page on %[1]s">Print test page</a>`
	if err := inOrder(page, `id="p-den"`, fmt.Sprintf(button, "den"), `id="p-office"`, fmt.Sprintf(button, "office")); err != nil {
		t.Errorf("%v: %s", err, page)
	}
	if strings.Contains(page, "<dialog") || strings.Contains(page, "inert") {
		t.Error("a dialog nobody asked for")
	}
}

func TestATestPageIsConfirmedInADialog(t *testing.T) {
	f := setup(t)
	c := f.session()
	for path, cancel := range map[string]string{"/?test=office": "/#p-office", "/?jobs=office&refresh=off&test=office": "/?jobs=office&amp;refresh=off#p-office"} {
		page := body(f.do("GET", path, nil, "", c))
		// inert keeps everything but the dialog out of reach, as no script can open it as a modal one.
		if err := inOrder(page, "<header inert>", "<div inert>", `id="p-office"`, "</div>\n<dialog open aria-modal=\"true\" aria-labelledby=\"ask\">",
			`<h2 id="ask">Print a test page on office?</h2>`, "<p>It is one sheet. If the printer is off, it prints once it is on again.</p>",
			`<form class="actions" method="post" action="/printers/office/test-page"><button>Print</button> <a class="button quiet" href="`+cancel+`" autofocus>Cancel</a></form>`, "</dialog>"); err != nil {
			t.Errorf("%s: %v: %s", path, err, page)
		}
		// The page's own reload would close the dialog under the reader's hands.
		if strings.Contains(page, "http-equiv") {
			t.Errorf("%s: the page reloads while the dialog is open", path)
		}
	}
	if len(f.agent.calls) != 2 || slices.ContainsFunc(f.agent.calls, func(call string) bool { return !strings.HasPrefix(call, "GET ") }) {
		t.Errorf("asking already printed: %v", f.agent.calls)
	}
	for name, tc := range map[string]struct {
		path  string
		reply func(http.ResponseWriter, *http.Request)
	}{"no such printer": {"/?test=photo", nil}, "no name": {"/?test=%3Cb%3E", nil}, "down": {"/?test=office", answer(500, "{}")}} {
		f.agent.reply = tc.reply
		page := body(f.do("GET", tc.path, nil, "", c))
		if strings.Contains(page, "<dialog") || strings.Contains(page, "inert") || !strings.Contains(page, "http-equiv") {
			t.Errorf("%s: %s", name, page)
		}
	}
}

func TestATestPageSaysWhatHappened(t *testing.T) {
	f := setup(t)
	c := f.session()
	const maybe = "The test page may be on its way. Look at the printer before you try again."
	for name, tc := range map[string]struct {
		status      int
		answer      string
		want        int
		title, text string
		logged      string
	}{
		"printed":     {200, `{}`, 303, "", "", `"level":"INFO","msg":"test page","user":"alice","printer":"office"`},
		"removed":     {404, `{"error":"no_such_printer"}`, 404, "No such printer", "", `"error":"the agent refused: no_such_printer"`},
		"busy":        {409, `{"error":"busy"}`, 502, "The test page was not sent", "Another change is running. Try again in a minute.", `"error":"the agent refused: busy"`},
		"CUPS failed": {502, `{"error":"cups_failed"}`, 502, "The test page was not sent", "The print server could not do it. Try again in a minute.", `"error":"the agent refused: cups_failed"`},
		"no answer":   {500, `{}`, 502, "Can&#39;t reach the print server", maybe, `"level":"WARN","msg":"test page","user":"alice","printer":"office","error":"the agent answered 500"`},
	} {
		f.log.Reset()
		f.agent.calls, f.agent.reply = nil, answer(tc.status, tc.answer)
		res := f.do("POST", "/printers/office/test-page", nil, origin, c)
		page := body(res)
		if res.StatusCode != tc.want || fmt.Sprint(f.agent.calls) != "[POST /v1/printers/office/test-page ]" || !strings.Contains(f.log.String(), tc.logged) {
			t.Errorf("%s: %d, asked %q, logged %s", name, res.StatusCode, f.agent.calls, f.log)
		}
		if tc.title == "" {
			if res.Header.Get("Location") != "/?tested=office" {
				t.Errorf("%s: to %s", name, res.Header.Get("Location"))
			}
			continue
		}
		want := []string{"alice", "<h1>" + tc.title + "</h1>", `<a class="button" href="/">Printers</a>`}
		if tc.text != "" {
			want = slices.Insert(want, 2, "<p>"+tc.text+"</p>")
		}
		if err := inOrder(page, want...); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	f.agent.calls = nil
	if res := f.do("POST", "/printers/..%2Fx/test-page", nil, origin, c); res.StatusCode != 404 || len(f.agent.calls) != 0 {
		t.Errorf("a name that is no name: %d, asked %q", res.StatusCode, f.agent.calls)
	}
}

func TestAnUnreachableAgentIsSaid(t *testing.T) {
	f := setup(t)
	c := f.session()
	f.agent.Close()
	res := f.do("GET", "/", nil, "", c)
	if page := body(res); res.StatusCode != 502 || !strings.Contains(page, "reach the print server") || !strings.Contains(page, `http-equiv="refresh"`) {
		t.Errorf("%d %s", res.StatusCode, page)
	}
	if res := f.do("GET", "/healthz", nil, ""); res.StatusCode != 200 {
		t.Errorf("healthz %d", res.StatusCode)
	}
}

func TestSignInWorksOnceTheSignInServerIsBack(t *testing.T) {
	f := setup(t)
	issuer := f.app.provider.c.issuer
	f.app.provider.c.issuer = "http://127.0.0.1:1"
	if res := f.do("GET", "/auth/sign-in", nil, ""); res.StatusCode != 502 {
		t.Errorf("down: %d", res.StatusCode)
	}
	f.app.provider.c.issuer = issuer
	f.session()
}

func TestSecretsStayOutOfTheLog(t *testing.T) {
	f := setup(t)
	f.session()
	q, c := f.begin()
	f.finish(q.Get("state"), "bad", c)
	for _, s := range []string{secret, "client-secret", c.Value} {
		if strings.Contains(f.log.String(), s) {
			t.Errorf("the log holds a secret")
		}
	}
}

func TestConfigurationIsChecked(t *testing.T) {
	good := map[string]string{"ORIGIN": origin, "OIDC_ISSUER": "https://i", "OIDC_CLIENT_ID": "c", "OIDC_CLIENT_SECRET": "s", "SSO_GROUP": "g",
		"SESSION_SEAL_KEY": secret, "AGENT_URL": "http://a", "AGENT_TOKEN": secret, "PRINT_SERVER": "p"}
	if _, err := loadConfig(func(k string) string { return good[k] }); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{"ORIGIN": "http://x", "OIDC_ISSUER": "", "SESSION_SEAL_KEY": "short", "AGENT_TOKEN": "short", "SSO_GROUP": "", "PRINT_SERVER": ""} {
		_, err := loadConfig(func(k string) string {
			if k == name {
				return bad
			}
			return good[k]
		})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: %v", name, bad, err)
		}
	}
}
