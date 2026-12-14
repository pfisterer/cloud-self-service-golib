# cloud-self-service-golib

The Go code that more than one service of the cloud self-service platform needs,
kept in one place instead of copied.

Used by [dynamic-zones](https://github.com/pfisterer/dynamic-zones),
[openstack-management-api](https://github.com/pfisterer/openstack-management-api),
[role-provider-service](https://github.com/pfisterer/role-provider-service) and the AI service's management API.

## What belongs in here

**Only code that at least two services need identically, and that carries no
domain logic.** That rule is the whole design. A shared library without an entry
condition becomes the place where things are put when they fit nowhere else, and
then every service depends on every other service's leftovers.

Applied to what exists today:

- `envconf` qualifies — three copies existed, and they had drifted apart.
- `logging` qualifies — three copies of the same file under two names.
- HTTP error mapping: **the mechanism is shared, the tables are per service.** All three services had a file for it, and the mappings differ deliberately: one falls back to 400 with the operation's message, another to 500 or 502 with a fixed text. So `apierr` shares the shape of an answer (status, code, text), the order in which a classification is made and the rendering for REST and MCP; which errors a service tells apart and what it answers otherwise stay in that service's table.
- `mcpserve` qualifies — the wiring around an MCP endpoint was written twice,
  and the read-only gate came out character-for-character identical both times.
  What did *not* come along is the error rendering: one service wraps the cause,
  the other deliberately shows only the message. That is the same kind of
  distinction as the HTTP mapping above: the rendering of an `apierr.Error` is shared, what a tool's error text says around it is the service's.
- **Texts for people in German and English** (`msg`): every service answers in the language the caller asks for by `Accept-Language`, German by default, and the parsing of that header, the pair type and how an error carries it must be the same everywhere, or one service answers a person in English and the next in German.
- **Contracts between the services** qualify although they name a domain word, because two services must mean the same thing by them or the data between them is wrong: `calendar` (the windows of a budget, 24h, 7d, 30d, total, and the period of a usage report), which the AI service books in and the budget tree grants in, and `page` (how a list pages). The rule above still holds for them in its own way: the definition is shared, the subset a service offers is its own (`calendar.Only`: the budget tree offers no `total`).
- Anything else that mentions a zone, a project, a group or a quota does not qualify
  by definition.

Two things that look shareable and are not, so nobody has to rediscover it:

- **`internal/generated_docs/embedded.go`** is byte-identical in all three
  services and still cannot move. `//go:embed swagger.json` resolves relative to
  the package directory, so the file has to sit where it is embedded.
- **The generated role-provider client** belongs with the OpenAPI spec it is
  generated from, not here. Code generation from a published spec is the better
  mechanism, and it already exists.

## Using it

```
go get github.com/pfisterer/cloud-self-service-golib@latest
```

```go
import (
    "strings"

    "github.com/pfisterer/cloud-self-service-golib/envconf"
    "github.com/pfisterer/cloud-self-service-golib/logging"
)

cfg := Config{
    Port:    envconf.Int("API_PORT", 8080),
    DevMode: envconf.Bool("API_DEV_MODE", false),
    Origins: envconf.StringSlice("CORS_ALLOWED_ORIGINS", nil),
    Admins:  envconf.StringSet("SUPERADMIN_EMAILS", nil, strings.ToLower),
}

logger, log := logging.Init(cfg.DevMode)
defer logger.Sync()
```

The module is public, so nothing has to be configured to consume it: no
`GOPRIVATE`, no credentials in the container build, `go mod download` works as
it does for any other dependency.

## Versioning

Semver git tags, `v0.1.0` onwards. There is no VERSION file — for a library the
tag *is* the version, and a second copy of it in the tree would only be a second
thing that can be wrong.

While the major version is 0, a minor bump may break compatibility. That is
intentional for now: the API here is young and the three consumers are known.

Each service upgrades on its own schedule; nothing forces them to move together.
The price of that is the other direction — a fix here reaches production only
after three bumps and three releases, so it is worth having Dependabot or
Renovate raise those pull requests rather than remembering to.

Tags are immutable once the Go module proxy has seen them. A tag that turns out
wrong is not moved, it is superseded by the next one.

## Packages

### `msg`

Texts for people in German and English, chosen per request. Dependency-free (standard library only).

- **Pairs, not keys.** `msg.T(de, en)` is a `Text`; `msg.F(de, en, args...)` formats both like `fmt.Sprintf` with the same args, writing an arg that is a `Text` (or an error carrying one) in each side's language. `Raw(s)` is the same in both (names, ids, another system's message). `In(lang)` renders, falling back to German where English is empty; `String()` is German, so `%s` prints German; `Complete()` says both are there, `IsZero()` that neither is. A constructor that takes both languages cannot be called with one, which is the check that nothing reaches people in German only.
- **Errors.** `msg.Errorf(de, en, args...)` is `fmt.Errorf` for both languages (`%w` wraps as there, `errors.Is`/`errors.As` see through it); `msg.Wrap(kind, text)` is an error that is `kind` for `errors.Is` with `text` as its message (a sentinel decides the status, the text is what people read); `msg.Err(text)`. They implement `Localized` (`Text() Text`), as does `apierr.Error`. `TextOf(err)` is an error's text in both languages when it carries one and a wrapper adds nothing to it, else its `Error()` in both. `Localize(err, lang)` is err with its text in lang for an answer that can only be a string, still wrapping err.
- **The language.** `Lang` is `msg.DE` or `msg.EN`, `msg.Default` is German. `FromAcceptLanguage(header)` takes the tag of ours with the highest q (`de-DE`, `en-US`, `en_GB` count by their prefix, `q=0` refuses, the first of equals wins), German when the header is empty or names neither. `ParseLang(tag)` reads one tag that way, `Langs()` are both, German first. `WithLang`/`LangFrom`/`LangOf(ctx)` carry it through a context; `FromRequest(r)` is the context's, else the header's. `ginweb.Language()` stores it for every request, `mcpserve.Handler` for every MCP call.
- **Not translated:** logs (an error's `Error()` stays German), stored texts (a history note written once is read in the language it was written in), and the stable `code` of an answer, which is what a client matches on.

```go
var errTaken = msg.Wrap(common.ErrConflict, msg.T("Der Name ist schon vergeben.", "The name is already taken."))

func check(n int, limit int) error {
    if n > limit {
        return msg.Errorf("Höchstens %d erlaubt, nicht %d.", "At most %d allowed, not %d.", limit, n)
    }
    return nil
}

r.Use(ginweb.Language())                   // on the engine, before the routes
ginweb.AbortError(c, classifier.Classify(err)) // {"error": "<text in the caller's language>", "code": "…"}
```

### `envconf`

Reads configuration from environment variables. One rule, applied everywhere:
unset, empty and whitespace-only all mean "use the default", and values are
trimmed.

That rule is the reason this package exists. The three services had the same
function under the same name with different behaviour — two trimmed, one did
not — so a Helm value with a trailing blank worked in two services and broke in
the third.

A value that cannot be parsed as an integer or boolean falls back to the default
and writes one line to stderr. It does not abort: this runs before the logger
exists, and killing the process over a typo in an optional setting is worse than
continuing. But a *silent* fallback is how a typo reaches production, so the
line on stderr is not decoration.

### `authn`

`CutBearerPrefix` and `Scheme` for taking a credential out of an `Authorization`
header — both were duplicated verbatim, and `Scheme` is what makes a rejected
request loggable without writing the credential into the log.

`Claims` and `Identity` are here for a different reason. The code was not
copied; the *answer* has to be the same everywhere. A token issued for a person
by one service and a group resolved for that person by another only line up if
both mean the same string by "who this is" — and they did not.
openstack-management-api fills `PreferredUsername` from an API token and then
resolves groups by e-mail, so such a token authenticates cleanly and belongs to
no group at all.

`Identity` is deliberately not called `Email`. Which claim is canonical is
expected to be reopened: Moodle's LTI privacy settings decide whether names and
addresses are released at all, and where they are not, an opaque id or a
matriculation number is all there is. When that changes, this one function
changes — not a column in three databases.

`SecretEqual` and `BearerIs` are for the machine-to-machine routes that check one configured static token: `SecretEqual(got, want)` compares in constant time, and an empty `want` never matches, so a token that was not configured locks the route instead of opening it; `BearerIs(header, want)` is `CutBearerPrefix` followed by `SecretEqual`. What a refusal looks like stays with each router.

`ActAs(header, actor, mayActAs)` is acting on behalf of a person, for an admin working on a ticket: every service reads the same header, `X-Act-As` (`ActAsHeader`), and decides on its own whether the caller may, trusting no other service's answer. Without the header the identity is the actor's; with it, the address in it, in the canonical form of `CanonicalEmail` (anything that is not a plain ASCII address is `ErrActAsInvalid`). Naming oneself needs no right; anything else without `mayActAs` is `ErrActAsForbidden`, never a silent fallback to the actor (an admin who believes they act for somebody else and acts as themself would act on the wrong things); a value that is no e-mail address is `ErrActAsInvalid`. `ErrActAsNeedsSignIn` is for a service to answer a request with an API token that names someone: acting on behalf is for people signed in, not for credentials. `IsWrite(method)` (anything but GET, HEAD and OPTIONS) is what decides whether a request is logged with its actor while acting on behalf.

Identity rules: the identity is the e-mail address and nothing else — there is no fallback to `preferred_username` or `sub`, because those are other namespaces and an account without an address whose username looks like somebody's address would become that person. `CanonicalEmail` is the one definition of a valid identity: trimmed of ASCII blanks, plain printable ASCII without blanks, exactly one `@` with something on both sides, none of `"(),:;<>[\]`, no empty dot-separated part, at most 254 characters, then lowercased (providers release addresses in whatever case the directory holds, and two spellings of one address are one person); a dotless domain such as `alertmanager@platform` is allowed for service identities. Non-ASCII is refused rather than normalised, and checked before lowercasing, because Unicode case folding maps some non-ASCII letters onto ASCII ones (the Kelvin sign `K` lowercases to `k`). `Claims` decoded from JSON — a token's claims, as `oidcauth.Verify` produces them — count only with `email_verified` true (the boolean, or the string `"true"`); `Claims` built in code (an API token's subject, the `X-Act-As` target, a development user) are the service's own word and need no flag. `CheckIdentity` returns the identity or why there is none (`ErrNoEmail`, `ErrEmailNotVerified`, `ErrInvalidEmail`); `Identity` is the same without the reason, `""` when there is none. Service accounts (Keycloak client-credentials tokens: `preferred_username` `service-account-…`, no address) have no identity: no service of the platform accepts them, machines use the services' API tokens or static bearer tokens. Should one ever be needed, it gets an explicit form that cannot contain `@`, added in `CheckIdentity`, not a fallback. `ActAs` validates its header with `CanonicalEmail` as well.

### `oidcauth`

Verifies OIDC ID tokens, and does not make the identity provider a condition for starting up. Both services used to build their verifier with `oidc.NewProvider`, which fetches the issuer's discovery document, and treated a failure as fatal: while the provider was unreachable, every pod that restarted crashed and kept crashing, so the service stayed down even after its own cluster was healthy again.

Give `Config.JWKSURL` and the endpoint is configuration rather than a discovery
result: nothing is fetched until there is a token to check, the keys are cached
afterwards, and an outage costs only the tokens whose signing key is not yet
known. Leave it empty and discovery still happens, which is what the local and
mock setups use.

`New` refuses an empty `IssuerURL` or `ClientID`: without a client ID there is no audience to check, and a token issued to any client of the realm would do. Since v0.23.0 it is built on `github.com/coreos/go-oidc/v3` and `go-jose/v4` (before: go-oidc v2 and go-jose v2, both frozen); the package's API did not change. go-oidc fetches the key set again for every token whose `kid` it does not know, so every forged token would be a request to the provider: `Config.MinRefetchInterval` (default 10 s) is the least time between two fetches, within which the last answer — keys or failure — is used again. A newly rotated key is therefore accepted at most that much later.

`NewWithRetry(ctx, cfg, log, retry.Policy)` is `New`, tried again while discovery fails (by default for 60 s, each failed attempt logged): without `JWKSURL` a pod that starts asks the provider at once, and since the NetworkPolicies a new pod is let through only a moment later, so the first attempt can fail although nothing is wrong. With `JWKSURL` it is one call to `New`, which makes no network call; a missing issuer or client ID is not tried again.

`Verify` also refuses a token that names nobody by the identity rules of `authn` (no address, an unverified one, or one that is not plain ASCII): `ErrNoIdentity`, wrapping the reason, answered 401 like any rejected token. It is checked here, where tokens enter, so a service that reads `claims.Email` itself gets only verified, plain addresses as well.

`Verify` separates two failures that look identical from the inside: a token
this service rejects, and a token it cannot judge because the provider is away
(`ErrKeysUnavailable`). Callers answer 401 for the first and 503 for the second
— a 401 tells the browser to drop its session and sign in again, which is
exactly what cannot be done while the provider is down. `KeysUnavailable` and
`LastKeyFetchError` are for a status endpoint, so the UI can say what is wrong
instead of showing a login that cannot work.

### `logging`

Builds the zap logger: coloured console at debug level in development, zap's
JSON production logger otherwise. `Writer` adapts it to `io.Writer` for
libraries that insist on writing to one, such as gin's default output.

No gin dependency in `logging` itself: `Writer` is an `io.Writer`, so it stands
in front of gin's output without importing gin. The gin *middleware* that shares
across services lives in `ginweb`, its own package — see there for why gin is
allowed into the module at all.

### `redact`

`Secret` and `ConnString` make a secret safe to put in a log line. Every service
logs its resolved configuration at startup, and that holds API keys, TSIG keys
and database passwords; each had grown its own masking helper and they had
drifted (one showed a prefix, one truncated a whole DSN to four bytes and lost
the host). `ConnString` redacts only the `password=` field of a key-value DSN,
so a broken connection is still diagnosable. No dependencies.

`ConnString` reads the key-value form the way libpq does: the key in any case, blanks allowed around `=`, and a quoted value (`password='pa ss word'`, with `\'` inside) masked as a whole rather than word by word. In the URL form the password in the user info and a `password` query parameter in any case (`?Password=…`) are masked. A go-sql-driver/mysql DSN (`user:secret@tcp(db:3306)/core`, no scheme, no `key=`) has its password masked too, split the way the driver splits it (at the last `@` before the last `/`), so a password holding `@`, `:` or `/` goes as a whole. A URL that does not parse comes out as `(unparsable DSN)`. An empty password reads as empty, as `Secret` has it.

### `retry`

`Do` calls a function again with a doubling pause until it succeeds, the context ends or a total time is up (by default 60 s, pauses from 250 ms up to 5 s); `Permanent` marks an error another attempt cannot fix, such as a wrong password, which then ends it at once. It exists for startup: since the NetworkPolicies a new pod is let through only a moment after it starts, so the first connection to Postgres or to an OIDC provider can fail although nothing is wrong. `OnRetry` is the hook for a log line. No dependencies.

Three fields for loops that are not about startup: `Attempts` caps the number of calls, the first included (0 = no limit), for a step that must run a fixed number of times however fast each call fails; `Jitter` spreads each pause by ± that fraction (0.1 = ±10 %) so pods that failed together do not retry in lockstep, and `OnRetry` is handed the pause as it will be waited; a negative `Total` sets no time limit, so only the context, `Attempts` or a `Permanent` error end it — a supervisor that reconnects for as long as the process runs.

### `httpx`

HTTP clients for calling other hosts, and one call of a JSON API. `NewClient(timeout)` is a client with a time limit for the whole request, answer included, on the default transport. A request that failed is not repeated: `WithRetry`, `RetryingClient` and the metric `httpx_retries_total` were removed in v0.25.0, since after the MTU fix of October 2026 they had not repeated a single request in a month on staging or production, and repeating a request whose connection broke before the answer can run it twice. A caller that must try again does it itself, where it knows whether the request may run twice.

`Do(ctx, client, Request, out)` sends a `Request` (method, URL, header, a body marshalled as JSON) and decodes a 2xx answer into `out`: `nil` reads and drops it, `*string` takes it as text, anything else is JSON; `MaxBody` caps what is read, and `EmptyOK` accepts an empty 2xx answer. It returns the status, 0 without an answer. An answer outside 2xx is a `*StatusError` with the status and the start of the body (`ErrBody`, 2 KiB by default); an error of the client comes back as it is, so the caller names its own service in the message. `BasicAuth(user, password)` is the value of an `Authorization` header for basic authentication.

It came from the AI service, whose clients to the cluster, the registry and the LLM gateway each had their own JSON call. No dependencies.

### `day`

A calendar day, the unit in which projects and budgets end. `Parse` reads `2006-01-02` and RFC 3339 timestamps (with or without fractional seconds, `Z` or an offset) and takes the day they fall on in Europe/Berlin: the portal's date picker reports a day as local midnight, so 31 December arrives as `2026-12-30T23:00:00.000Z`. `ParseUTCDate` is for values a writer stored as a UTC date at a time that is already the next day in Berlin, such as os-mgt's former term end `…T23:59:59Z`. `Normalize` gives the stored form `2006-01-02`. `Today`, `Of`, `Start` and `End` count in Europe/Berlin (the zone database is embedded), so something that ends on a day runs while `now.Before(d.End())`. `Date` compares by day and marshals as text, so it can sit in a JSON or YAML struct directly. Before this, end dates were compared as instants or strings in several places, and the same day written twice could look like an extension.

`d.Sub(e)` is the number of days from `e` to `d`. `AsUTC` is midnight UTC of a day, the form in which a day is held where a `time.Time` is wanted for it (a SQL `date` column, a map key), and `FromUTC` reads it back: a label for the day, not an instant of it (that is `Start`).

### `page`

How every list pages, modelled on openstack-management-api's node lists, which the self-service UI already pages through. `Parse(limit, offset)` and `FromQuery(url.Values)` read the bounds: empty is the default (`DefaultLimit` 100, offset 0), a limit above `MaxLimit` (500) is cut to it, a value that is no number, a limit of 0 or less and a negative offset are a 400 (`*apierr.Error`, code `invalid`) with a text in German and English. `Page[T]` is the answer, `{"items": [...], "total": n, "limit": l, "offset": o}`, items never null; `More()` says whether entries follow. `New(items, total, r)` is a page a store already cut, `Of(all, r)` cuts a list held in memory. `Input` is the paging of an MCP tool, to embed in its input struct: smaller pages (`MCPDefaultLimit` 50, `MCPMaxLimit` 200), since a page lands in a model's context, and bounds out of range are corrected rather than refused (`in.Request()`). Gin-free; `ginweb.PageRequest` is the gin helper.

A service that documents its API with swag cannot name `page.Page[T]` in an annotation (swag reads no generic type from another module without parsing every dependency); the AI service documents the answer as a local `Page{items=[]T}` and holds it equal to `page.Page` in a test.

### `calendar`

How usage is counted over days, the contract between the AI service, which books usage per day and enforces budgets, and the budget tree in openstack-management-api, which grants amounts per window. Both count in calendar days in Europe/Berlin (decided 11.11.2026; the AI service had booked UTC days, so "24h" reset at 01:00 or 02:00 local time).

- **Windows:** `Windows()` are 24h, 7d, 30d and total with their length in days (0 for total) and a label for people (`msg.Text`: heute / today, in 7 Tagen / in 7 days, insgesamt / in total); `Lookup(name)`, `Names()`, `NamesOf(windows)`. `Window.Start(now)` is the first day a window counts: today in Berlin and the days before it, so what is used today counts at once; total has none, the caller knows where its term starts. `Only(names...)` is a service's subset and panics at startup on a name that is no window, so a window cannot exist on one side only: the budget tree offers `Only(Window24h, Window7d, Window30d)`.
- **Periods:** `Rule.Parse(from, to, now)` reads a report's period (YYYY-MM-DD, both days included). The rule is one for every report: without `to` it is the last day of the default (yesterday, or today with `IncludeToday` for live numbers such as hourly GPU use); without `from` the period is `Days` long (default 30) and ends at `to`, whether `to` was given or not; longer than `MaxDays` or ending before it starts is a 400 (`*apierr.Error`, code `invalid`) with a text in German and English. `Rule.Default(now)` is the period when the caller names none. `Report(maxDays)` is the usual rule: the last 30 finished days. Before, the two services differed when only `to` was given (one kept the default `from` and refused a `to` before it, the other took the 30 days up to `to`) and in how they counted the longest span. `Period.Start()` and `End()` are its first instant and the first after it in Berlin, `Days()` its length. `ginweb.Period(c, rule, now)` is the gin helper.

### `ginweb`

The HTTP wiring every gin-based service wrote the same way: `EnableCORS` (the reflected-origin-safe policy plus the OPTIONS preflight catch-all), `DisableCaching`, and the read-only-token rule (`SetReadOnly`, `IsReadOnly`, `RejectWritesForReadOnlyTokens`).

Serving: `NewServer(addr, handler)` is an `http.Server` with timeouts (gin's `router.Run` sets none). `ServeUntil(stop, server, grace)` serves until the context is done and then shuts down gracefully, answering requests in flight for up to `grace`; `Serve(server)` does that on SIGTERM/SIGINT with `ShutdownGrace` (20 s). Together with a chart that sets a preStop pause (5 s), `terminationGracePeriodSeconds: 30` and a RollingUpdate with `maxUnavailable: 0`, a rollout of one replica has no gap: without it SIGTERM ended the process at once and the portal saw "connection refused" or a proxy's 502 (25.11.2026).

`EnableCORS` takes a `CORSOptions`: exact origins in `AllowedOrigins` (empty means no cross-origin access at all, which is right when the UI reaches the API same-origin), `DevMode` to additionally allow loopback origins for a local dev server, and `AllowMethods`/`AllowHeaders` that fall back to a common default when nil. It never reflects the request origin; an unlisted origin is refused. `RejectWritesForReadOnlyTokens` refuses anything but GET, HEAD and OPTIONS for a read-only token with a 403 (`read_only`), which is why it belongs on the REST route group and not in the auth middleware — an MCP call is always a POST, reads included. It fails closed: a write on which the auth middleware recorded no credential kind (`SetReadOnly` never ran, so the middleware is missing or mounted in the wrong order) is answered 500 (`internal`) rather than let through.

`RejectCrossOriginWrites` refuses a state-changing request a browser sent on behalf of a page from another origin, with 403: Go's `http.CrossOriginProtection` as gin middleware, judging `Sec-Fetch-Site` and, without it, `Origin` against `Host`; a request with neither header is no browser's and passes. `CrossOriginOptions.TrustedOrigins` takes the CORS allowlist, and `EnableCORS` mounts it with that list, so a group with CORS needs no second call. It exists because a cookie with `SameSite=Lax` is sent on a cross-origin POST from any host of the same site, and CORS only stops the page from reading the answer.

`LimitRequestBody(maxBytes)` caps a request body: a body announced larger by `Content-Length` is refused with 413 up front (`{"error": "Die Anfrage ist zu groß.", "code": "too_large"}`, "The request is too large." for `Accept-Language: en`), one that turns out larger fails the handler's read (400, as for any malformed body). Not mounted by default, since an upload route needs a larger limit than the rest. `APISecurityHeaders` sets what a JSON API's responses should carry: `nosniff`, no framing, no referrer and a `Content-Security-Policy` that lets a response opened as a document load nothing; for API groups only, as the policy would break an HTML page with inline styles.

`Health` serves the probes: `GET /healthz` answers 200 while the process serves and checks nothing, since a liveness probe that fails over a dependency restarts a pod a restart cannot fix; `GET /readyz` runs the checks added with `AddCheck` concurrently (3 s for all of them by default) and answers 503 with the names of the failing ones under `failed`. A check added with `AddDegraded` is listed under `degraded` but never makes it 503: an identity provider that is away does not stop API tokens, and taking every pod out of the Service at once would turn a partial outage into a full one. `Health.Timeout` changes the 3 s, `Ready(ctx)` runs the checks without HTTP, and `Mount(r)` registers both routes, before any authentication.

`PageRequest(c)` and `Period(c, rule, now)` read `?limit`/`?offset` and `?from`/`?to` (packages `page` and `calendar`) and answer a refusal with its 400; their second result is false then, and the handler returns.

`AbortError(c, *apierr.Error)` writes an `apierr` answer, its text in the request's language. `Language()` stores that language in the request's context (`msg.FromAcceptLanguage`, German by default; a language already in the context is kept) and adds `Vary: Accept-Language`; `Lang(c)` reads it, or the header where the middleware is not mounted. The refusals this package writes itself carry a text in German and English and a `code`: `cross_origin`, `too_large`, `read_only`, `internal`.

This is the one place the module takes gin, and the reasoning is `mcpserve`'s:
a consumer that imports no `ginweb` still does not link gin because of it, but
every consumer that *does* serve a gin router shares one implementation instead
of three that drift. The CORS policy earns the exception on its own — a
reflected-origin mistake is a credential leak, and a rule that has to be right
must not live in three files at once. What stays per service is the thin glue:
building the router, and the auth middleware that decides a token's read-only
flag and calls `SetReadOnly`.

### `token` and `tokengorm`

The API tokens people and services use in place of an interactive login.

Tokens stay **scoped to one service** rather than being one platform-wide
credential, and that is a security decision, not an oversight: a dyndns token
lives in the clear in a home router's configuration, and a credential that could
also delete OpenStack projects has no business being there. So each service
keeps its own tokens, in its own database, under its own prefix. What is shared
is the part that is easy to get wrong:

- The secret is never stored, only its SHA-256. A plain hash is enough because
  the secret is 128 bits from `crypto/rand` — there is nothing to brute-force.
- An expired token is rejected at **lookup**, not merely cleaned up on listing.
  Cleanup happens when its owner happens to open the page, which is far too rare
  to rely on.
- A token that never expires has to be asked for by name (`token.NeverExpires`,
  which is `-1`). A TTL of zero is an error, so a missing configuration value
  cannot quietly mint a permanent credential.
- Revoking requires the owner as well as the ID, so a guessed number cannot take
  away somebody else's credential.
- A request over a configured maximum lifetime is an error, not a quiet clamp: `TTLPolicy` (`Default`, `Max`, `AllowNever`) turns the hours a client asked for into a TTL, with 0 meaning the default and `token.RequestedNever` (also `-1`) asking for no expiry. The values are per deployment; the decision table is shared.

`token.Service` is created with `NewService(prefix, store)`, which panics on an empty prefix (`tokengorm.NewService` returns `token.ErrNoPrefix`): `Owns` would then claim every bearer, OIDC ID tokens included. The prefix (e.g. `dynz_token_`) is what `Owns` checks so an auth middleware can tell a service token from an OIDC bearer token — it routes, it does not validate. `Issue` takes `IssueOptions` (TTL, read-only, an optional description of at most `MaxDescriptionLen` characters, and an optional `CreatedBy` naming whoever issued the token on its subject's behalf — a record, never a permission: the token still acts as its subject) and returns the secret exactly once; `Lookup`, `List`, `Revoke` and `DeleteExpired` do the rest. `Lookup` also records `LastUsedAt`, at most once a minute, and ignores a failure to write it: a valid credential must not be refused over a bookkeeping column. `NewMemoryStore` is the in-memory `Store`, for a service running without a database and for tests.

A `Subject` is whatever the platform calls an identity — see `authn.Identity`.
Deliberately not "user": the reconciler that provisions course VMs will hold
tokens too, under a service identity, and nothing here should have to care.

`tokengorm` is separate so that `token` carries no database dependency — a
service running its storage in memory should not pull GORM in to get at the
credential logic. Its `Migrate` also performs the one column rename this package
inherited (`username` → `subject`), guarded and idempotent. That rename is why
the package exists rather than a bare model: `AutoMigrate` does not rename
columns, so on the old schema it would add an empty `subject` beside the
populated `username` and leave every token owned by nobody — no error, just
lookups that stop finding anything.

Use `tokengorm.NewService(prefix, db)` rather than `NewStore`: it runs `Migrate` first, so a service cannot start on an unmigrated table. `Migrate` also drops the indexes the rename left behind under their old names (on PostgreSQL and SQLite), so the table does not end up with duplicate indexes.

The tests use the cgo sqlite driver on purpose: it is the one dynamic-zones
runs, and column renaming is driver-specific enough that testing it anywhere
else would prove less than it appears to.

### `mcpserve`

Serving an MCP endpoint, minus the tools. Three things, all of which existed
twice before this package did:

- **`AddTool`** — the read-only rule for MCP. Every MCP call is a POST, reads
  included, so the HTTP method cannot stand in for "does this change
  something" the way it can for REST; the tool says what it does and the check
  runs against that. A mutating tool is left *out* for a read-only credential
  rather than offered and refused: a model picks from the tools it is shown, and
  one that always fails invites it to retry differently.
- **`Handler`** — MCP over HTTP, building a fresh server per request around the
  caller in that request's context, so a tool closes over the identity that
  called it. This is the one place the shared version is stricter than both
  originals: they took the caller with a discarded `ok`, and a request that
  somehow reached the handler unauthenticated was served with a zero-valued
  caller — no identity, `ReadOnly()` false. The most permissive caller there is,
  produced by the situation that should produce the least. Here it is a 401 (`{"error":"Anmeldung erforderlich.","code":"unauthenticated"}`, "Sign-in required." in English).
  It puts the request's language in the context the tools get (`msg.LangOf(ctx)`), and `AddTool` renders a tool's error that carries a text (`msg.Errorf`, `msg.Wrap`, `apierr.Error.MCPError`) in it; `ToolLang(ctx, req)` is that language for a tool registered otherwise.
  The handler is stateless: the MCP protocol from `2026-07-28` on is served only that way, and a server per request keeps no session anyway. Clients still on the session-based protocol are served too, without a session id; a GET for a notification stream gets 405, since no tool sends one. So does an OPTIONS request, before the handler looks for a caller: it is no MCP call, MCP clients are no browsers, and it must not build a server or reach the SDK.
- **`ConfirmEcho`** — the "type the name back" step in front of a destructive
  tool. It is not a defence against prompt injection, and the doc comment says
  so: injected text can quote a name as easily as invent one. It catches a model
  that resolved "the old one" to the wrong thing, and it puts the real name in
  front of the person approving the call. Its subject is a `msg.Text`, its refusal in German and English.

`Caller` is an interface with a single method, `ReadOnly() bool`. Who the caller
*is* never travels through this package — each service keeps its own caller type
with whatever identity it needs, and `WithCaller`/`CallerFrom` carry it through
the context, typed per caller type so one kind cannot be read as another.

No gin here in `mcpserve`: an MCP router is a few lines of glue that belong to
the service. The gin middleware that genuinely *did* repeat across services —
CORS, caching, the read-only rule — lives in `ginweb` instead, on the same terms
this package set: only a consumer that imports it links gin. The MCP SDK itself
does become a dependency of the module — a consumer that imports no `mcpserve`
still does not link it, but it does appear in `go.sum`.

### `mcpserve/mcptest`

The test helpers each service with an MCP endpoint had written for itself, and the two drift checks that keep the tools in step with the REST API. It depends on the MCP SDK and `testing` only, no gin: routes are passed as `"METHOD /path"` strings, whatever router produced them.

- `InMemory(t, server)` connects a client over an in-memory transport; `Dial(t, endpoint, bearer)` connects over streamable HTTP with `Authorization: Bearer <bearer>` on every request (none for an empty bearer), so a test goes through the service's real authentication; `DialLang(t, endpoint, bearer, lang)` adds `Accept-Language`, `DialHeader` any headers. All close the session when the test ends.
- `ToolNames` lists the offered tools, sorted; `Call` calls one and fails the test only when the call itself fails, so a tool's error comes back as a result with `IsError`; `Text` joins a result's text content.
- `CheckRoutes(t, routes, tools, decisions)` holds every route against a `Route` decision: the `Tools` that do what it does, or the reason it is `Omitted` — exactly one of the two. It fails on a route with no decision, a decision for a route that does not exist, a named tool that is not offered, and a tool no route stands behind.
- `CheckInputs(t, inputs)` holds each tool's input struct against the request type it feeds: every field of `Domain` is offered under its name, `Renamed`, or `Omitted` with a reason; stale `Renamed` or `Omitted` entries fail too. Fields are compared by JSON name; an untagged exported field counts under its name in snake_case (`GPUClass` is `gpu_class`), unexported fields do not count, and embedded structs are flattened, as `encoding/json` does.

Neither check forces a tool or a field. A new route or field matches nothing and turns the test red, and what it asks for is a decision written down next to the others.

### `loop`

The periodic work of a service: `Run(ctx, Schedule, fn, Options)` runs `fn` after `Schedule.First` (0 = right away), then on every tick of `Interval` and whenever one of the `Nudges` receives, until the context ends; start it in a goroutine. A pass that returns an error is logged as a warning and the loop goes on. A pass that panics is recovered, logged with its stack (`Options.Log`), handed to `Options.OnPanic` (for a metric) and the loop goes on at its next tick: before this, two of openstack-management-api's loops had no recovery at all, so one bad pass ended them for the rest of the process's life without a sound. `DrainBeforeFirst` empties the nudge channels before the first pass, which covers whatever was announced before it. A nil nudge never receives, a closed one is dropped. `Pass` is one pass with the same recovery, for a pass an endpoint triggers; a panic comes back as an error wrapping `ErrPanicked`. gin-free; it came from the AI service's `background` package and openstack-management-api's `tree.RunLoop`.

### `credential`

Who a request is from, by its `Authorization` header: `Resolve(ctx, header, tokens, verifier)` returns a `Principal` or one of four errors, and every service of the platform repeated exactly these steps. No bearer is `ErrMissing`; a bearer the service's token store `Owns` (its prefix) is looked up, and one that is unknown, expired or revoked is `ErrRejected` (wrapping `token.ErrNotFound`), while any other failure of the store comes back as an error of its own (the service's 500); every other bearer is verified as an OIDC ID token, where keys that cannot be fetched are `ErrKeysUnavailable` (503, not 401: a 401 sends the browser into a login that cannot work while the provider is away), any other failure `ErrRejected`, and no verifier at all `ErrNoVerifier`. A token with the service's prefix never reaches the provider. `Cause` is what a rejection was made from, for the log.

A `Principal` always has an identity: an API token whose subject `authn.CanonicalEmail` refuses (one issued under a username before identities had to be addresses) and claims without one (`CheckIdentity`) are `ErrRejected`. `Principal` has the verified `Claims` (for an API token only `Email`, holding its subject, so `Identity()` is the same string either way), the token's `Record` for an API token (`ViaAPIToken`), and `ReadOnly`. `Tokens` and `Verifier` are the interfaces `*token.Service` and `*oidcauth.Verifier` implement; nil, or a nil pointer, means none. What a refusal looks like — status, text, the service's caller type, a dev user, acting on behalf — stays with each service. It is security-critical, so the table test covers every branch with a real RSA-signed token against a served key set.

### `apierr`

How a service turns the errors of its operations into the answer of its API. `Error` is the answer: `Status`, a stable `Code` a client matches on, `Msg` for people (a `msg.Text`, German and English; `Error()` is the German one), and a cause for the log that never reaches the caller (`Cause`, `WithCause`). A `Classifier` is one service's table: `Rules` in order — `Is` (a sentinel with a fixed answer), `IsWithText` (a sentinel answered with the error's own text, `msg.TextOf`, for operations whose messages are written for the caller), `As` (an error type) — and a `Fallback` (nil = `Internal`, 500 "Interner Fehler." / "Internal error."; `apierr.Fallback(status, code)` answers with the error's own text). `Classify` answers an `*Error` anywhere in the chain as it is, then the first matching rule, then the fallback; `With` puts an area's rules in front of the service's. `Body(lang)` is `{"error": …, "code": …}` with the text in lang, which `ginweb.AbortError` writes in the request's language; `MCPError` is the same text for an MCP tool, without the cause, rendered in the caller's language by `mcpserve.AddTool`.

### `promtext`

The Prometheus text exposition format (0.0.4) by hand, for a service's `/metrics`: `Writer` (`Header`, `Sample`), `CounterVec` and `HistogramVec` kept in memory, and `Cache` for a part read from a database or a cluster, rendered again once it is older than its TTL (an error is not kept). Gauges computed per scrape, a few counters and a histogram need neither client_golang's registry nor its dependencies. It came from the AI service; openstack-management-api writes its reconciler's counts and the loop panics with it. No dependencies.

### `notify`

The client for the notification service (pdns-bwcloud/notifications): its contract `POST /v1/events` with a bearer token (`Event`, `Recipient` as a person or a role-provider group, `Object` with a link into the portal, the classes `action`, `disruption`, `info`, `Resolve` to close an open event by its key, the optional `Escalate` with `AfterHours` and `Recipients` to notify further people once when an `action` or `disruption` is still open that many hours after it was received; left out of the JSON when nil) and the transport. `New(ctx, source, url, token, log)` returns a `Notifier`: `Notify(Event)` queues and never blocks or fails, so sending never holds up the request that caused an event; a sender in the background posts, tries again after an error or an answer outside 2xx (not after a 4xx other than 408 and 429) with a growing pause, and drops with a warning when 512 events wait. Without a URL it is `Nop`, and `Enabled()` says so: a service may act on the assumption that people were told only when it is true. `source` names the service in every event that does not name one itself. A contract between services, so it qualifies; which events a service sends, to whom and with what data stays in the service.

## Development

```
make check   # go vet + go test (default target)
make test    # go test ./...
make vet     # go vet ./...
make tidy    # go mod tidy
```
