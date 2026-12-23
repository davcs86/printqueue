package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

const (
	sessionCookie = "__Host-session"
	loginCookie   = "__Host-login"
	// Someone taken out of the group keeps the page this long at most.
	sessionLength = 8 * time.Hour
	loginLength   = 10 * time.Minute
	// Says that the person signed out here; it is long because a tab on a sleeping device may refresh much later.
	signedOutCookie = "__Host-signed-out"
	signedOutLength = 365 * 24 * time.Hour
)

type session struct {
	User    string `json:"u"`
	Expires int64  `json:"e"`
}

type login struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	// To is where to go afterwards, from returnTo; empty for the list.
	To      string `json:"t,omitempty"`
	Expires int64  `json:"e"`
}

var errCookie = errors.New("no valid cookie")

// sealer encrypts and authenticates cookies; a cookie's name is part of what is authenticated.
type sealer struct{ aead cipher.AEAD }

func newSealer(key string) sealer {
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	return sealer{aead}
}

func (s sealer) set(w http.ResponseWriter, name string, value any, length time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	setCookie(w, name, base64.RawURLEncoding.EncodeToString(s.aead.Seal(nil, nil, data, []byte(name))), int(length.Seconds()))
	return nil
}

func (s sealer) get(r *http.Request, name string, out any) error {
	cookie, err := r.Cookie(name)
	if err != nil {
		return errCookie
	}
	data, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return errCookie
	}
	plain, err := s.aead.Open(nil, nil, data, []byte(name))
	if err != nil {
		return errCookie
	}
	return json.Unmarshal(plain, out)
}

func clearCookie(w http.ResponseWriter, name string) { setCookie(w, name, "", -1) }

func setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

func randomText() string { return rand.Text() }
