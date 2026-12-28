# printqueue

A small page for a home print server: its printers, their queues, adding or removing a printer, and printing a test page.
Server-rendered Go, no JavaScript, no database.

It talks to the print agent of [homelab-proxmox](https://github.com/davcs86/homelab-proxmox)'s print server
(`docs/runbooks/print-host.md` there), which runs CUPS, and it runs as a tenant of
[homelab-platform](https://github.com/davcs86/homelab-platform) (`platform-tenant.yml`).

- **Sign-in:** OpenID Connect with PKCE. Members of one group may see everything, add or remove printers and print test
  pages; there is no lesser role. The session is an encrypted cookie that lasts 8 hours, so someone taken out of the group
  keeps the page that long at most.
- **Changes** need a form sent from the page itself, and each is logged with who made it.
- **Printers** must support AirPrint, Mopria or IPP Everywhere. The agent checks; this service only passes on the answer.
- **Test page:** each printer has a button for CUPS's own test page, and a dialog asks first. A printer that is off prints
  it once it is on again; one whose last test page still waits gets no second one. Needs an agent with
  `POST /v1/printers/<name>/test-page`.

## Settings

All are environment variables; it refuses to start when one is missing or malformed.

| Name | Value |
|---|---|
| `ORIGIN` | the page's address, `https://<host>` |
| `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET` | the sign-in server and this client; the redirect is `<ORIGIN>/auth/callback` |
| `SSO_GROUP` | the group whose members may use the page (claim `groups` of the ID token) |
| `SESSION_SEAL_KEY` | 32 characters or more; changing it signs everybody out |
| `AGENT_URL`, `AGENT_TOKEN` | the print agent, and its token (32 characters or more) |
| `PRINT_SERVER` | the name devices print to, shown on the page |
| `LISTEN` | `:8080` unless set |

`/healthz` answers while the service runs; it does not ask the agent.

## Work on it

```sh
go vet ./... && go test ./...
docker build -t printqueue . && scripts/smoke.sh printqueue
```

CI does the same and, on `main`, pushes `ghcr.io/davcs86/printqueue`.
