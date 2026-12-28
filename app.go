package main

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

//go:embed web/*.html web/style.css
var files embed.FS

var validName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)

type app struct {
	c        config
	log      *slog.Logger
	agent    *agent
	provider *provider
	sealer   sealer
	pages    map[string]*template.Template
	now      func() time.Time
}

func newApp(c config, log *slog.Logger) *app {
	a := &app{c: c, log: log, agent: newAgent(c.agentURL, c.agentToken), sealer: newSealer(c.sealKey), now: time.Now,
		provider: &provider{c: c, client: &http.Client{Timeout: 15 * time.Second}}, pages: map[string]*template.Template{}}
	for _, page := range []string{"printers", "add", "remove", "message"} {
		a.pages[page] = template.Must(template.New("layout.html").Funcs(template.FuncMap{"ago": ago, "capital": capital, "needsHand": needsHand, "plural": plural, "queue": queue, "reasons": reasons}).
			ParseFS(files, "web/layout.html", "web/"+page+".html"))
	}
	return a
}

func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		http.ServeFileFS(w, r, files, "web/style.css")
	})
	mux.HandleFunc("GET /auth/sign-in", a.signIn)
	mux.HandleFunc("GET "+callbackPath, a.callback)
	mux.HandleFunc("GET /signed-out", func(w http.ResponseWriter, r *http.Request) {
		if a.user(r) != "" {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		a.message(w, r, http.StatusOK, view{Title: "Signed out", SignIn: withReturn("/auth/sign-in", askedReturn(r)), Other: true,
			Text: "You are signed out of Print queue. The sign-in server may still know you on this device."})
	})
	mux.HandleFunc("POST /sign-out", a.sameOrigin(func(w http.ResponseWriter, r *http.Request) {
		clearCookie(w, sessionCookie)
		setCookie(w, signedOutCookie, "1", int(signedOutLength.Seconds()))
		http.Redirect(w, r, "/signed-out", http.StatusSeeOther)
	}))
	mux.HandleFunc("GET /{$}", a.signedIn(a.printers))
	mux.HandleFunc("GET /add", a.signedIn(func(w http.ResponseWriter, r *http.Request, user string) {
		q := r.URL.Query()
		a.render(w, http.StatusOK, "add", view{Title: "Add a printer", User: user, Name: q.Get("name"), Address: q.Get("address")})
	}))
	mux.HandleFunc("POST /add", a.sameOrigin(a.signedIn(a.add)))
	mux.HandleFunc("GET /printers/{name}/remove", a.signedIn(a.confirmRemove))
	mux.HandleFunc("POST /printers/{name}/remove", a.sameOrigin(a.signedIn(a.remove)))
	mux.HandleFunc("POST /printers/{name}/test-page", a.sameOrigin(a.signedIn(a.testPage)))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		a.message(w, r, http.StatusNotFound, view{Title: "No such page"})
	})
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		// Not no-referrer: with it a browser sends "Origin: null" on this page's own forms.
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		next.ServeHTTP(w, r)
	})
}

// sameOrigin refuses a form another site sent; every browser sends Origin on a POST.
func (a *app) sameOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != a.c.origin {
			a.message(w, r, http.StatusForbidden, view{Title: "Refused", Text: "The form did not come from this page."})
			return
		}
		next(w, r)
	}
}

// user is the person of a valid session, or "".
func (a *app) user(r *http.Request) string {
	var s session
	if err := a.sealer.get(r, sessionCookie, &s); err != nil || s.Expires <= a.now().Unix() {
		return ""
	}
	return s.User
}

func (a *app) signedIn(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if user := a.user(r); user != "" {
			next(w, r, user)
			return
		}
		_ = r.ParseForm()
		to := returnTo(r.URL.Path, r.Form)
		if r.Method != http.MethodGet {
			a.message(w, r, http.StatusUnauthorized, view{Title: "Your session ended, sign in again.", Text: "Nothing was changed.", SignIn: withReturn("/auth/sign-in", to)})
			return
		}
		// Not straight to the sign-in server after a sign-out: it still knows the person and would undo it.
		if _, err := r.Cookie(signedOutCookie); err == nil {
			http.Redirect(w, r, withReturn("/signed-out", to), http.StatusFound)
			return
		}
		http.Redirect(w, r, withReturn("/auth/sign-in", to), http.StatusFound)
	}
}

