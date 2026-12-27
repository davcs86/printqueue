package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	agentListTimeout = 15 * time.Second
	// The agent asks a printer three times (15 s each), then CUPS builds the queue (90 s at most).
	agentChangeTimeout = 160 * time.Second
)

type job struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	User     string `json:"user"`
	State    string `json:"state"`
	Created  int64  `json:"created"`
	Finished int64  `json:"finished"`
	Pages    int    `json:"pages"`
}

type supply struct {
	Name    string `json:"name"`
	Percent int    `json:"percent"`
}

type printer struct {
	Name     string   `json:"name"`
	Model    string   `json:"model"`
	Address  string   `json:"address"`
	State    string   `json:"state"`
	Message  string   `json:"message"`
	Warnings []string `json:"warnings"`
	Supplies []supply `json:"supplies"`
	Jobs     []job    `json:"jobs"`
	Finished []job    `json:"finished"`
}

type listing struct {
	Time     int64     `json:"time"`
	Printers []printer `json:"printers"`
}

func (l listing) find(name string) (printer, bool) {
	for _, p := range l.Printers {
		if p.Name == name {
			return p, true
		}
	}
	return printer{}, false
}

// agentError is a refusal by the agent; code is one of its fixed words.
type agentError struct{ code string }

func (e agentError) Error() string { return "the agent refused: " + e.code }

type agent struct {
	base, token string
	client      *http.Client
}

func newAgent(base, token string) *agent {
	return &agent{base: base, token: token, client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (a *agent) call(ctx context.Context, timeout time.Duration, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	res, err := a.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 400 {
		var refusal struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &refusal) == nil && refusal.Error != "" {
			return agentError{refusal.Error}
		}
	}
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return fmt.Errorf("the agent answered %d", res.StatusCode)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (a *agent) list(ctx context.Context) (listing, error) {
	var l listing
	err := a.call(ctx, agentListTimeout, http.MethodGet, "/v1/printers", nil, &l)
	return l, err
}

func (a *agent) add(ctx context.Context, name, address string) error {
	return a.call(ctx, agentChangeTimeout, http.MethodPost, "/v1/printers", map[string]string{"name": name, "address": address}, nil)
}

// testPages prints a test page on every queue and gives the names of those that did not take it.
func (a *agent) testPages(ctx context.Context) ([]string, error) {
	var out struct {
		Failed []string `json:"failed"`
	}
	err := a.call(ctx, agentChangeTimeout, http.MethodPost, "/v1/test-pages", nil, &out)
	return out.Failed, err
}

func (a *agent) remove(ctx context.Context, name string) error {
	return a.call(ctx, agentChangeTimeout, http.MethodDelete, "/v1/printers/"+url.PathEscape(name), nil, nil)
}
