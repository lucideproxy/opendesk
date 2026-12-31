# Releasing OpenDesk

Pushing a tag such as `v1.2.3` or `v1.2.3-rc.1` builds a disk image for Apple silicon and Intel and an installer for Windows, publishes the server image to GitHub's container registry and drafts a release for you to publish. The disk images are signed and notarized when the Apple secrets exist. Without them the release still builds, the file names end in `-unsigned` and the draft says how to check and open them. If only some of the Apple secrets are set, the release fails and names the missing ones. The Windows installer is never signed.

```sh
git tag v1.2.3
git push origin v1.2.3
```

The server image's `latest` tag moves only when the release has the highest version of all tags without a suffix. A patch for an older line, or an old release that runs again, leaves it alone.

## Environments and secrets

Create the `release` and `production` environments under **Settings > Environments** before adding any secret, and put each secret in its environment. A repository secret can be read by any workflow in the repository, which defeats the rules below.

| Environment  | Secret                       | Value                                                                       |
| ------------ | ---------------------------- | --------------------------------------------------------------------------- |
| `release`    | `APPLE_CERTIFICATE_P12`      | Your Developer ID Application certificate and private key, as base64 `.p12` |
| `release`    | `APPLE_CERTIFICATE_PASSWORD` | The password you chose when exporting the `.p12`                            |
| `release`    | `APPLE_NOTARY_KEY`           | The contents of the App Store Connect API key file (`.p8`)                  |
| `release`    | `APPLE_NOTARY_KEY_ID`        | That key's ID                                                               |
| `release`    | `APPLE_NOTARY_ISSUER_ID`     | The issuer ID shown above your team keys                                    |
| `production` | `CLOUDFLARE_API_TOKEN`       | A token that can deploy the Worker and migrate its database                 |
| `production` | `CLOUDFLARE_ACCOUNT_ID`      | The account to deploy to                                                    |

The `gh secret set` commands below prompt for the value unless you pipe one in.

### Developer ID certificate

You need a paid [Apple Developer Program](https://developer.apple.com/programs/) membership, and only the Account Holder can create a [Developer ID certificate](https://developer.apple.com/help/account/certificates/create-developer-id-certificates/).

1. **Make a signing request.** In Keychain Access, choose **Certificate Assistant > Request a Certificate From a Certificate Authority** and save the request to disk.
2. **Create the certificate.** Under **Certificates, Identifiers & Profiles**, add a certificate, choose **Developer ID Application**, upload the request, then download the result and open it so it lands in your keychain.
3. **Export it.** Under **My Certificates** in Keychain Access, select the Developer ID Application entry, export it as a `.p12` and give it a strong password.
4. **Store it,** then delete the `.p12`:

```sh
base64 -i DeveloperID.p12 | gh secret set APPLE_CERTIFICATE_P12 --env release
gh secret set APPLE_CERTIFICATE_PASSWORD --env release
```

### Notary API key

In App Store Connect, open **Users and Access > Integrations > App Store Connect API > Team Keys** and [generate a key](https://developer.apple.com/documentation/appstoreconnectapi/creating-api-keys-for-app-store-connect-api) with the Developer role. It has to be a team key, because individual keys can't notarize. Apple lets you download the `.p8` file only once.

```sh
gh secret set APPLE_NOTARY_KEY --env release < AuthKey_KEYID.p8
gh secret set APPLE_NOTARY_KEY_ID --env release
gh secret set APPLE_NOTARY_ISSUER_ID --env release
```

If a key or certificate leaks, revoke it with Apple and replace the secret.

### Cloudflare

Create an [API token](https://developers.cloudflare.com/workers/ci-cd/external-cicd/github-actions/) from the **Edit Cloudflare Workers** template, add the account permission **D1 > Edit** because deploying applies database migrations, and limit it to one account.

```sh
gh secret set CLOUDFLARE_API_TOKEN --env production
gh secret set CLOUDFLARE_ACCOUNT_ID --env production
```

Before the first deploy, create the database with `wrangler d1 create opendesk`, and give the Worker its own `AUTH_SECRET`, `TURN_KEY_ID` and `TURN_KEY_API_TOKEN` with `wrangler secret put`, run from `server/worker`. Those three live on Cloudflare, not on GitHub.

A deploy replaces the live settings with those in `wrangler.jsonc`, and the one in the repository has no `PUBLIC_ORIGIN`. Unless you commit your own values there, keep a complete copy in the ignored `server/worker/wrangler.local.jsonc`, with your `PUBLIC_ORIGIN`, `database_id`, `EMAIL_FROM`, routes and `SITE` binding, and store it as a variable of the environment. The workflow deploys with that copy, so set it again whenever `wrangler.jsonc` changes. It's a variable and not a secret, so keep secrets out of it.

```sh
gh variable set WRANGLER_CONFIG --env production < server/worker/wrangler.local.jsonc
```

Deploying is manual: run the **Deploy** workflow from `main`. It stops before touching the database when `PUBLIC_ORIGIN` is empty.

## Recommended protection rules

GitHub creates a missing environment the first time a workflow names it, with no rules at all, so set these up yourself.

**`release` environment**

- Under **Deployment branches and tags**, choose selected ones and add a **tag** rule for `v*`, so no branch can reach the signing secrets.
- Add yourself or your release maintainers as **Required reviewers**. Turn on **Prevent self-review** once there are two of you.
- Turn off **Allow administrators to bypass configured protection rules**.

**`production` environment**

- Allow only the `main` branch.
- Use the same reviewer and bypass settings as `release`.

**Release tags**

Under **Settings > Rules > Rulesets**, add an active tag ruleset targeting `v*` with **Restrict creations**, **Restrict updates** and **Restrict deletions**, and put only release maintainers on the bypass list. Pushing a tag is what starts a release, and a tag that can be moved can point a published version at different code.

These rules are free on public repositories. A private repository needs a paid plan for [environment secrets and rules](https://docs.github.com/en/actions/reference/workflows-and-actions/deployments-and-environments), and build attestations there need GitHub Enterprise Cloud.

## Before publishing the documentation

The guides link to examples on GitHub's `main` branch. Confirm the matching SDK and examples are available there before publishing the site. From a fresh clone, run `bun install`, `bun scripts/check.ts build:sdk` and `bun run --filter @opendesk/site test`. Follow the [site build instructions](setup.md#serve-the-site-and-docs-on-your-domain) and verify that the links in `/docs/agents.md` open the same source files you tested.

## Before you publish a draft

Check that the file names don't say `unsigned` if you expected a signed release, then download a disk image and `SHA256SUMS` and verify them:

```sh
shasum -a 256 --check --ignore-missing SHA256SUMS
gh attestation verify OpenDesk-1.2.3-arm64.dmg --repo OWNER/REPOSITORY --source-ref refs/tags/v1.2.3
```

For a signed build, `spctl --assess --type open --context context:primary-signature -v OpenDesk-1.2.3-arm64.dmg` should report `Notarized Developer ID`.