// place is what the list's address says; the refresh and every link that stays on the list are built from it.
type place struct {
	Jobs, Added, Removed, Tested string
	// Test is the printer whose test page is asked about.
	Test    string
	Stopped bool
}

func placeOf(r *http.Request) place {
	q := r.URL.Query()
	name := func(key string) string {
		if value := q.Get(key); validName.MatchString(value) {
			return value
		}
		return ""
	}
	return place{Jobs: name("jobs"), Added: name("added"), Removed: name("removed"), Tested: name("tested"), Test: name("test"), Stopped: q.Get("refresh") == "off"}
}

func (p place) String() string {
	q := url.Values{}
	for key, name := range map[string]string{"jobs": p.Jobs, "added": p.Added, "removed": p.Removed, "tested": p.Tested, "test": p.Test} {
		if name != "" {
			q.Set(key, name)
		}
	}
	if p.Stopped {
		q.Set("refresh", "off")
	}
	if len(q) == 0 {
		return "/"
	}
	return "/?" + q.Encode()
}

// WithJobs is the same place with the last jobs of one printer open, or with "" of none.
func (p place) WithJobs(name string) place {
	p.Jobs = name
	return p
}

// WithTest is the same place with the question about one printer's test page.
func (p place) WithTest(name string) place {
	p.Test = name
	return p
}

type view struct {
	Title, User, Error string
	// Asked is the printer whose test page the dialog asks about; empty when there is no dialog.
	Asked string
	// Refresh is the address the page opens again by itself; empty when it does not.
	Refresh            string
	StopOrStart, Place place
	Done               string
	Listing            listing
	Server             string
	Printer            printer
	// Unread: the list could not be read, so the printer's jobs are not known. Look: link to the list.
	Unread, Look            bool
	Name, Address           string
	NameError, AddressError string
	Text                    string
	// SignIn is the address of the button "Sign in"; Other adds "Sign in as someone else".
	SignIn string
	Other  bool
}

