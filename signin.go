package main

import (
	"cmp"
	"context"
	"crypto/subtle"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const callbackPath = "/auth/callback"

// provider reads the sign-in server's settings on first use, and again until that works: it may start after this service.
type provider struct {
	c      config
	client *http.Client
	mu     sync.Mutex
	oauth  *oauth2.Config
	verify *oidc.IDTokenVerifier
}

func (p *provider) get() (*oauth2.Config, *oidc.IDTokenVerifier, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.oauth == nil {
		// Not the request's context: the verifier keeps this one to fetch signing keys later.
		found, err := oidc.NewProvider(oidc.ClientContext(context.Background(), p.client), p.c.issuer)
		if err != nil {
			return nil, nil, err
		}
		endpoint := found.Endpoint()
		endpoint.AuthStyle = oauth2.AuthStyleInHeader
		p.oauth = &oauth2.Config{ClientID: p.c.clientID, ClientSecret: p.c.clientSecret, Endpoint: endpoint,
			RedirectURL: p.c.origin + callbackPath, Scopes: []string{oidc.ScopeOpenID, "profile", "groups"}}
		p.verify = found.Verifier(&oidc.Config{ClientID: p.c.clientID})
	}
	return p.oauth, p.verify, nil
}

// returnTo builds the address to come back to after a sign-in, from checked parts only: the add form with what was
// typed, or a printer's confirm page. Everything else is "", the list.
func returnTo(path string, form url.Values) string {
	if path == "/add" {
		typed := url.Values{}
		// The form's own maxlength; it also keeps the sign-in cookie small.
		for field, longest := range map[string]int{"name": 32, "address": 15} {
			if value := form.Get(field); value != "" && utf8.RuneCountInString(value) <= longest {
				typed.Set(field, value)
			}
		}
		if len(typed) == 0 {
			return path
		}
		return path + "?" + typed.Encode()
	}
	name, inside := strings.CutPrefix(path, "/printers/")
	name, isRemove := strings.CutSuffix(name, "/remove")
	if inside && isRemove && validName.MatchString(name) {
		return "/printers/" + name + "/remove"
	}
	return ""
}

// askedReturn is the page that the request's own "to" names, if it is one of this app's three.
func askedReturn(r *http.Request) string {
	to, err := url.Parse(r.URL.Query().Get("to"))
	if err != nil || to.Scheme != "" || to.Host != "" {
		return ""
	}
	return returnTo(to.Path, to.Query())
}

func withReturn(path, to string) string {
	if to == "" {
		return path
	}
	return path + "?" + url.Values{"to": {to}}.Encode()
}

func (a *app) signIn(w http.ResponseWriter, r *http.Request) {
	to := askedReturn(r)
	oauth, _, err := a.provider.get()
	if err != nil {
		a.log.Error("sign-in server", "error", err.Error())
		a.message(w, r, http.StatusBadGateway, view{Title: "Can't reach the sign-in server", Text: "Try again in a minute.", SignIn: withReturn("/auth/sign-in", to)})
		return
	}
	l := login{State: randomText(), Nonce: randomText(), Verifier: oauth2.GenerateVerifier(), Expires: a.now().Add(loginLength).Unix(), To: to}
	if err := a.sealer.set(w, loginCookie, l, loginLength); err != nil {
		a.fail(w, r, err)
		return
	}
	options := []oauth2.AuthCodeOption{oidc.Nonce(l.Nonce), oauth2.S256ChallengeOption(l.Verifier)}
	if r.URL.Query().Get("other") == "1" {
		options = append(options, oauth2.SetAuthURLParam("prompt", "login"))
	}
	http.Redirect(w, r, oauth.AuthCodeURL(l.State, options...), http.StatusFound)
}

func (a *app) callback(w http.ResponseWriter, r *http.Request) {
	var l login
	err := a.sealer.get(r, loginCookie, &l)
	clearCookie(w, loginCookie)
	query, again := r.URL.Query(), withReturn("/auth/sign-in", l.To)
	if err != nil || l.Expires <= a.now().Unix() || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(l.State)) != 1 {
		a.message(w, r, http.StatusBadRequest, view{Title: "Sign-in expired", Text: "Start again.", SignIn: again})
		return
	}
	if query.Get("error") != "" {
		a.log.Warn("sign-in refused", "error", clip(query.Get("error")))
		a.message(w, r, http.StatusForbidden, view{Title: "Not signed in", Text: "The sign-in server did not let this account in. " + a.membersOnly(), Other: true})
		return
	}
	oauth, verifier, err := a.provider.get()
	if err != nil {
		a.log.Error("sign-in server", "error", err.Error())
		a.message(w, r, http.StatusBadGateway, view{Title: "Can't reach the sign-in server", Text: "Try again in a minute.", SignIn: again})
		return
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), a.provider.client), 20*time.Second)
	defer cancel()
	token, err := oauth.Exchange(ctx, query.Get("code"), oauth2.VerifierOption(l.Verifier))
	if err != nil {
		a.log.Error("sign-in: code", "error", err.Error())
		a.message(w, r, http.StatusBadGateway, view{Title: "Sign-in failed", Text: "Start again.", SignIn: again})
		return
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := verifier.Verify(ctx, raw)
	if err != nil || subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(l.Nonce)) != 1 {
		a.log.Error("sign-in: ID token refused")
		a.message(w, r, http.StatusBadGateway, view{Title: "Sign-in failed", Text: "Start again.", SignIn: again})
		return
	}
	var claims struct {
		Username string   `json:"preferred_username"`
		Groups   []string `json:"groups"`
	}
	if err := id.Claims(&claims); err != nil || claims.Username == "" {
		a.log.Error("sign-in: claims missing")
		a.message(w, r, http.StatusBadGateway, view{Title: "Sign-in failed", Text: "Start again.", SignIn: again})
		return
	}
	if !slices.Contains(claims.Groups, a.c.group) {
		a.log.Warn("sign-in: not in the group", "user", claims.Username)
		a.message(w, r, http.StatusForbidden, view{Title: "Not allowed", Text: "You are signed in as " + claims.Username + ". " + a.membersOnly(), Other: true})
		return
	}
	if err := a.sealer.set(w, sessionCookie, session{User: claims.Username, Expires: a.now().Add(sessionLength).Unix()}, sessionLength); err != nil {
		a.fail(w, r, err)
		return
	}
	clearCookie(w, signedOutCookie)
	a.log.Info("signed in", "user", claims.Username)
	http.Redirect(w, r, cmp.Or(l.To, "/"), http.StatusSeeOther)
}

func (a *app) membersOnly() string {
	return "Only members of the group " + a.c.group + " can use this page. Ask the person who runs it to add you."
}
