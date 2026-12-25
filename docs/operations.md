# Operations

Deploying and running the module. How it works is in
[mcp-server.md](mcp-server.md) and [chat.md](chat.md).

## Pinned versions

Updated 2026-12-25.

| Item | Pin |
|---|---|
| Root module | `github.com/compdani/pocketbase-mcp`, standard library only, `go 1.26` |
| PocketBase | The [compdani/PocketBase](https://github.com/compdani/PocketBase/releases/tag/v0.1.0) fork `v0.1.0` (upstream `v0.43.0`), through `replace ganigeorgiev.com/pocketbase/pocketbase => github.com/compdani/PocketBase v0.1.0`, with `ganigeorgiev.com/pocketbase/dbx v1.14.0`. Required by `adapters/pocketbase` and `examples/stock`. `auth/stockoauth` still builds against upstream `v0.41.1`. |
| Fork | [`github.com/compdani/pb-postgress v0.42.0`](https://github.com/compdani/pb-postgress/releases/tag/v0.42.0), required directly (its own module path, no `replace`), with `ganigeorgiev.com/pocketbase/dbx v1.14.0`. Includes the dashboard extension page hooks. PostgreSQL only. |
| Go toolchain | `go1.26.5`. Modules that depend on PocketBase (adapters, `auth/stockoauth`, examples) declare `go 1.27` and switch to `go1.27.0` automatically. |
| Databases tested | SQLite (PocketBase fork), PostgreSQL 14 (pb-postgress). pb-postgress no longer supports MySQL. |

The PocketBase fork is picked with a `replace`, and a host app needs the same
`replace` in its own `go.mod`: Go never applies a dependency's replaces.
pb-postgress is an ordinary requirement. The repository's `go.work` includes
both adapters and both examples; that works because the two forks have
different module paths.

To try unmerged fork changes, point the fork modules at a local checkout for
the time being (`go mod edit -replace github.com/compdani/pb-postgress=../path/to/pb-postgress`)
and don't commit that change.

## Deployment checklist (pb-postgress)

1. **Back up first.** The fork's migration that hashes OAuth client secrets
   can't be undone. Back up the database and save any client secrets you still
   need before it runs.
2. **Set the "Sign-in app URL"** in the `users` collection's OAuth2 server
   settings to the main app (for example `https://pocket.dreia.org`), so every
   app on the database sends sign-in there.
3. **ID tokens are now RS256.** Apps that verify them must switch from HS256
   and fetch keys from the collection's `/jwks` endpoint. Include the new
   signing key in backups.
4. **Self-registration:** leave it off, or turn it on with an allowed-hosts
   list. Every token issued is a full user session (see below).
5. **Test with real clients on a public staging URL:** ChatGPT with a
   hand-created client (steps in
   [verification/MILESTONE-3-REPORT.md](../verification/MILESTONE-3-REPORT.md)),
   and one self-registering client such as Claude Code.

## Dynamic Client Registration across hosts

For a fork deployment where one app serves `/mcp` and another hosts sign-in,
both apps use the same database and auth collection. Enable the collection's
OAuth2 server and Dynamic Registration. Set **Sign-in app URL** to the public
base URL of the identity app. On the MCP app, mount the `pbpostgress` adapter
with `OAuth.Mode` set to `native`, select that collection with
`OAuth.Collection` or `Auth.Collection`, and set `OAuth.PublicBaseURL` to the
public base URL of the MCP app.

If **Allowed redirect hosts** is populated, include the client's callback
hostname. For Slackbot, use `oauth2.slack.com` for its callback at
`https://oauth2.slack.com/external/auth/callback`. In Slack, enter the full MCP
URL ending in `/mcp`, select **Dynamic Client Registration**, and leave the
optional identity fields blank. Slack uses those fields after authentication.
[Slack MCP setup](https://docs.slack.dev/ai/slackbot-mcp-client/)
and [callback requirements](https://docs.slack.dev/reference/methods/apps.manifest.create/).

### Verify after deployment

Set these values to the public URLs and auth collection for your deployment.
These requests check discovery without creating a client.

```sh
mcp_base=https://property.example.com
identity_base=https://identity.example.com
issuer_path=/api/collections/users/oauth2-server

curl -si -X POST "$mcp_base/mcp" \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"discovery-check","version":"1"}}}'
curl -si "$mcp_base/.well-known/oauth-protected-resource/mcp"
curl -si "$identity_base/.well-known/oauth-authorization-server$issuer_path"
```

| Check | Expected result | If it differs |
|---|---|---|
| Unauthenticated MCP request | `401` with `WWW-Authenticate: Bearer resource_metadata="…"` pointing to protected-resource metadata on the MCP host | Check the deployed mount's OAuth mode and whether the proxy forwards the header. |
| Protected-resource metadata | `200` with `resource` equal to the full MCP URL and `authorization_servers` containing the identity base plus `issuer_path` | A `404` indicates a missing discovery route or proxy mapping. If the host is wrong, check **Sign-in app URL** and any `OAuth.IssuerBaseURL` override. |
| Authorization-server metadata | `200` with the same `issuer`, a `registration_endpoint` on the identity host, and `S256` PKCE support | If `registration_endpoint` is missing, check Dynamic Registration on the advertised auth collection. A legacy root discovery document may describe a separate manual OAuth flow. |

Once these checks pass, connect a test account in the client and run a read
tool. If registration rejects the callback, verify its hostname against the
issuer's allowed list and check for `429` responses from registration rate
limiting.

## Chat providers

Managed chat providers add three private collections (`_mcpChatProviders`,
`_mcpChatProviderAuth`, `_mcpChatSettings`). API keys, header values and
ChatGPT/Codex credentials are encrypted at rest. Set a 32-character `PB_ENCRYPTION_KEY` (or
the app's configured encryption env) before adding a provider with a secret;
without it the settings API refuses to store one. Changing the key makes
existing stored secrets unreadable: re-enter provider keys and sign in Codex
again after a rotation.

The settings API is mounted under the chat prefix and is superuser-only. It
uses its own authenticator, so `Auth.AllowSuperusers` does not have to be on
for normal chat just to let an administrator manage providers. Normal chat
users can still see the `choices` in `/status` but can never read a key, header
value or token.

For a first boot, `MCP_CHAT_PROVIDERS_FILE` can seed a JSON catalog (see
[`examples/chat-providers.example.json`](../examples/chat-providers.example.json)).
Keep any file that contains `apiKey` values out of version control and mode
`0600`; the settings API is the preferred place for later changes. Codex plan
usage is offered by OpenAI for open-source and locally hosted apps; a paid or
remotely hosted deployment is expected to apply through OpenAI's interest form.

## Full session reuse

Tokens issued to an MCP client are ordinary PocketBase session tokens:

- They work against the whole PocketBase REST API, not just `/mcp`.
- The only way to revoke one is to rotate the user's token key, which also
  signs that user out of the browser and every other client. Revoking a
  single client's tokens isn't possible.
- Revoking a self-registered client stops new sign-ins; tokens it already has
  stay valid until they expire.
- The fork's identity scopes are not MCP-specific grants, so the module does
  not claim conformance with the MCP OAuth audience-binding profile.

## Self-registration rate limits

Both hosts limit self-registration (Dynamic Client Registration) per client
IP per hour:

| Host | Setting | Default | Window |
|---|---|---|---|
| Both forks (native OAuth) | the auth collection's `registration.rateLimit` (counted per collection) | 10 (when 0) | clock hour |
| Legacy `auth/stockoauth` | `Config.RegistrationPerHourPerIP` | 10 | rolling hour |

Both use PocketBase's `RealIP()`. Behind a reverse proxy, configure
PocketBase's trusted-proxy headers, or every registration looks like it comes
from the proxy and they all share one quota.

The counts live in each process's memory: a restart resets them, and N
instances behind a load balancer allow N times the limit. For more than one
instance, rate-limit the register path at your proxy or load balancer
(`/oauth/register` on stock, `/api/collections/<collection>/oauth2-server/register`
on the fork), or keep self-registration off.

Per-user rate limits and a concurrency cap for `/mcp` itself are not built
yet ([roadmap.md](roadmap.md)).

## Running the tests

```sh
go test -race ./...                               # root module
(cd adapters/pocketbase && go test -race ./...)   # stock adapter
(cd frontend/client && node --test)               # browser client
swift test --package-path frontend/swift          # Swift client & SwiftUI chat UI
```

Run `sh scripts/test-go.sh -race` to test all Go modules. With PostgreSQL tools
on PATH it creates a private socket-only cluster and removes it on exit.
Alternatively set `PB_TEST_DB_DSN` to a disposable test database. This script
ignores the application's `PB_DB_DSN`.

To run just the fork adapter tests with a throwaway PostgreSQL instance:

```sh
initdb -D /tmp/pgtest -U postgres -A trust
pg_ctl -D /tmp/pgtest -o "-p 55461 -k ''" -w start
createdb -h 127.0.0.1 -p 55461 -U postgres pbmcp_test
(cd adapters/pbpostgress && \
  PB_DB_DSN='postgres://postgres@127.0.0.1:55461/pbmcp_test?sslmode=disable' \
  go test -race -p 1 ./...)
pg_ctl -D /tmp/pgtest -m fast -w stop && rm -rf /tmp/pgtest
```

The fork tests turn request logging off (`Logs.MaxDays = 0`) to avoid a data
race in the fork's own background logging; the real fix belongs in the fork.

The repository's `go.work` joins the root module, the submodules and the
examples, so these run against the checkout. The examples also keep their own
`replace` lines, so `GOWORK=off go build` works in them (for a Docker build of
an example). The submodules don't: they require the released root version,
which only exists once it is tagged.

## Releasing

The root module and the submodules (`auth/stockoauth`, `adapters/pocketbase`,
`adapters/pbpostgress`) are released together, with one version:

1. Set every submodule's `require` of `github.com/compdani/pocketbase-mcp` to
   the new version (`adapters/pocketbase` no longer requires `auth/stockoauth`). No
   `replace` for this repo goes in a submodule's `go.mod`: Go ignores a
   dependency's replaces, so another module would fail to build.
2. Run the tests above, then commit.
3. `sh scripts/release-tags.sh v0.3.5` checks the requires, runs
   `scripts/test-go.sh` and creates the tags
   `v0.3.5`, `auth/stockoauth/v0.3.5`, `adapters/pocketbase/v0.3.5` and
   `adapters/pbpostgress/v0.3.5` on that commit. It prints the push command.
   Stop if the script fails; no release tags have been created. Chain the
   script and pushes with `&&` so a failed check also stops the pushes:

   ```sh
   sh scripts/release-tags.sh v0.3.5 &&
     git push origin master &&
     git push origin v0.3.5 auth/stockoauth/v0.3.5 adapters/pocketbase/v0.3.5 adapters/pbpostgress/v0.3.5
   ```
4. After pushing, `GOWORK=off go mod tidy` in each submodule records the
   root's checksum in its `go.sum` (a follow-up commit).

**The browser client** (`frontend/client`, `@pocketbase-mcp/chat-client`)
is versioned independently of the backend and released through a mirror
repository whose root is the package, because npm can't install a subdirectory
of a git repository:

1. Set `frontend/client/package.json`'s `version` to the release version and
   commit.
2. `scripts/release-chat-client.sh v0.3.1` checks the version and runs
   both the unit tests and `npm run test:openui` (install the [test dependencies](../frontend/client/README.md) first),
   splits the client's history out (`git subtree split`), tags the split
   commit `chat-client/v0.3.1` and prints the push command for
   `github.com/compdani/pocketbase-mcp-chat-client` (`MIRROR` overrides it).
   It pushes nothing.
3. Hosts install the tagged package:

   ```sh
   npm install https://codeload.github.com/compdani/pocketbase-mcp-chat-client/tar.gz/refs/tags/v0.3.1
   ```

Chat client v0.3.1 works with backend v0.1.8 and later; its tool hints and
`listTools` need backend v0.3.0 with `ToolHints` on, and are skipped on a
server that doesn't report `features.toolHints`.

**The Swift chat package** (`frontend/swift`, `PocketBaseMCPChat`) is versioned
and released the same way through its mirror repository
(`github.com/compdani/pocketbase-mcp-chat-swift`), because SwiftPM requires
`Package.swift` at the repository root:

1. Set `frontend/swift/VERSION` to the release version and commit.
2. `scripts/release-chat-swift.sh v0.2.2` checks the version and runs
   `swift test --package-path frontend/swift`, splits `frontend/swift` with
   `git subtree split`, tags the split commit `chat-swift/v0.2.2`, and prints
   the push command (`MIRROR` overrides it). It pushes nothing.

**Message size on the fork.** A chat message (and any other stored JSON
payload) may be up to 4 MiB, as on stock PocketBase. The fork store raises the
field maximum of an existing install in place on startup; the column type
doesn't change.

**Fork v0.41.7 drops MySQL.** pb-postgress v0.41.7 runs on PostgreSQL only;
the fork store no longer carries the 60 KiB MySQL payload limit or the MySQL
error matching. The chat collections keep their schema (plain `UNIQUE`
indexes over derived slot columns, bounded text fields), so an existing
PostgreSQL install upgrades in place with no migration. A fork app on MySQL
must move to PostgreSQL before taking this version.

**Upgrading to v0.1.6.** Passing `ChatConfig.ProviderStore` now turns on the
provider catalog by itself (a host-owned catalog, without the admin routes).
A host that passed it together with a single `Provider` or a custom runner,
where it used to be ignored, now fails at startup: drop one of the two.

A host then needs only `go get` of its adapter (for example
`github.com/compdani/pocketbase-mcp/adapters/pbpostgress`). A host of
`adapters/pocketbase` also needs the fork's `replace` in its own `go.mod`,
because a replace is not inherited: `replace
ganigeorgiev.com/pocketbase/pocketbase => github.com/compdani/PocketBase v0.1.0`.

## Moving a pb-postgress app to fork v0.41.8

From v0.3.1, `adapters/pbpostgress` requires pb-postgress v0.41.8, which
changed its module path. Upgrade the adapter and the app together: an app that
still imports the old path ends up with two copies of the fork.

1. **Change the imports** in all Go files, including generated migrations:
   `github.com/pocketbase/pocketbase` → `github.com/compdani/pb-postgress`,
   `github.com/pocketbase/dbx` → `ganigeorgiev.com/pocketbase/dbx`. Update any
   `-X github.com/pocketbase/pocketbase.Version` build flag too.
2. **Update `go.mod`:** drop the `github.com/pocketbase/pocketbase` require and
   replace, `go get github.com/compdani/pb-postgress@v0.41.8`, then
   `go mod tidy`.
3. **Fix the API changes** in the app's own code:
   `app.SaveWithContext(ctx, m)` becomes `app.WithContext(ctx).Save(m)`
   (likewise `Delete`, `Validate`, backups), and hook events lose `Context`
   (use `e.App.Context()`). Custom expand fetch funcs receive the relation
   field instead of the collection and must refuse `relField.Hidden` for
   non-superusers themselves. The fork's
   [migration notes](https://github.com/compdani/pb-postgress/blob/v0.41.8/docs/backports/v0.43.md#migrating-code-built-on-pgbase)
   have the full table.
4. **Check the proxy and the sign-in app URL.** Hosted sign-in forms now need a
   matching `Origin`, so the proxy must preserve `Host` and send
   `X-Forwarded-Proto: https`. The issuer no longer falls back to the
   Application URL: apps that share a database and sign in on one main app
   must set **Sign-in app URL**.

## Moving a pb-postgress app to fork v0.42.0

From v0.3.5, `adapters/pbpostgress` requires pb-postgress v0.42.0. Coming from
v0.41.7 or earlier, do the steps above first. The adapter's API doesn't change,
but review the app's own code (the fork's
[API changelog](https://github.com/compdani/pb-postgress/blob/v0.42.0/docs/api-changelog-v0.42.0.md)
has the details):

1. **Lock rows you read and then update.** Write transactions now run in
   parallel. A transaction that computes a new value from a record must fetch it
   with `core.LockForUpdate`, or a parallel one can overwrite the change. The
   adapter's own chat and provider stores already handle this.
2. **Raw SQL:** pass `string(b)`, not `[]byte`, into text and JSON columns.
3. **Check PostgreSQL's `max_connections`.** Each app instance can open up to 32
   write connections in addition to `DataMaxOpenConns`.

## Moving the PocketBase adapter to the compdani/PocketBase fork

From this release on, `adapters/pocketbase` requires the fork and uses its
OAuth2 server instead of `auth/stockoauth`. An app upgrading from upstream
PocketBase v0.41.1 with module OAuth:

1. **Point PocketBase at the fork** in the app's `go.mod`:
   `require ganigeorgiev.com/pocketbase/pocketbase v0.43.0` and
   `replace ganigeorgiev.com/pocketbase/pocketbase => github.com/compdani/PocketBase v0.1.0`,
   then `go mod tidy`. Imports don't change.
2. **Fix the v0.43 API changes** in the app's own code: the `...WithContext`
   app methods are gone (`app.SaveWithContext(ctx, m)` becomes
   `app.WithContext(ctx).Save(m)`, likewise `Delete`, `SaveNoValidate`,
   `Validate`, `CreateBackup` and `RestoreBackup`), hook events lose their
   `Context` field (use `e.App.Context()`), and validators and field
   validation drop their `ctx` argument. See the fork's `CHANGELOG.md`.
3. **Turn on the collection's OAuth2 server** (Options → OAuth2 server), with
   Dynamic client registration if MCP clients register themselves, and
   `rootDiscovery` if a client only reads root discovery documents.
4. **Change `OAuthConfig.Mode`** from `module` to `auto` (or `native`).
   `module` is now a startup error. `Adapter.Provider()` is gone.
5. **Reconnect the clients.** Module OAuth's clients and codes (its own
   collections) aren't carried over and can be deleted once nothing uses
   them. Re-create hand-made clients (ChatGPT) as OAuth2 server clients and
   enter the new ID and secret in the client; self-registering clients
   register again on their next sign-in. The issuer moves from the app root to
   `<base>/api/collections/<collection>/oauth2-server`, and `/oauth/login`,
   `/oauth/token`, `/oauth/userinfo` and `/oauth/register` stop existing.
   Existing PocketBase tokens keep working until they expire.

Chat apps can also register the optional model settings page
(`srv.RegisterModelSettings(se)`; see
[chat.md](chat.md#managing-providers)).

## Migrating from customjs

customjs becomes the first app on this module. Keep what ChatGPT is
configured against:

- **PocketBase fork:** the adapter requires compdani/PocketBase v0.1.0
  (upstream v0.43.0), so customjs moves to it first (see the section above);
  one binary can't contain both module paths.
- **Same MCP paths:** `/mcp` and `/sse`. Sign-in moves to the auth
  collection's OAuth2 server, so `/oauth/*` goes away; turn on
  `rootDiscovery` for clients that read root discovery documents.
- **Clients:** re-create each `oauth_apps` record as an OAuth2 server client
  with its full callback URLs and give ChatGPT the new ID and secret.
- **Config mapping:** `collectionPresets` and `collectionOrder` become a
  manifest, `mcp_tool_mode` becomes `toolMode`, and `mcp_write_roles` becomes
  a `field:role:<value>` policy.
- **Upstream login** (`auth_server_url`) can stay as an adapter until users
  sign in locally.
- **Test the live ChatGPT connector on a staging copy** before switching
  production.

A written migration guide is still on the [roadmap](roadmap.md).
