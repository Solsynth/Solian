# Updates and releases

SolianNext updates through Solsynth Express (DistributionCenter) with IUF's
`express` plugin. The app is wired to the Solian product on
`https://api.solian.app/dist`:

- `main.go` registers `express.New` with that API base URL and product ID
  `5260a14a-97f3-431c-9c2a-b174a4de7d97`, adds **Check for Updates…** to the
  macOS app menu and wires the same action into Settings → Quick links.
- `iuf.json` has the matching `updates.express` block and the
  `updates.publicKey` that verifies the update archives.
- There is no `updates.github` or `updates.url` feed: `iuf build` writes the
  per-platform update archives, and `iuf publish --platform express` uploads
  them to the Express release. The plugin verifies each archive with the
  release's SHA-256 and size.
- `go run .` is a development build, so the plugin does not check for
  updates in the background; use a build made by `iuf build` to exercise
  updates.

See IUF's [express plugin guide](../../../IUF/docs/plugins/express.md) and
[GitHub Actions guide](../../../IUF/docs/github-actions.md#publishing-to-solsynth-express)
for the general workflow.

## Update signing keys

`iuf.json` requires a signing public key for updates. The key pair lives in
the ignored `.iuf/update-keys/` directory:

- `.iuf/update-keys/iuf-update.pub` — public key committed in
  `iuf.json`'s `updates.publicKey`.
- `.iuf/update-keys/iuf-update.key` — secret key; never commit it. Keep it
  in a password manager and in the `IUF_UPDATER_PRIVATE_KEY` CI secret.

To create a new pair or rotate the key, from the IUF checkout:

```sh
cd ../../IUF
go run ./cmd/iuf keygen --force -o ../SolarNetwork/SolianNext/.iuf/update-keys
```

Then:

1. Put the contents of `.iuf/update-keys/iuf-update.pub` in
   `updates.publicKey` in `iuf.json`.
2. Update the `IUF_UPDATER_PRIVATE_KEY` secret in CI (contents of
   `.iuf/update-keys/iuf-update.key`).
3. Keep the old secret until no build with the old public key is needed;
   installed builds only accept archives signed by the key in their
   `iuf.json`.

For local builds use a build of the IUF CLI from the IUF checkout. It will
not find the key automatically, so export it:

```sh
export IUF_UPDATER_PRIVATE_KEY="$(cat .iuf/update-keys/iuf-update.key)"
```

On macOS, if the key is missing, `iuf build` warns and does not write the
macOS update archive.

## Build and publish

The product's product-scoped upload key is created once in the Solsynth
Express console for the Solian product. Save its plaintext immediately as
`DISTRIBUTION_UPLOAD_KEY`; it is only shown when created. The upload key can
upload artifacts and publish releases created by that same key. If a
release was created by the console or another key, publish it in the console
or with a publisher Sphere token in `DISTRIBUTION_TOKEN` or
`SPHERE_ACCESS_TOKEN`.

Build the update archives (one platform target per machine is fine; repeat
for every target):

```sh
cd ../../IUF
IUF_UPDATER_PRIVATE_KEY="$(cat ../SolarNetwork/SolianNext/.iuf/update-keys/iuf-update.key)" \
  go run ./cmd/iuf build --platform darwin/universal ../SolarNetwork/SolianNext
```

Targets used by SolianNext are `darwin/universal`, `windows/amd64`,
`linux/amd64` and `linux/arm64` (or `--platform` with a comma-separated list
on a machine that can build them). `iuf build` writes the update archive
under `build/` as `solian-<version>-<target>.tar.gz`.

Upload the archives of the `version` in `iuf.json` to the Express release:

```sh
DISTRIBUTION_UPLOAD_KEY=... go run ./cmd/iuf publish --platform express ../SolarNetwork/SolianNext
```

- The release stays a draft until published. Add `--publish` to upload and
  publish in one call when all archives are built together.
- With no archives in the build output (for example a final clean job),
  `--publish` publishes the release of that version by itself.
- `DISTRIBUTION_API_BASE_URL` and `DISTRIBUTION_PRODUCT_ID` override
  `updates.express.baseUrl` and `updates.express.product`; `--base-url`,
  `--product`, `--channel` and `--version` override the flags and
  configuration for rolling or staging builds.
- The default channel is `stable`; `--channel rolling` publishes as artifacts
  arrive.

Verify the public check endpoint after publishing:

```sh
curl "https://api.solian.app/dist/products/5260a14a-97f3-431c-9c2a-b174a4de7d97/update?current_version=5.0.0&channel=stable&os=macos&architecture=arm64&locale=zh-Hans"
```

## GitHub Actions setup

Configure the repository with:

| Name | Kind | Value |
| --- | --- | --- |
| `DISTRIBUTION_API_BASE_URL` | variable | `https://api.solian.app/dist` |
| `DISTRIBUTION_PRODUCT_ID` | variable | `5260a14a-97f3-431c-9c2a-b174a4de7d97` |
| `IUF_UPDATER_PRIVATE_KEY` | secret | contents of `.iuf/update-keys/iuf-update.key` |
| `DISTRIBUTION_UPLOAD_KEY` | secret | product-scoped upload key from the Express console |
| `DISTRIBUTION_TOKEN` | secret, optional | Sphere publisher token, when a release is not published by the upload key that created it |

The variables are optional because they are also in `iuf.json`; setting them
keeps CI aligned with the other Solar Network apps and lets a staging run
override them. Set secrets through standard input so they stay out of shell
history:

```sh
gh variable set DISTRIBUTION_API_BASE_URL --body "https://api.solian.app/dist"
gh variable set DISTRIBUTION_PRODUCT_ID --body "5260a14a-97f3-431c-9c2a-b174a4de7d97"
gh secret set IUF_UPDATER_PRIVATE_KEY < .iuf/update-keys/iuf-update.key
gh secret set DISTRIBUTION_UPLOAD_KEY < path/to/upload-key.txt
```

A release workflow checks out IUF beside SolianNext, checks the tag against
`iuf.json`'s `version`, builds each platform with `iuf build --platform ...`,
runs `iuf publish --platform express` with `DISTRIBUTION_UPLOAD_KEY`, and
finally runs `iuf publish --platform express --publish` to publish the
release. A native-UI app uses `setup-go` and `go run`/`go tool iuf`; there is
no Bun or frontend build. The template and a rolling-build variant are in
[IUF's GitHub Actions guide](../../../IUF/docs/github-actions.md#publishing-to-solsynth-express).

Notes for the build jobs:

- The macOS build needs its signing and notarization environment; the update
  archive must contain the signed app bundle. Do not publish an archive
  whose macOS app was unsigned.
- Each platform job may upload its own archive with `DISTRIBUTION_UPLOAD_KEY`;
  do not use `--publish` until the last platform job or the separate publish
  job, so a release is not published with only some platforms attached.
- The current Solian product also has releases from the Flutter app (for
  example `4.3.0+337`); version comparison in the plugin uses the version in
  `iuf.json`, so bump `version` for every build that should become an update.
