// Command printqueue is a small page over a print server's agent: it shows the queues, adds and removes printers and
// prints test pages.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

type config struct {
	listen, origin                 string
	issuer, clientID, clientSecret string
	group, sealKey                 string
	agentURL, agentToken           string
	printServer                    string
}

func loadConfig(get func(string) string) (config, error) {
	c := config{listen: get("LISTEN"), origin: get("ORIGIN"), issuer: get("OIDC_ISSUER"), clientID: get("OIDC_CLIENT_ID"),
		clientSecret: get("OIDC_CLIENT_SECRET"), group: get("SSO_GROUP"), sealKey: get("SESSION_SEAL_KEY"),
		agentURL: get("AGENT_URL"), agentToken: get("AGENT_TOKEN"), printServer: get("PRINT_SERVER")}
	if c.listen == "" {
		c.listen = ":8080"
	}
	var problems []string
	for name, value := range map[string]string{"ORIGIN": c.origin, "OIDC_ISSUER": c.issuer, "OIDC_CLIENT_ID": c.clientID,
		"OIDC_CLIENT_SECRET": c.clientSecret, "SSO_GROUP": c.group, "AGENT_URL": c.agentURL, "PRINT_SERVER": c.printServer} {
		if value == "" {
			problems = append(problems, name+" is not set")
		}
	}
	if len(c.sealKey) < 32 {
		problems = append(problems, "SESSION_SEAL_KEY is shorter than 32 characters")
	}
	if len(c.agentToken) < 32 {
		problems = append(problems, "AGENT_TOKEN is shorter than 32 characters")
	}
	if u, err := url.Parse(c.origin); err != nil || u.Scheme != "https" || u.Host == "" || c.origin != "https://"+u.Host {
		problems = append(problems, "ORIGIN is not https://<host>")
	}
	if len(problems) > 0 {
		return c, errors.New(strings.Join(problems, "; "))
	}
	return c, nil
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	c, err := loadConfig(os.Getenv)
	if err != nil {
		log.Error("configuration", "error", err.Error())
		os.Exit(1)
	}
	server := &http.Server{Addr: c.listen, Handler: newApp(c, log).routes(), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: agentChangeTimeout + 20*time.Second, IdleTimeout: 60 * time.Second,
		MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(grace)
	}()
	log.Info("listening", "address", c.listen)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server", "error", fmt.Sprint(err))
		os.Exit(1)
	}
}
