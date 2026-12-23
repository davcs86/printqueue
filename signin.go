package main

import (
	"context"
	"crypto/subtle"
	"net/http"
	"slices"
	"sync"
	"time"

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

func (a *app) signIn(w http.ResponseWriter, r *http.Request) {
	oauth, _, err := a.provider.get()
	if err != nil {
		a.log.Error("sign-in server", "error", err.Error())
		a.message(w, http.StatusBadGateway, "Can't reach the sign-in server", "Try again in a minute.", true)
		return
	}
	l := login{State: randomText(), Nonce: randomText(), Verifier: oauth2.GenerateVerifier(), Expires: a.now().Add(loginLength).Unix()}
	if err := a.sealer.set(w, loginCookie, l, loginLength); err != nil {
		a.fail(w, err)
		return
	}
	http.Redirect(w, r, oauth.AuthCodeURL(l.State, oidc.Nonce(l.Nonce), oauth2.S256ChallengeOption(l.Verifier)), http.StatusFound)
}

func (a *app) callback(w http.ResponseWriter, r *http.Request) {
	var l login
	err := a.sealer.get(r, loginCookie, &l)
	clearCookie(w, loginCookie)
	query := r.URL.Query()
	if err != nil || l.Expires <= a.now().Unix() || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(l.State)) != 1 {
		a.message(w, http.StatusBadRequest, "Sign-in expired", "Start again.", true)
		return
	}
	if query.Get("error") != "" {
		a.log.Warn("sign-in refused", "error", clip(query.Get("error")))
		a.message(w, http.StatusForbidden, "Not signed in", "The sign-in server refused. This page is for members of the group "+a.c.group+".", true)
		return
	}
	oauth, verifier, err := a.provider.get()
	if err != nil {
		a.log.Error("sign-in server", "error", err.Error())
		a.message(w, http.StatusBadGateway, "Can't reach the sign-in server", "Try again in a minute.", true)
		return
	}
	ctx, cancel := context.WithTimeout(oidc.ClientContext(r.Context(), a.provider.client), 20*time.Second)
	defer cancel()
	token, err := oauth.Exchange(ctx, query.Get("code"), oauth2.VerifierOption(l.Verifier))
	if err != nil {
		a.log.Error("sign-in: code", "error", err.Error())
		a.message(w, http.StatusBadGateway, "Sign-in failed", "Start again.", true)
		return
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := verifier.Verify(ctx, raw)
	if err != nil || subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(l.Nonce)) != 1 {
		a.log.Error("sign-in: ID token refused")
		a.message(w, http.StatusBadGateway, "Sign-in failed", "Start again.", true)
		return
	}
	var claims struct {
		Username string   `json:"preferred_username"`
		Groups   []string `json:"groups"`
	}
	if err := id.Claims(&claims); err != nil || claims.Username == "" {
		a.log.Error("sign-in: claims missing")
		a.message(w, http.StatusBadGateway, "Sign-in failed", "Start again.", true)
		return
	}
	if !slices.Contains(claims.Groups, a.c.group) {
		a.log.Warn("sign-in: not in the group", "user", claims.Username)
		a.message(w, http.StatusForbidden, "Not allowed", "This page is for members of the group "+a.c.group+".", false)
		return
	}
	if err := a.sealer.set(w, sessionCookie, session{User: claims.Username, Expires: a.now().Add(sessionLength).Unix()}, sessionLength); err != nil {
		a.fail(w, err)
		return
	}
	a.log.Info("signed in", "user", claims.Username)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