func (a *app) printers(w http.ResponseWriter, r *http.Request, user string) {
	here := placeOf(r)
	v := view{Title: "Printers", User: user, Server: a.c.printServer}
	status, next := http.StatusOK, here
	next.Stopped = false
	var err error
	if v.Listing, err = a.list(r); err != nil {
		status, v.Error = http.StatusBadGateway, "Can't reach the print server."
	} else {
		if _, listed := v.Listing.find(here.Test); listed {
			v.Asked = here.Test
		}
		here.Test = ""
		next.Added, next.Removed, next.Tested, next.Test = "", "", "", ""
		if _, listed := v.Listing.find(here.Added); listed {
			v.Done = here.Added + " is added."
		} else if _, listed := v.Listing.find(here.Removed); here.Removed != "" && !listed {
			v.Done = here.Removed + " is removed."
		} else if _, listed := v.Listing.find(here.Tested); listed {
			v.Done = here.Tested + " has a test page to print. If it is off, it prints once it is on again."
		}
	}
	v.Place = here
	// The page's own reload would close the dialog.
	if here.Stopped || v.Asked != "" {
		v.StopOrStart = next
	} else {
		v.Refresh, v.StopOrStart = next.String(), here
		v.StopOrStart.Stopped = true
	}
	slices.SortStableFunc(v.Listing.Printers, func(x, y printer) int {
		if needsHand(x) != needsHand(y) {
			if needsHand(x) {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Name, y.Name)
	})
	a.render(w, status, "printers", v)
}

func (a *app) list(r *http.Request) (listing, error) {
	l, err := a.agent.list(r.Context())
	if err != nil {
		a.log.Error("list", "error", err.Error())
	}
	return l, err
}

func (a *app) add(w http.ResponseWriter, r *http.Request, user string) {
	name, address := strings.TrimSpace(r.PostFormValue("name")), strings.TrimSpace(r.PostFormValue("address"))
	v := view{Title: "Add a printer", User: user, Name: name, Address: address}
	if !validName.MatchString(name) {
		_, v.NameError = explain(agentError{"bad_name"})
	}
	if ip, err := netip.ParseAddr(address); err != nil || !ip.Is4() {
		_, v.AddressError = explain(agentError{"bad_address"})
	}
	if v.NameError != "" || v.AddressError != "" {
		a.render(w, http.StatusUnprocessableEntity, "add", v)
		return
	}
	// Not the request's context: a second press or a closed tab must not cut off a change that has begun.
	if err := a.agent.add(context.WithoutCancel(r.Context()), name, address); err != nil {
		a.log.Warn("add", "user", user, "printer", clip(name), "address", clip(address), "error", err.Error())
		field, text := explain(err)
		if text == "" || errors.Is(err, agentError{"name_in_use"}) {
			l, unread := a.list(r)
			if p, listed := l.find(name); listed && p.Address == address {
				http.Redirect(w, r, place{Added: name}.String(), http.StatusSeeOther)
				return
			}
			if text == "" {
				text, v.Look = unconfirmed(unread)
			}
		}
		switch field {
		case "name":
			v.NameError = text
		case "address":
			v.AddressError = text
		default:
			v.Error = text
		}
		a.render(w, http.StatusUnprocessableEntity, "add", v)
		return
	}
	a.log.Info("add", "user", user, "printer", name, "address", address)
	http.Redirect(w, r, place{Added: name}.String(), http.StatusSeeOther)
}

func (a *app) confirmRemove(w http.ResponseWriter, r *http.Request, user string) {
	l, err := a.list(r)
	if err != nil {
		a.message(w, r, http.StatusBadGateway, view{Title: "Can't reach the print server", Text: "Nothing was changed."})
		return
	}
	if p, listed := l.find(r.PathValue("name")); listed {
		a.render(w, http.StatusOK, "remove", view{Title: "Remove " + p.Name + "?", User: user, Printer: p})
		return
	}
	a.message(w, r, http.StatusNotFound, view{Title: "No such printer"})
}

func (a *app) remove(w http.ResponseWriter, r *http.Request, user string) {
	name := r.PathValue("name")
	if !validName.MatchString(name) {
		a.message(w, r, http.StatusNotFound, view{Title: "No such printer"})
		return
	}
	// Not the request's context: a second press or a closed tab must not cut off a change that has begun.
	err := a.agent.remove(context.WithoutCancel(r.Context()), name)
	if err == nil {
		a.log.Info("remove", "user", user, "printer", name)
		http.Redirect(w, r, place{Removed: name}.String(), http.StatusSeeOther)
		return
	}
	a.log.Warn("remove", "user", user, "printer", name, "error", err.Error())
	if errors.Is(err, agentError{"no_such_printer"}) {
		http.Redirect(w, r, place{Removed: name}.String(), http.StatusSeeOther)
		return
	}
	l, unread := a.list(r)
	p, listed := l.find(name)
	if unread == nil && !listed {
		http.Redirect(w, r, place{Removed: name}.String(), http.StatusSeeOther)
		return
	}
	p.Name = name
	v := view{Title: "Remove " + name + "?", User: user, Printer: p, Unread: unread != nil}
	if _, v.Error = explain(err); v.Error == "" {
		v.Error, v.Look = unconfirmed(unread)
	}
	a.render(w, http.StatusBadGateway, "remove", v)
}

func (a *app) testPage(w http.ResponseWriter, r *http.Request, user string) {
	name := r.PathValue("name")
	if !validName.MatchString(name) {
		a.message(w, r, http.StatusNotFound, view{Title: "No such printer"})
		return
	}
	// Not the request's context: a second press or a closed tab must not cut off a change that has begun.
	err := a.agent.testPage(context.WithoutCancel(r.Context()), name)
	if err == nil {
		a.log.Info("test page", "user", user, "printer", name)
		http.Redirect(w, r, place{Tested: name}.String(), http.StatusSeeOther)
		return
	}
	a.log.Warn("test page", "user", user, "printer", name, "error", err.Error())
	if errors.Is(err, agentError{"no_such_printer"}) {
		a.message(w, r, http.StatusNotFound, view{Title: "No such printer"})
		return
	}
	v := view{Title: "The test page was not sent"}
	if _, v.Text = explain(err); v.Text == "" {
		v.Title, v.Text = "Can't reach the print server", "The test page may be on its way. Look at the printer before you try again."
	}
	a.message(w, r, http.StatusBadGateway, v)
}

func (a *app) message(w http.ResponseWriter, r *http.Request, status int, v view) {
	v.User = a.user(r)
	a.render(w, status, "message", v)
}

func (a *app) fail(w http.ResponseWriter, r *http.Request, err error) {
	a.log.Error("internal", "error", err.Error())
	a.message(w, r, http.StatusInternalServerError, view{Title: "Something went wrong"})
}

func (a *app) render(w http.ResponseWriter, status int, page string, v view) {
	var out bytes.Buffer
	if err := a.pages[page].Execute(&out, v); err != nil {
		a.log.Error("render", "page", page, "error", err.Error())
		http.Error(w, "Something went wrong", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = out.WriteTo(w)
}

// explain gives a refusal's sentence and the field of the add form it is about, if any; no text when nobody answered.
func explain(err error) (field, text string) {
	var refused agentError
	if errors.As(err, &refused) {
		switch refused.code {
		case "bad_name":
			return "name", "A name is 1 to 32 lowercase letters, digits and dashes, and starts and ends with a letter or digit."
		case "bad_address":
			return "address", "The address must be an IPv4 address on the printers' network, such as 192.168.1.20."
		case "name_in_use":
			return "name", "A printer with that name exists. Remove it first, or choose another name."
		case "not_a_driverless_printer":
			return "address", "No driverless printer answered there. Check the address, that the printer is on, and that it supports AirPrint, Mopria or IPP Everywhere."
		case "busy":
			return "", "Another change is running. Try again in a minute."
		case "cups_failed", "cups_unreachable":
			return "", "The print server could not do it. Try again in a minute."
		}
	}
	return "", ""
}

// unconfirmed is for a change that got no answer and does not show in the list, or whose list is unread too.
func unconfirmed(unread error) (text string, look bool) {
	if unread != nil {
		return "Can't reach the print server. It may or may not have made the change.", true
	}
	return "The print server did not confirm it. Try again.", false
}

func ago(now, then int64) string {
	if then <= 0 {
		return ""
	}
	switch d := time.Duration(max(now-then, 0)) * time.Second; {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	}
}

type reason struct {
	Text  string
	Error bool
}

// reasons turns a printer's keywords into text, errors first.
func reasons(p printer) []reason {
	var all []reason
	for _, first := range []bool{true, false} {
		for _, keyword := range p.Warnings {
			if isError(keyword) == first {
				all = append(all, reason{capital(words(keyword)), first})
			}
		}
	}
	return all
}

// isError also counts a keyword with no weight, but not the one a printer may report for a moment as a job starts.
func isError(keyword string) bool {
	return keyword != "connecting-to-device" && !strings.HasSuffix(keyword, "-warning") && !strings.HasSuffix(keyword, "-report")
}

func needsHand(p printer) bool {
	return p.State == "stopped" || slices.ContainsFunc(p.Warnings, isError)
}

// queue counts the jobs of a queue, the one that prints apart.
func queue(jobs []job) string {
	printing := 0
	for _, j := range jobs {
		if j.State == "printing" {
			printing++
		}
	}
	switch waiting := len(jobs) - printing; {
	case printing == 0:
		return fmt.Sprintf("%d waiting", waiting)
	case waiting == 0:
		return fmt.Sprintf("%d printing", printing)
	default:
		return fmt.Sprintf("%d printing, %d waiting", printing, waiting)
	}
}

// words turns a printer's keyword, such as media-empty-error, into text.
func words(reason string) string {
	for _, suffix := range []string{"-error", "-warning", "-report"} {
		reason = strings.TrimSuffix(reason, suffix)
	}
	switch reason {
	case "offline", "timed-out":
		return "not answering"
	case "connecting-to-device":
		return "connecting"
	case "media-empty", "media-needed":
		return "out of paper"
	case "media-low":
		return "paper low"
	case "media-jam":
		return "paper jam"
	case "toner-low":
		return "toner low"
	case "toner-empty":
		return "out of toner"
	case "marker-supply-low":
		return "ink or toner low"
	case "marker-supply-empty":
		return "out of ink or toner"
	case "door-open", "cover-open", "interlock-open":
		return "cover open"
	}
	return strings.ReplaceAll(reason, "-", " ")
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func clip(s string) string {
	if len(s) > 64 {
		return strings.ToValidUTF8(s[:64], "") + "…"
	}
	return s
}
