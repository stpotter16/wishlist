Bootstrapped from [mtlynch's source](https://codeberg.org/mtlynch/go-app-starter/src/branch/master/AGENTS.md)

# Project overview

Wishlist is a web app for an annual adopt-a-family gift drive.

## Must do before launch

The current Fly deployment is a stakeholder test drive. It runs without Litestream, so the database resets on every deploy. These items must ship before the app goes to production:

1. **Set up the custom domain and Resend.** Point a subdomain at the app (`fly certs add <hostname>`, plus the DNS record Fly gives), and add the hostname to the Turnstile widget. Verify the sending domain in Resend with its SPF and DKIM records, and create an API key with "Sending access" restricted to that domain. Then set the `WISHLIST_RESEND_API_KEY`, `WISHLIST_EMAIL_FROM`, `WISHLIST_EMAIL_REPLY_TO`, and `WISHLIST_BASE_URL` secrets. The server refuses to start without them, so this has to happen before the next deploy.
2. **Turn Litestream back on.** Create a bucket and set the `LITESTREAM_BUCKET`, `LITESTREAM_ENDPOINT`, `LITESTREAM_ACCESS_KEY_ID`, and `LITESTREAM_SECRET_ACCESS_KEY` secrets, so production data survives deploys and machine restarts. Without them, `docker-entrypoint` starts the app without replication.
3. **Open the drive on launch day.** Do this after Litestream is on, since setting a secret restarts the machine. Run `fly secrets set WISHLIST_DRIVE_OPEN=true`. Until then, the public pages show only "The gift drive opens soon". See [Opening the drive](#opening-the-drive).

## Nice to have

- **Bust the stylesheet cache on deploy.** `serveStaticFiles` (`internal/handlers/static.go`) sends `Cache-Control: max-age=3600`, and `base.html` links `/static/css/style.css` at a fixed URL. After a deploy, browsers can pair new templates with the old CSS for up to an hour, so new Tailwind classes appear to do nothing. Append a version to the link, such as `?v=<server start time>`, reusing the timestamp that `serveStaticFiles` already uses for its ETag.

## Roles

- Admins run the drive.
  - Admins log in with a username and password, seeded from the CLI. There is no signup flow, and passwords change only from the CLI (`admin set-password`).
  - All admins have the same permissions.
- Givers adopt a household and buy gifts for its members.
  - Givers have no accounts.
- Recipients are the members of each household. They never use the app.

## Domain

- Admins collect wishlists from recipients offline and enter them into the app.
- A household groups the recipients who live together. It is one of two kinds, stored in `household.kind`:
  - A family (`family`): a mom and her children.
  - A single woman (`single`): one woman living on her own.
  - Admins pick the kind on the household form. The server rejects a family without a child and a single woman's household with more than one member, so a forgotten child can't turn a family into a single woman.
  - The app shows a household by a label such as "Blackbird Place Resident/Family 12", plus its kind ("Family" or "Single woman"). The public listing and the giver's claim page are the exceptions: they title the household by the head of the household's name and omit the kind. Stakeholders asked for this on 2026-10-27.
  - The public listing is a single column on phones and a three-column grid from Tailwind's `lg` breakpoint (1024px) up. Stakeholders asked for this on 2026-10-27.
  - The public listing shows the organizers' tips for givers (`giverTips`, the same list the claim email shows) under its heading. Stakeholders asked for this on 2026-11-12.
  - The public listing, the admin listing, and the giver report order households alphabetically by the head of the household's first name, then last initial, ignoring case. The admin pages put households with no members last. Stakeholders asked for this on 2026-11-12.
  - The UI never says "household". It says "Blackbird Place Resident/Family" (plural "Blackbird Place Residents/Families"). Code, routes, and the database keep "household".
- Each household member has their own wishlist.
  - The first member is the head of the household: the mom or the single woman. Every other member is a child.
  - The server builds every member label in `parse.ParseHouseholdPost`; the household form has no label field.
    - The head is labeled "Mom" in a family and "Woman" in a single woman's household. She has no age or gender, since moms rarely want to share their age and the label already implies gender. The form gives her no remove button.
    - A child's age is required, and the label is "Child, <age>", or "Infant" at age 0. Pages show gender under the label but not age, which the label already includes.
  - Admins transcribe each member's paper intake sheet. The sheet has free-text "Need" and "Wish" sections, plus clothing sizes (shirt, pant, shoe), preferred brands or colors, preferred toiletry scents, an unscented-products checkbox for sensitive skin, preferred gift cards, and additional info (sports teams, fandoms, hobbies).
  - Each line of the "Need" and "Wish" sections becomes its own wishlist item, tagged `need` or `wish`.
- Keep recipient data minimal. Store only these names, and nothing else that identifies a recipient (no full last names, addresses, or phone numbers):
  - The head of the household's first name and last initial, shown as "Maria G.". The server accepts exactly one letter for the initial.
  - Each child's first name only.
  - Names appear on the household's detail pages: the public household page, the giver's claim page, and the admin page. The public listing also shows the head of the household's name as each card's title. The giver's emails name every member too. Otherwise, listings show only member labels.
  - The public household page needs no login, so anyone with the URL can see these names before claiming. See [Claim gating](#claim-gating).

## Claims

- A giver claims an entire household, not individual items or members.
- Claims are one-to-one: each household has at most one giver, and each giver claims one household.
- Claiming a household requires the giver's name, email, and phone.
  - Only admins can read giver contact details, on the admin household page and the giver report (`GET /admin/report`).
- Claimed households disappear from the public household listing.
- Only admins can release a claim. Givers cannot unclaim a household.
- Browsing and claiming unclaimed households requires no login or access code. See [Claim gating](#claim-gating).
- Givers return to their claimed household through a private link that carries a random token.
  - Givers get the link on screen after claiming, and by email only when an admin issues a new one. See [Emailing giver links](#emailing-giver-links).
  - The database stores only the SHA-256 hash of each token (`internal/auth/token.go`).
  - Never log a token. The request logger redacts paths under `/claims/`.
  - Pages under `/claims/` send `Cache-Control: no-store` and `Referrer-Policy: no-referrer`.

### Email aliases get around the one-household rule

Found with the user on 2026-12-05. Not fixed, on purpose.

- `claim.giver_email` is `UNIQUE COLLATE nocase`, and `CreateClaim` checks for an existing claim with the same email. Both compare the whole address, ignoring case only.
- `parse.ParseClaimPost` trims the email and checks it with `mail.ParseAddress`, but doesn't normalize it. So `jane+2@gmail.com` and `j.ane@gmail.com` count as different givers from `jane@gmail.com`, even though Gmail delivers all three to the same inbox. Outlook, iCloud, and Fastmail also deliver plus addresses.
- So a giver can already claim several households by typing a different alias for each one. Every claim gets its own token, private link, and email.
- To close the hole, normalize the email before the uniqueness check: lowercase it, strip `+suffix` from the local part, and for Gmail also remove dots. Store the normalized form in a separate column so the giver still gets email at the address they typed.

### Multiple claims per email (not implemented)

Explored with the user on 2026-12-05. The one-household-per-giver rule stays for now.

- Option 1: drop the rule.
  - Remove `UNIQUE` from `claim.giver_email`, keep `COLLATE nocase`, and optionally add a non-unique index on it.
  - SQLite can't drop a constraint in place, so a mid-season change needs a migration that rebuilds `claim`: create `claim_new`, copy the rows, drop `claim`, and rename. Nothing references `claim`, so the rebuild is safe with `foreign_keys` on. Between seasons, the database is wiped anyway (see [Lifecycle](#lifecycle)), so the change can go straight into `001_initial.sql` instead.
  - Delete the email check in `CreateClaim`, `store.ErrEmailAlreadyClaimed`, its case in `householdClaimPost`, and the test cases that expect it.
  - Each claim still gets its own token and link. One link per giver would need a separate `giver` table.
- Option 2: cap claims per email. Keep the schema change from option 1, and replace the existence check with `SELECT COUNT(*) FROM claim WHERE giver_email = ?` against a limit.
- Option 3: an admin-only bypass that stores an app-generated alias such as `jane+2@gmail.com` and strips it before sending email. It's only worth doing while the public rule matters. Even then, the alias hole above lets givers get around the rule themselves.
  - Strip only aliases the app wrote, not every `+suffix`, since some givers' real addresses contain a `+`.
  - Every place that sends to or shows the email has to handle the alias.

## Emailing giver links

Decided with the user from 2026-10-22 to 2026-10-27.

- The app sends email through Resend's HTTP API (`internal/resend`), with no new Go dependency.
- On claim, the giver gets an email with the organizers' tips and a copy of the wishlist, but not the link, which shows on screen. The link was dropped from the claim email on 2026-11-04 after feedback from givers.
  - Gated options were rejected as the kind of barrier the [claim gating decision](#claim-gating) avoids: showing the link only in the email, or holding the claim until the giver confirms by email.
- Admins' "Issue new link" emails the new link to the giver and also shows it to the admin, in case the giver's email bounces. The response's `emailSent` tells the page which message to show.
- If sending fails, the claim stands and the failure is logged. Rolling back would cost a giver their household over an email problem, and an admin can re-send with "Issue new link".
- The email has an HTML body and a plain-text body, and Resend sends both. Both render from one `claimEmail` struct (`newClaimEmail` in `internal/handlers/emails.go`), so they show the same content.
  - The HTML is a Go `html/template` in `templates/emails/claim.html`, kept in the repo rather than in Resend's template feature. Resend templates only substitute strings and numbers, with no loops, so the wishlist would still have to be built in Go. They would also need a Full access API key to sync.
  - Many email clients strip `<style>` tags or don't support `oklch()`. Style the email inline, with the hex versions of `input.css`'s light-theme tokens, and use tables for layout. The email has no dark variant.
  - The email names the household by the head of the household's name (in the subject too), and has the organizers' tips for givers (`giverTips`) and the household's wishlist: each member's needs, wishes, sizes, and preferences. The claim email also opens with a highlighted reminder to pick up the red gift giver packet from the outreach table. Only the "Issue new link" email has the private link, as a button and a pastable URL.
  - The tips include the drop-off deadline, which is hardcoded. Update it each season.
  - Members appear by name and label, such as "Ana (Child, 7, Girl)". An email can be forwarded or kept for years, so this spreads recipient names further than the pages do. Stakeholders accepted that risk on 2026-10-27.
  - The wishlist in the email is a snapshot. Admin edits don't reach it, so the private link has the current list.
- The from and reply-to addresses are config, not code, since Resend takes both on each send.
  - The from address must be on a domain verified in Resend. The mailbox itself doesn't need to exist, so `noreply@` works.
  - The reply-to can be any address the organizers read, on any domain. Resend doesn't verify it.
- Links in emails use `WISHLIST_BASE_URL`. Never build them from the request's `Host` header, which the client controls.
  - Serve the app from a subdomain of the sending domain, and use that as the base URL. Links to `fly.dev` in an email from the drive's domain look like phishing to givers and spam filters, and the drive's own domain survives a move off Fly.
  - The custom domain must also be on the Turnstile widget, or claims fail there. Fly's proxy forwards `Host` unchanged, which the CSRF fallback under [Browser support](#browser-support) needs.
  - `app-wishlist.fly.dev` keeps working alongside the custom domain. Admin sessions are per hostname, so admins log in separately on each.
- Handlers depend on the `Mailer` interface, and tests pass a fake, so tests never send email.
- Never log the email body or the link, since both carry the token. Mailer errors must not include the body. A dev mailer that prints emails to stdout would break this rule.
- The database stores only token hashes, so a re-send must issue a new token, which invalidates the old link.

## Claim gating

Stakeholders decided on 2026-10-25 to keep claiming open, because codes, approvals, and similar barriers would be too hard for givers to navigate.

- Admins guard against bogus claims after the fact. The admin listing shows each claimed household's giver name and email, since bots' fake emails are easy to spot, the admin household page shows the giver's contact details, and admins release any claim from a giver they don't recognize.
- Claims require a Cloudflare Turnstile check in Managed mode, which the user chose on 2026-10-25 because it stops bots that post straight to the claim endpoint. Most givers never see a challenge, so it stays within the no-barriers decision above.
  - The claim form renders the widget, and the page script sends its token as `turnstileToken`. The server checks it with Cloudflare's siteverify API (`internal/turnstile`) before creating the claim.
  - Tokens are single-use, so the form resets the widget after any failed claim.
  - The widget is set up in the Cloudflare dashboard in Managed mode. Its hostnames must include every hostname that serves the app, `app-wishlist.fly.dev` and the custom domain, or the widget fails there.
  - Verification fails closed. If Cloudflare is unreachable or rejects the secret key, the claim gets `503` rather than skipping the check.
  - Handlers depend on the `HumanVerifier` interface, and tests pass a fake, so tests never call Cloudflare.
  - A honeypot field was considered and rejected. The form already submits through JavaScript, which stops the non-JS bots a honeypot catches, and bots that post JSON directly skip hidden fields.
- `POST /households/{id}/claim` is rate-limited to 10 attempts per client IP per hour (`middleware.NewRateLimitMiddleware`).
  - Every attempt counts, including ones that fail, so bots can't probe for free.
  - The limit leaves room for several givers claiming from one shared network, such as a church's Wi-Fi.
  - The client IP comes from Fly's `Fly-Client-IP` header, not `RemoteAddr`, which is Fly's proxy. Requests without the header, such as local development, use `RemoteAddr`.
  - Counts live in memory and reset on restart. That works only because the app runs on exactly one machine (`--ha=false`).
  - Rejected attempts get `429 Too Many Requests` with a `Retry-After` header.
- Do not add access codes, other CAPTCHAs, or approval steps without the user's explicit decision.

## Lifecycle

- The drive runs once a year. Each season starts by wiping the database, so the schema has no concept of seasons or campaigns.

## Opening the drive

Decided with the user on 2026-11-04. Admins enter households about a week before the drive opens, so the public pages stay hidden until then.

- `WISHLIST_DRIVE_OPEN` opens the drive. It is closed unless the variable is `true`, so forgetting to set it can't open the drive early. Any value other than `true`, `false`, or empty stops the server from starting, so a typo can't silently keep the drive closed.
- While the drive is closed, `middleware.NewDriveOpenMiddleware` gates `GET /`, `GET /households/{id}`, and `POST /households/{id}/claim`:
  - Givers see a "The gift drive opens soon" page in place of the listing and household pages, so no recipient names show. Claims get `403`.
  - Logged-in admins see the real pages and can claim, so they can check the public pages before launch.
  - Admin routes and `/claims/{token}` are not gated.
- Relying on an unpublicized URL wouldn't hide the pages. TLS certificates are published in public logs, which crawlers watch for new hostnames.
- It is an environment variable rather than an admin setting, because only the developer flips it. Setting a Fly secret restarts the machine, which is safe only once Litestream is on.
- Set it back to `false` to close the drive at the end of the season.
- Tracking gift drop-off or delivery is out of scope for now.

## Routes

- `GET` routes render HTML pages. Mutations are JSON endpoints that page scripts call with `fetch`, following the login page's pattern.
- `http.CrossOriginProtection` in `NewServer` guards against CSRF by rejecting cross-origin `POST`, `PUT`, and `DELETE` requests from browsers. There are no CSRF tokens. See [Browser support](#browser-support) for what this assumes.
  - Never change state in a `GET` handler, since the protection skips safe methods.
- Public routes (givers, no login). The first three are hidden until the [drive opens](#opening-the-drive):
  - `GET /`: unclaimed households, each shown by the head of the household's name (such as "Maria G.") and member labels.
  - `GET /households/{id}`: a household's members, sizes, preferences, needs, and wishes. Returns 404 once the household is claimed.
  - `POST /households/{id}/claim`: takes the giver's name, email, phone, and Turnstile token; responds with the giver's private link and [emails](#emailing-giver-links) the giver the tips and wishlist. Returns 403 if the [Turnstile check](#claim-gating) fails, 503 if Cloudflare can't be reached, 409 if the household is already claimed or the email has already claimed a household, and 429 past the [rate limit](#claim-gating).
  - `GET /claims/{token}`: the giver's private view of their household.
- Admin routes (session required):
  - `GET /login`, `POST /login`, `POST /logout`.
  - `GET /admin`: every household with its claim status and, if claimed, the giver's name and email.
  - `GET /admin/report`: a print-friendly table of every household, titled by the head of the household's name as on the dashboard cards, with its giver's name, email, and phone, or "Unclaimed". Users asked for it on 2026-11-04. Printing always uses the light theme (`input.css` applies the dark tokens on `screen` only), and `print:hidden` drops the app's bottom nav and the page's buttons.
  - `GET /admin/households/new`: one form for transcribing a household's intake sheets, with a section per member.
  - `POST /admin/households`: creates a household with all its members and wishlist items in one transaction. Responds with the new household's ID.
  - `GET /admin/households/{id}`: shows a household's members, its claim status, and the giver's contact details if claimed. It hosts the edit link and the release, new-link, and delete actions.
  - `GET /admin/households/{id}/edit`: the new-household form, prefilled with the household's members and wishlists.
  - `PUT /admin/households/{id}`: replaces a household's kind, members, and wishlist items in one transaction, with the same body as `POST /admin/households`. Members and items get new IDs. A claim on the household is kept.
  - `DELETE /admin/households/{id}`: deletes an unclaimed household. Returns 409 while the household is claimed, so admins must release the claim first.
  - `DELETE /admin/households/{id}/claim`: releases a claim.
  - `POST /admin/households/{id}/claim/token`: replaces the giver's link token, emails the new link to the giver, and returns the link with `emailSent`, so admins can send it themselves if the email failed.

## Stack

- Go `net/http` server, Go `html/template` views styled with Tailwind, SQLite (with Litestream replication in production), deployed to Fly.io.

## Layout

- `cmd/server/main.go`: entrypoint; reads configuration from environment variables.
- `cmd/admin/main.go`: CLI that seeds admin accounts and resets their passwords (see [Seeding admins](#seeding-admins)).
- `internal/handlers/`: routes (`routes.go`), HTTP handlers, middleware, sessions, templates, and embedded static files.
- `internal/store/`: the `Store` interface and its SQLite implementation.
  - Migrations live in `internal/store/sqlite/migrations/` as numbered `.sql` files.
- `internal/types/`: domain types shared across packages.
- `internal/demo/`: demo households for stakeholder testing (see [Seeding demo data](#seeding-demo-data)).
- `style/input.css`: Tailwind source and design tokens.
- `dev-scripts/`: build, lint, run, and deploy scripts that the Makefile wraps.

# Development commands

- Run every command inside the Nix dev shell (`make shell`), which provides Go, Node, SQLite, Litestream, shellcheck, sqlfluff, and flyctl.
- Prefer the Makefile targets below over invoking tools directly.

## Configuration

- The server requires these environment variables:
  - `WISHLIST_DB_PATH`: directory that holds `wishlist.sqlite`.
  - `WISHLIST_SESSION_ENV_KEY`: session signing key. Generate one with `make secrets/hmac`.
  - `WISHLIST_BASE_URL`: the absolute URL the app is served from, such as `https://wishlist.example.org`, used for links in emails. Use the custom domain, not `fly.dev`. See [Emailing giver links](#emailing-giver-links).
  - `WISHLIST_RESEND_API_KEY`: Resend's API key. Give it "Sending access" restricted to the verified domain, not "Full access", since the app only calls the send-email endpoint. A leaked sending key can't change domains, keys, or other account settings. Locally, a dummy key works: sends fail and get logged, and claims still go through.
  - `WISHLIST_EMAIL_FROM`: the sender on giver emails, such as `Wishlist <noreply@example.org>`. It must be on a domain verified in Resend, or Resend rejects the send. The mailbox doesn't need to exist.
  - `WISHLIST_EMAIL_REPLY_TO`: where givers' replies go. It can be any address the organizers read, on any domain, since Resend doesn't verify it.
  - `WISHLIST_TURNSTILE_SITE_KEY` and `WISHLIST_TURNSTILE_SECRET_KEY`: the Cloudflare Turnstile widget's keys. `.env.example` uses Cloudflare's test keys, which always pass, so local development needs no Cloudflare account.
  - `WISHLIST_DRIVE_OPEN` (optional): `true` opens the public pages to givers. Unset or `false` keeps them closed. See [Opening the drive](#opening-the-drive).
  - `PORT` (optional): listen port, defaults to `8080`.
- Copy `.env.example` to `.env`, fill it in, and `source .env` before running the server.
- Production also reads `LITESTREAM_BUCKET`, `LITESTREAM_ENDPOINT`, `LITESTREAM_ACCESS_KEY_ID`, and `LITESTREAM_SECRET_ACCESS_KEY`. When `LITESTREAM_BUCKET` is unset, `docker-entrypoint` starts the app without replication.

## Make targets

- `make server/live`: the main dev loop. Runs `modd`, which rebuilds and restarts the server on Go/template changes and recompiles Tailwind CSS on template or `input.css` changes.
- `make server/build`: build the dev binary to `./tmp/server`.
- `make server/run`: build, then run `./tmp/server`.
- `make css`: compile Tailwind CSS (see [Tailwind CSS](#tailwind-css)).
- `make test/go`: run Go unit tests.
- `make lint/go`: run `gofmt -s -w`. This rewrites files in place rather than only reporting problems.
- `make lint/shell`: run shellcheck on every bash script tracked by git.
- `make lint/sql`: run sqlfluff with the SQLite dialect.
- `make lint/frontend`: run `prettier --check` over the repo, including Go HTML templates.
- `make secrets/hmac` / `make secrets/gcm`: generate random keys.
- `make admin/build`: build the admin CLI to `./tmp/admin`.
- `make db/restore-prod`: restore the production database from its Litestream replica into `${WISHLIST_DB_PATH}/wishlist.sqlite`, to test the backups and run the app locally against prod data. See [Restoring production locally](#restoring-production-locally).
- `make server/deploy`: run `fly deploy --ha=false`. Do not deploy unless the user explicitly asks.
  - `make server/deploy SEED=demo` also runs `seed-demo` on the deployed machine. Leave `SEED` unset for a blank slate.
  - `--ha=false` keeps the app on exactly one machine. Each Fly machine has its own SQLite file, so a second machine would split households, claims, and sessions between two databases. Never remove it, with or without Litestream.

## Restoring production locally

- `make db/restore-prod` runs `dev-scripts/restore-prod-db.sh`. It needs `WISHLIST_DB_PATH` plus the four `LITESTREAM_*` variables production uses, and reads the repo's `litestream.yml`, so it also tests the config production replicates with.
- It lists the replica's generations, restores into a scratch file, runs `PRAGMA integrity_check`, and only then swaps the file in. A local database already there moves aside to `wishlist.sqlite.bak-<time>`, never overwritten.
- `TIMESTAMP=2026-12-05T18:00:00Z make db/restore-prod` restores the database as it was at that time.
- The restored database holds real givers' names and emails. Keep it on your machine, and point `WISHLIST_RESEND_API_KEY` at a dummy key while running against it, so no claim email reaches a real giver.
- Restored sessions were signed with production's `WISHLIST_SESSION_ENV_KEY`, so they don't work locally. Log in with `admin set-password` on the local copy if you need an admin.

## Seeding admins

- `admin create <username>` prompts for the password twice without echoing it, and needs `WISHLIST_DB_PATH`. It runs migrations, so it works on a fresh database.
  - When stdin is not a terminal, it reads the password from the first line of stdin instead, for scripted use.
  - Locally: `make admin/build`, then `./tmp/admin create <username>`.
  - In production, the Docker image ships the CLI as `/app/wishlist-admin`. Run `fly ssh console`, then `/app/wishlist-admin create <username>`.
- `admin set-password <username>` replaces an existing admin's password, prompting the same way as `create`. It also deletes that admin's sessions, so the change logs them out on every device.
  - Sessions have no admin column. `SetAdminPassword` matches the `userid` field in each session's JSON value, so changing the session format in `internal/handlers/sessions/serialize.go` means updating that query too.
  - In production: `fly ssh console`, then `/app/wishlist-admin set-password <username>`.

## Seeding demo data

- `admin seed-demo` fills an empty database with 12 made-up households (8 families and 4 single women, 3 of them claimed), so stakeholders can see the app with a full drive's worth of data. It needs `WISHLIST_DB_PATH`.
  - Locally: `make admin/build`, then `./tmp/admin seed-demo`.
  - On Fly: `fly ssh console --command '/app/wishlist-admin seed-demo'`, or deploy with `make server/deploy SEED=demo`.
- It refuses to run if the database has any households, so demo data never mixes with real data. Once Litestream is on, a deploy no longer wipes the database, so seeding works only on a fresh database.
- It creates no admin accounts. Seed admins with `admin create`.
- The households live in `internal/demo/households.json`, in the same JSON shape the admin form posts. `parse.ParseHouseholdForm` validates them and builds their labels, so they follow the same rules as admin-entered households.
  - Every recipient name starts with "Demo", so no one mistakes a demo household for a real one.
- Demo claims go straight to the store, so no giver is emailed and no private link is printed or kept. Demo givers use `example.com` addresses.
  - To see the giver flow, claim an unclaimed demo household through the public pages. That claim does send an email to the address entered.

# Frontend

## Templates

- Views are Go `html/template` files in `internal/handlers/templates/`.
  - `layouts/base.html` renders the document shell and defines the `title` and `script-tags` blocks.
  - `layouts/app.html` renders the authenticated app chrome (main column and bottom nav) and defines the `page-content` block.
  - `pages/*.html` fill in those blocks.
  - `emails/*.html` are standalone email bodies with inline styles, not pages. See [Emailing giver links](#emailing-giver-links).
- Prettier with `prettier-plugin-go-template` formats templates. Run `npx prettier --write <file>` after editing them.

## Tailwind CSS

- Tailwind v4 compiles `style/input.css` into `internal/handlers/static/css/style.css`.
- `style.css` is generated but committed, and the Go binary embeds it via `go:embed`. Neither the Dockerfile nor the build scripts run Tailwind.
  - After changing templates or `input.css`, regenerate the CSS and commit it with the change, or production serves stale styles.
  - `make server/live` regenerates it automatically. To regenerate manually, run `make css`.
- Never hand-edit `style.css`.

## Design tokens

- `input.css` drops Tailwind's default palette (`--color-*: initial`). Only the semantic tokens defined in `@theme` exist: `page`, `surface`, `border`, `fg`, `muted`, `subtle`, `accent`, `accent-hover`, `on-accent`, `festive`, `danger`, `danger-surface`.
  - Use them as normal utilities (`bg-page`, `text-muted`, `border-border`).
  - Raw palette classes like `bg-gray-100` silently produce no styles.
- The palette is Christmas-themed: evergreen `accent` for interactive elements, cranberry `festive` for decoration.
  - Use `festive` only for non-interactive highlights such as page titles, the claimed badge, and the top stripe. Interactive red would read as a destructive `danger` action.
  - Check WCAG AA contrast (4.5:1) in both themes when changing token values.
- Dark mode redefines the same tokens under `prefers-color-scheme: dark`. Do not add `dark:` variants for color.
- When a new color role is needed, add a token in both the light and dark blocks rather than reaching for a raw color.

## JavaScript

- The Content Security Policy only allows scripts that carry the per-request nonce. Every `<script>` tag needs `nonce="{{ .CspNonce }}"`.
  - The only outside origin it allows is `https://challenges.cloudflare.com`, for Turnstile.
- Do not use `alert()` or `confirm()`.
- Do not embed Go template conditionals inside JavaScript. Instead, render a data attribute or hidden input in HTML and read it from JS.

## Browser support

- The app assumes a modern evergreen browser for both admins and givers. Page scripts are ES modules (`<script type="module">`) that use `fetch`, so older browsers cannot submit any form.
- CSRF protection depends on browser-sent headers:
  - `http.CrossOriginProtection` reads `Sec-Fetch-Site`, which browsers have sent since roughly Chrome 76, Firefox 90, and Safari 16.4.
  - Without `Sec-Fetch-Site`, it compares the `Origin` header to `Host`.
  - A browser that sends neither header gets no CSRF protection. The middleware lets the request through rather than rejecting it.
- Admin sessions also rely on the `SameSite=Lax` session cookie, which keeps browsers from attaching the cookie to cross-site `POST` requests.
- Givers have no session, so a forged claim request does no more harm than an attacker submitting the claim form directly.
- The `Origin` fallback requires the reverse proxy to forward the browser's `Host` header unchanged. Fly's proxy does. Recheck this if the deployment adds a proxy or custom domain that rewrites `Host`.

# Go

## Defining symbols

- Define variables and structs as close as possible to when they're first used.
  - Exception: Declare all package-level variables and structs at the top of the file above imports.

## Interfaces

- Define interfaces in the client package that consumes them, not in the package that implements them.
  - This follows the Go convention that clients should define interfaces based on what they need.
  - Implementing packages should return concrete types.

## Go modules

- Do not vendor Go modules locally (`go mod vendor`).
- Use Nix `vendorHash` in `flake.nix` for reproducible builds instead.
- When dependencies change, update `vendorHash` by running `nix build` with a fake hash and using the correct hash from the error message.

## Go testing

- When writing new test cases, avoid having `t.Run` have special-case behavior for particular inputs.
  - Instead, use general purpose logic that doesn't assume particular inputs
- Design test table fields to describe the scenario at a high level so the reader can understand the behavior from the table alone.
- Never use `time.Now` in tests. Use a hardcoded fixed time
- Inject `time.Now` as a `func() time.Time` dependency so production code is testable.
  - If a type already injects a clock for one purpose, use that same clock for all time-dependent logic in that type.
- Go tests should be in a separate `_tests` package so they don't test non-exported interfaces
- Test HTTP handlers by sending requests to the relevant routes.
  - Minimize test coupling by avoiding tests that call HTTP handler functions directly
- Use `t.Fatalf` for assertions where the test cannot continue if the assertion fails.
  - Typically, we fail with `t.Fatalf` if a function returned an error when we expected a nil error.
  - If we're just testing that the ouput of a function is what we expect, that's a `t.Errorf` not a `t.Fatalf`.
- Do not write tests that scrape information from `log.Print*` calls.

### if got, want

Use the `if got, want` pattern when writing or editing unit tests. See this snippet as an example:

```go
func TestParseTwitterHandle(t *testing.T) {
  for _, tt := range []struct {
    explanation    string
    input          string
    handleExpected social.TwitterHandle
    errExpected    error
  }{
    {
      "regular handle on its own is valid",
      "jerry",
      social.TwitterHandle("jerry"),
      nil,
    },
    {
      "regular handle in URL is valid",
      "https://twitter.com/jerry",
      social.TwitterHandle("jerry"),
      nil,
    },
    {
      "handle with exactly 15 characters is valid",
      "https://twitter.com/" + strings.Repeat("A", 15),
      social.TwitterHandle(strings.Repeat("A", 15)),
      nil,
    },
    {
      "handle with more than 15 characters is invalid",
      "https://twitter.com/" + strings.Repeat("A", 16),
      social.TwitterHandle(""),
      social.ErrInvalidTwitterHandle,
    },
  } {
    t.Run(fmt.Sprintf("%s [%s]", tt.explanation, tt.input), func(t *testing.T) {
      handle, err := social.ParseTwitterHandle(tt.input)
      if got, want := err, tt.errExpected; got != want {
        t.Fatalf("err=%v, want=%v", got, want)
      }
      if got, want := handle, tt.handleExpected; got != want {
        t.Errorf("handle=%v, want=%v", got, want)
      }
    })
  }
}
```

### Table-driven tests

- The ordering of fields in `TestParseTwitterHandle` is intentional. It goes:
  - Human-facing explanation of what the test is asserting
  - Input(s) to the function under test
  - Output(s) to the function under test

# Callsite legibility

Function calls should be legible from the callsite:

Here's an illegible function call

```go
foo(3, 'foo', 9.2)
```

The call is illegible because it's impossible to infer from the callsite what the parameters mean.

Here are more legible callsites:

```go
angle := 3
rocketName := 'foo'
power := 9.2
foo(angle, rocketName, power)
```

Or change the callee to accept a struct:

```go
	foo(LaunchParams{
		Angle:      3,
		RocketName: "foo",
		Power:      9.2,
	})
```

Dave Cheney's functional options pattern is also a more legible alternative:

```go
func (s Store) ReadReviews(opts ...store.ReadReviewsOption) { ... }

...

s.ReadReviews(
    store.FilterByUsername(user),
    store.FilterByMovieID(id),
)
```

# API design

## Simplicity

- Keep shell scripts and Nix apps as simple as possible.
- Do not add more than one method for achieving the same outcome.
  - If we replace one script or workflow with a better one, do not keep the old one around for legacy purposes or backwards compatibility.
  - Upgrade all references to use the new path.
- Do not add extra flags to support hypothetical scenarios.
- Do not add experimental modes, compatibility shims, aliases, workarounds, or fallback paths.
  - For code we own, prefer a single path that we know works and fix that path when it fails.
- YAGNI.
  - Do not add flags or options until there is a specific need.

## Minimize exported surface area

- Don't export methods just for testing - test through public APIs instead.
- Only export what external packages actually need to use.

## Avoid platform coupling

- Don't pass platform-specific types (e.g., AWS Lambda events) to business logic.
- Create simple structs with only the data needed, making code portable.

## Encapsulate related operations

- Group related operations (e.g., verification + processing) in a single method.
- This simplifies APIs and prevents steps from being accidentally skipped.

## Design for testing

- Consider allowing bypass mechanisms for tests (e.g., empty secret = skip verification).
- Test private methods indirectly through public APIs.
- Structure code so unit tests don't need complex setup (e.g., generating valid signatures).

## Keep interfaces simple

- Group related parameters into structs rather than multiple arguments.
- Return single error types that can represent multiple failure modes.
- One method should have one clear responsibility from the caller's perspective.

## Avoid redundant naming in interface methods

- Method names should not repeat the domain implied by the interface or type name.
- Read the method at its callsite (`s.field.Method()`) to check for redundancy.
- Prefer names like `PasswordResetter.Request(user)` over `PasswordResetter.RequestReset(user)`.

# Assistant guidelines

- Do not ask the user to run a command/test or read an output file that you can read yourself.
  - Aim as much as possible to absorb work from the user.

## Documenting lessons learned

After successfully completing a task where the user had to provide corrections or guidance, consider adding the lessons to `AGENTS.md`. This helps build institutional knowledge and prevents repeating mistakes.

### When to add new guidelines

- The user corrected a misunderstanding about the codebase
- You learned a new pattern or best practice specific to this project
- The user revealed a preference or requirement not previously documented

### How to add guidelines

1. Identify the key principle or pattern learned
2. Determine which section of `AGENTS.md` fits best
3. Add a concise, actionable guideline
4. Keep entries brief but clear for future LLM conversations

### Example

If you learned that methods shouldn't be exported just for testing, add to `AGENTS.md`:

"Don't export methods just for testing - test through public APIs instead."

# Nix flake

- Do not embed scripts in Nix files when the script is longer than 15 lines of code.
  - Keep scripts as standalone files and call them from the flake.
- Avoid string substitution to inject large shell scripts into the flake.
- When communicating executable locations from the flake to shell scripts, prefer updating `PATH` so scripts can execute binaries by name.

# dev-scripts

- Use scripts in the dev-scripts to build, run, and test code where possible.
- Do not depend on Nix in the `dev-scripts`.
  - Nix build targets should leverage scripts from `dev-scripts` rather than reimplementing the same logic in Nix.

# Style conventions

- End comments with trailing punctuation.
- Break code comment lines at 80 characters.
  - Treat tabs as two spaces.
- Never keep dead code for the sake of backwards compatibility.
  - If there are no calls to a function or uses of a type/variable outside of test code, it is dead code and should be deleted.

## Markdown

- Do not hard wrap Markdown text outside code snippets.
- Generally, prefer bulleted lists to tables.

### Headings

- Use sentence casing and not title casing.
- Do not add trailing periods.

# Shell scripts

- Attempt to break bash lines at 80 characters, but don't layer in complexity to fit within 80 characters.
  - e.g., if a long URL forces the line beyond 80 characters, it's better to just have the long line than to break up the URL into parts that are below 80 characters to fit the limit.
- Prefer passing information to shell scripts through command-line arguments rather than environment variables.
- When removing a command-line argument, delete it cleanly.
  - Do not add compatibility checks for the old interface.

# Testing

- After every code change, run `make test/go` and the lint targets relevant to the files you touched (`make lint/go`, `lint/shell`, `lint/sql`, `lint/frontend`) before presenting the solution to the user.
- Do not write to permanent locations on the filesystem in tests.
  - Temporary directories from `t.TempDir()` are fine. Store and handler tests use them for throwaway SQLite databases.
  - Design production interfaces around file readers or filesystem interfaces rather than the local filesystem.
- When writing tests to verify a bugfix, follow TDD conventions: write the test with the failing test first, verify the test fails, fix the bug, and verify that the test passes

## Tests must be correct by inspection

- Minimize complexity and abstraction in tests, as indirection makes it harder to verify correctness by simple inspection.
- Avoid loops except for standard table-driven tests in Go.
- Don't use helper functions that hide information needed to understand a test's correctness.
  - Helper functions in tests are okay as long as they don't hide critical values.
- If we use table-driven tests, one table per function.

### Example: Bad test

```python
def setUp(self):
  database = MockDatabase()
  database.add_row({
      'username': 'joe123',
      'score': 150.0
    })
  self.account_manager = AccountManager(database)

def test_initial_score(self):
  initial_score = self.account_manager.get_score(username='joe123')
  self.assertEqual(150.0, initial_score)
```

This is an example of a bad test because the reader can't reason from `test_initial_score` why the assertion is correct. They'd have to go outside the test function to see the value of 150.0.

### Example: Good test with helper method

Helper methods in tests are okay as long as they don't hide critical values:

```python
def make_dummy_account(self, username, score):
  return Account(username=username,
                 name='Dummy User',         # <- OK: Buries values but they're
                 email='dummy@example.com', # <-     irrelevant to the test
                 score=score)

def test_increase_score(self):
  account_manager = AccountManager()
  account_manager.add_account(
    make_dummy_account(
      username='joe123',  # <- GOOD: Relevant values stay
      score=150.0))       # <-       in the test

  account_manager.adjust_score(username='joe123',
                               adjustment=25.0)

  self.assertEqual(175.0,
                   account_manager.get_score(username='joe123'))
```

# Documentation

- Use active voice in documentation.
  - Prefer clear `<subject> <verb> <object>` structure.
  - Especially avoid passive voice phrasing that obscures which component performs which action (e.g., "the token **is passed**").

# Git

## Pre-commit checks

- If git pre-commit hooks fail, pause and fix the failures.
- Do not ignore pre-commit failures.
- Never bypass hooks with `--no-verify`.

## Commit message conventions

- Always write commit messages with single-quoted heredocs so bash characters do not interpolate within the message.
- Make the first line describe the effect of the change, not the implementation details.
- Put the most important information first.
- Use the body to explain motivation, user impact, and relevant background.
- Include searchable details such as exact error messages when they aid future debugging.
- Leave out details that are obvious from the diff.
- Do not bury critical maintenance constraints in commit messages.
  - Enforce them in code, tests, or docs.

## Remotes

- Do not attempt to push, pull, or fetch from remotes unless the user instructs you to do so directly.
  - You do not have access to any private git repos, so most attempts will fail.
