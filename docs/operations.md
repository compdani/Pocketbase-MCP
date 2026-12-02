# Operations

Deploying and running the module. How it works is in
[mcp-server.md](mcp-server.md) and [chat.md](chat.md).

## Pinned versions

Updated 2026-11-20.

| Item | Pin |
|---|---|
| Root module | `github.com/compdani/pocketbase-mcp`, standard library only, `go 1.26` |
| Stock PocketBase | `ganigeorgiev.com/pocketbase/pocketbase v0.41.1` and `ganigeorgiev.com/pocketbase/dbx v1.13.0`. PocketBase moved to this host at v0.41; v0.40.1 and earlier were `github.com/pocketbase/pocketbase`. |
| Fork | `github.com/compdani/pb-postgress` `master` at `9d70530d` (merge of PR #6, `remove-mysql`), tagged and pinned as `v0.41.7`. PostgreSQL only from this tag on. |
| Go toolchain | `go1.26.5`. Modules that depend on PocketBase (adapters, `auth/stockoauth`, examples) declare `go 1.27` and switch to `go1.27.0` automatically. |
| Databases tested | SQLite (stock), PostgreSQL 14 (fork). The fork no longer supports MySQL. |

Each adapter and example picks its PocketBase with its own `go.mod` (the fork
through a `replace`). The repository's `go.work` includes both adapters and
both examples; that works because stock PocketBase and the fork have different
module paths. If the fork moves to stock's path, the workspace must drop one of
them.

To try unmerged fork changes, point the fork modules at a local checkout for
the time being (`go mod edit -replace github.com/pocketbase/pocketbase=../path/to/pb-postgress`)
and don't commit that change.

## Deployment checklist (fork)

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
| Stock (`auth/stockoauth`) | `Config.RegistrationPerHourPerIP` | 10 | rolling hour |
| Fork | the auth collection's `registration.rateLimit` (counted per collection) | 10 (when 0) | clock hour |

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

The fork adapter's tests need a throwaway PostgreSQL:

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

1. Set every submodule's `require` of `github.com/compdani/pocketbase-mcp` (and
   `adapters/pocketbase`'s `auth/stockoauth`) to the new version. No
   `replace` for this repo goes in a submodule's `go.mod`: Go ignores a
   dependency's replaces, so another module would fail to build.
2. Run the tests above, then commit.
3. `sh scripts/release-tags.sh v0.2.0` checks the requires and creates the tags
   `v0.2.0`, `auth/stockoauth/v0.2.0`, `adapters/pocketbase/v0.2.0` and
   `adapters/pbpostgress/v0.2.0` on that commit. It prints the push command.
   Stop if the script fails; no release tags have been created. Chain the
   script and pushes with `&&` so a failed check also stops the pushes:

   ```sh
   sh scripts/release-tags.sh v0.2.0 &&
     git push origin master &&
     git push origin v0.2.0 auth/stockoauth/v0.2.0 adapters/pocketbase/v0.2.0 adapters/pbpostgress/v0.2.0
   ```
4. After pushing, `GOWORK=off go mod tidy` in each submodule records the
   root's checksum in its `go.sum` (a follow-up commit).

**The browser client** (`frontend/client`, `@pocketbase-mcp/chat-client`)
is versioned independently of the backend and released through a mirror
repository whose root is the package, because npm can't install a subdirectory
of a git repository:

1. Set `frontend/client/package.json`'s `version` to the release version and
   commit.
2. `scripts/release-chat-client.sh v0.1.9` checks the version and the tests,
   splits the client's history out (`git subtree split`), tags the split
   commit `chat-client/v0.1.9` and prints the push command for
   `github.com/compdani/pocketbase-mcp-chat-client` (`MIRROR` overrides it).
   It pushes nothing.
3. Hosts install the tagged package:

   ```sh
   npm install https://codeload.github.com/compdani/pocketbase-mcp-chat-client/tar.gz/refs/tags/v0.1.9
   ```

Chat client v0.1.9 is compatible with backend v0.1.8; a client update does
not require a backend release.

**The Swift chat package** (`frontend/swift`, `PocketBaseMCPChat`) is versioned
and released the same way through its mirror repository
(`github.com/compdani/pocketbase-mcp-chat-swift`), because SwiftPM requires
`Package.swift` at the repository root:

1. Set `frontend/swift/VERSION` to the release version and commit.
2. `scripts/release-chat-swift.sh v0.1.0` checks the version and runs
   `swift test --package-path frontend/swift`, splits `frontend/swift` with
   `git subtree split`, tags the split commit `chat-swift/v0.1.0`, and prints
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

A host then needs only `go get
github.com/compdani/pocketbase-mcp/adapters/pocketbase@v0.1.6`. A host on the
fork also needs the adapter's `replace github.com/pocketbase/pocketbase =>
github.com/compdani/pb-postgress v0.41.7` in its own `go.mod`, because that
replace is not inherited either.

## Migrating from customjs

customjs becomes the first app on this module. Keep what ChatGPT is
configured against:

- **Same PocketBase:** the stock adapter now builds against v0.41.1 on the
  new `ganigeorgiev.com` path. Move customjs off v0.40.1 first if it is
  still there; one binary can't contain both module paths.
- **Same paths:** `/mcp`, `/sse`, `/oauth/login`, `/oauth/token`,
  `/oauth/userinfo` and root discovery, through config.
- **Same clients:** import each `oauth_apps` record with its full callback
  URLs using `stockoauth.ImportHandClient`; secrets are re-hashed.
- **Config mapping:** `collectionPresets` and `collectionOrder` become a
  manifest, `mcp_tool_mode` becomes `toolMode`, and `mcp_write_roles` becomes
  a `field:role:<value>` policy.
- **Upstream login** (`auth_server_url`) can stay as an adapter until users
  sign in locally.
- **Test the live ChatGPT connector on a staging copy** before switching
  production.

A written migration guide is still on the [roadmap](roadmap.md).
