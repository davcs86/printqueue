package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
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
	mux.HandleFunc("GET /signed-out", func(w http.ResponseWriter, _ *http.Request) {
		a.message(w, http.StatusOK, "Signed out", "", true)
	})
	mux.HandleFunc("POST /sign-out", a.sameOrigin(func(w http.ResponseWriter, r *http.Request) {
		clearCookie(w, sessionCookie)
		http.Redirect(w, r, "/signed-out", http.StatusSeeOther)
	}))
	mux.HandleFunc("GET /{$}", a.signedIn(a.printers))
	mux.HandleFunc("GET /add", a.signedIn(func(w http.ResponseWriter, _ *http.Request, user string) {
		a.render(w, http.StatusOK, "add", view{Title: "Add a printer", User: user})
	}))
	mux.HandleFunc("POST /add", a.sameOrigin(a.signedIn(a.add)))
	mux.HandleFunc("GET /printers/{name}/remove", a.signedIn(a.confirmRemove))
	mux.HandleFunc("POST /printers/{name}/remove", a.sameOrigin(a.signedIn(a.remove)))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		a.message(w, http.StatusNotFound, "No such page", "", false)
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
			a.message(w, http.StatusForbidden, "Refused", "The form did not come from this page.", false)
			return
		}
		next(w, r)
	}
}

func (a *app) signedIn(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var s session
		if err := a.sealer.get(r, sessionCookie, &s); err != nil || s.User == "" || s.Expires <= a.now().Unix() {
			if r.Method != http.MethodGet {
				a.message(w, http.StatusUnauthorized, "Signed out", "Nothing was changed.", true)
				return
			}
			http.Redirect(w, r, "/auth/sign-in", http.StatusFound)
			return
		}
		next(w, r, s.User)
	}
}

type view struct {
	Title, User, Error string
	Refresh            int
	Listing            listing
	Server             string
	Printer            printer
	Name, Address      string
	Text               string
	SignIn             bool
}

func (a *app) printers(w http.ResponseWriter, r *http.Request, user string) {
	v := view{Title: "Printers", User: user, Refresh: 10, Server: a.c.printServer}
	status := http.StatusOK
	var err error
	if v.Listing, err = a.agent.list(r.Context()); err != nil {
		a.log.Error("list", "error", err.Error())
		status, v.Error = http.StatusBadGateway, "Can't reach the print server. This page tries again every 10 seconds."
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

func (a *app) add(w http.ResponseWriter, r *http.Request, user string) {
	name, address := strings.TrimSpace(r.PostFormValue("name")), strings.TrimSpace(r.PostFormValue("address"))
	if err := a.agent.add(r.Context(), name, address); err != nil {
		a.log.Warn("add", "user", user, "printer", clip(name), "address", clip(address), "error", err.Error())
		a.render(w, http.StatusUnprocessableEntity, "add", view{Title: "Add a printer", User: user, Name: name, Address: address, Error: explain(err)})
		return
	}
	a.log.Info("add", "user", user, "printer", name, "address", address)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *app) confirmRemove(w http.ResponseWriter, r *http.Request, user string) {
	l, err := a.agent.list(r.Context())
	if err != nil {
		a.log.Error("list", "error", err.Error())
		a.message(w, http.StatusBadGateway, "Can't reach the print server", "Nothing was changed.", false)
		return
	}
	for _, p := range l.Printers {
		if p.Name == r.PathValue("name") {
			a.render(w, http.StatusOK, "remove", view{Title: "Remove " + p.Name + "?", User: user, Printer: p})
			return
		}
	}
	a.message(w, http.StatusNotFound, "No such printer", "", false)
}

func (a *app) remove(w http.ResponseWriter, r *http.Request, user string) {
	name := r.PathValue("name")
	if !validName.MatchString(name) {
		a.message(w, http.StatusNotFound, "No such printer", "", false)
		return
	}
	if err := a.agent.remove(r.Context(), name); err != nil {
		a.log.Warn("remove", "user", user, "printer", name, "error", err.Error())
		a.message(w, http.StatusBadGateway, "Not removed", explain(err), false)
		return
	}
	a.log.Info("remove", "user", user, "printer", name)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *app) message(w http.ResponseWriter, status int, title, text string, signIn bool) {
	a.render(w, status, "message", view{Title: title, Text: text, SignIn: signIn})
}

func (a *app) fail(w http.ResponseWriter, err error) {
	a.log.Error("internal", "error", err.Error())
	a.message(w, http.StatusInternalServerError, "Something went wrong", "", false)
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

func explain(err error) string {
	var refused agentError
	if errors.As(err, &refused) {
		switch refused.code {
		case "bad_name":
			return "A name is 1 to 32 lowercase letters, digits and dashes, and starts and ends with a letter or digit."
		case "bad_address":
			return "The address must be an IPv4 address on the printers' network, such as 192.168.1.20."
		case "name_in_use":
			return "A printer with that name exists. Remove it first, or choose another name."
		case "not_a_driverless_printer":
			return "No driverless printer answered there. Check the address, that the printer is on, and that it supports AirPrint, Mopria or IPP Everywhere."
		case "busy":
			return "Another change is running. Try again in a minute."
		case "no_such_printer":
			return "That printer is already gone."
		case "cups_failed", "cups_unreachable":
			return "The print server could not do it. Try again; its log says why."
		}
	}
	return "Can't reach the print server. It may or may not have made the change: look at the list before trying again."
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
