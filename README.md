# Obedience Corp Official Marketplace

The official Festival Installer marketplace (`official-obey`): first-party Festival stack products and plugins.

- `obey-marketplace.json` - marketplace manifest the installer clones and
  parses. **Signed. Machine-maintained: do not hand-edit.**
- `index.json` - package/channel index. **Signed. Machine-maintained: do not
  hand-edit.**
- `packages/<namespace>/<name>/obey-package.json` - per-package release
  manifests. **Signed. Machine-maintained: do not hand-edit.**
- `<file>.sig` - detached Ed25519 signature next to each signed file above.
- `keys/` - public marketplace metadata verification keys. Not signed; this is
  the published half of the trust root.

Products and plugins here are consumed by `festival marketplace add/refresh/list`,
`festival install`, and `festival update`.

## Automatic release publication

Festival's `marketplace-reconcile.yml` workflow runs on publication dispatches
and every half hour. It uses Festival's existing marketplace publisher credential;
the signing key stays here. It prepares registered static releases, opens or
resumes a deterministic `release/catalog-*` PR, waits for the required `verify`
check on the final signed revision, verifies its exact payload and signatures,
merges through normal branch protection, and reads back `main`. A failed package
does not prevent the other package from being reconciled. Rerun the workflow to
recover; no new component tag is needed.

The metadata preparation commands used by that publisher are:

```sh
go run ./tools/metadata reconcile camp-app latest
go run ./tools/metadata reconcile festival latest
```

An exact stable version can replace `latest`. Discovery selects published stable
releases within the registered product tag namespace, including paginated history.
Duplicate and delayed older events are no-ops. New releases preserve prior
manifest history and unrelated catalog entries. Archive and checksum validation
happens before metadata writes. The suite producer publishes its existing release
operator's `obey-package.json` asset so reconciliation can recover without
reconstructing its component versions. Older suite releases without that asset
require the existing suite post-publish recovery before a missing entry can be
reconciled. These commands prepare files; the Festival publisher owns automatic
signed promotion and public readback.

Dynamic Obey/plugin entries need no per-version metadata change. New package
registration and changes to package routing, workflows or trust remain reviewed
changes, outside routine version promotion.

Festival App's selected dependency profile determines its setup and update set.
Catalog membership does not make a plugin an App requirement. Keep optional
plugins available here for users and other consumers to discover independently.

The registered `obedience-corp/obey` product resolves stable tags dynamically
from the public `Obedience-Corp/obey-releases` repository. Publish and verify the
release archives and checksums there first. Normal Installer release discovery
then finds a new stable tag without a per-version marketplace manifest change.
Change the signed marketplace entry when its release routing or package contract
changes, rather than to announce each Obey version.

The Festival suite is a co-tested distribution of Camp, Fest and the Festival
Installer. Its suite release version and the individual commands' component
versions are distinct; do not require every command to report the suite version.

## Signing contract

Every signed document is stored on disk already canonical (RFC 8785), and its
detached `.sig` covers the exact bytes of the stored file. Nothing
canonicalizes on the verification path. This means the files look like one
long line of JSON, which is deliberate: they are generated and signed by
machine, and a hand edit will invalidate the signature and break installs for
everyone using the official marketplace.

The private key lives in exactly one place, the `FESTIVAL_METADATA_SIGNING_KEY`
repository secret in this repository. Its public half is committed at
`keys/obedience-marketplace-2026-01.pub` and compiled into the `festival`
binary, so a released hub verifies against the key it shipped with rather
than a key it downloads.

Signing happens automatically:

- The **Sign metadata** workflow runs on every same-repository pull request.
  A `gate` job verifies without the private key. If signatures already
  match, signing is skipped and the `signing` environment is not requested.
  If they do not, `sign` runs for an allowed same-repository `main` or
  `release/*` branch through the `signing` environment, then canonicalizes, signs,
  and pushes onto the pull request branch.
- After a successful `sign`, the workflow dispatches **Metadata**
  (`workflow_dispatch`) against the same branch to verify the signed commit.
  Confirm that the pull request itself reports the required `verify` check as
  passed before merging. A successful dispatch alone is insufficient if GitHub
  still reports that check as expected. Do not approve the
  `github-actions[bot]` pull_request runs that appear as `action_required`
  after the signature push: they have no jobs and are not the required
  check. The signing workflow dispatches verification automatically; investigate
  a missing PR check association without bypassing branch protection.
- **Sign metadata** can also be run manually from the Actions tab against any
  allowed `main` or `release/*` branch (with the same repository and branch
  checks when signing is needed). There is no push-to-`main` trigger: `main` is
  protected and only accepts pull requests, so there is nothing for a
  push-triggered backstop to do.

The **Metadata** workflow verifies every signed document on every pull
request, on `workflow_dispatch`, and again on every push to `main` that
touches a signed file, `tools/metadata/**`, `go.mod`, `go.sum`, or the
workflow itself. Its `verify` check is required on `main`, so a pull
request cannot merge without it passing.

The same `verify` job also runs the released installers listed in
`tools/metadata/released_installers_test.go` against the pull request's catalog.
It serves an unsigned copy under a non-official source name, because that is
the only form a released binary accepts for unsigned content. A catalog that
any listed installer cannot load, list or browse fails the check, and merging is
publication. Add a version to the list when a published Festival App release
bundles an installer that predates App support, or when an App's minimum suite
moves to one. The comment at the top of that file has the commands that find
them. To run it locally:

```sh
docker run --rm -v "$PWD:/src:ro" -w /work golang:1.25.6-bookworm bash -euc '
  cp -a /src/. /work/ && rm -rf /work/.git
  go test -tags released_installers -count=1 -v -run "^TestReleasedInstaller" ./tools/metadata'
```

To change a manifest by hand, edit it, open a pull request, and let the
workflow canonicalize and sign it. Do not commit a signature you generated
locally: the release key is not distributed.

Note on trust: only a same-repository branch can reach the signing job; fork
pull requests cannot access the secret. The workflow additionally restricts
signing to `main` or `release/*` branches. The current `signing` environment has
no required reviewers or deployment branch policy, so its name does not imply
a separate approval. Confirm the live configuration with
`gh api repos/Obedience-Corp/marketplace/environments/signing --jq
'{protection_rules,deployment_branch_policy}'` when reviewing this procedure.
These are the existing controls; this documentation does not change them.
Separately, `main` accepts only pull requests whose required `verify` check has
passed; nothing, including this repository's own workflows, pushes to
`main` directly.

### What signing does not cover

A signature proves who produced a document and that it has not been altered
since. It does not prove the document is current. A party who can serve an
older commit of this repository serves validly signed older content, and a
fresh install has no prior state to compare against. Closing that gap needs a
signed monotonic timestamp and a maximum-age policy, which this repository
does not have today. Treat the signatures as an authorship and integrity
guarantee, not a freshness guarantee.

## Preparing the required Camp App companion

The App's install profile is separate from marketplace discovery. Preparing its
companion must preserve every existing catalog entry. In particular, released
Installer 0.3.6 rejects unknown `release_source` fields for the entire catalog;
adding `tag_prefix` to the shared manifest would break existing users.

Camp App publication requests automatic promotion after publishing its
`camp-app-vX.Y.Z` public assets. Scheduled reconciliation also finds releases whose
publication callback was missed. For local preparation and diagnosis, run:

```sh
go run ./tools/metadata prepare-camp-app X.Y.Z
```

The command reads the published release from the GitHub API, authenticating with
`GH_TOKEN` or `GITHUB_TOKEN` when one is set, because anonymous API reads from shared
runner addresses hit GitHub's rate limit. It downloads checksums and archives
anonymously, so they still prove the bytes are public. It
requires macOS arm64/amd64, Linux amd64 and Windows amd64; validates archive
version/target/source identity and matching hashes; and includes Linux arm64 only
when actually present.
It generates the existing static package-manifest format with exact URLs/hashes,
adds only `obedience-corp/camp-app` to the catalog/index, and preserves other
entries and prior releases. A missing/draft/mismatched release or changed bytes
for an existing version fails before metadata writes. It neither signs nor
publishes. The automatic publisher uses the existing signing workflow and checks
the resulting signed revision before merging.

Until public bytes exist, retain the previous catalog version; there are no
placeholder hashes or publication timestamps. Apple signing is not
required by this preparation; artifact checksums and official metadata signatures
remain required. Fixture tests do not establish native or published acceptance.

Run filesystem mutation tests in a disposable container, copying the checkout
inside it before `go vet ./...` and `go test -race ./...`. The optional
`METADATA_TEST_EXPORT` setting belongs only to the test harness and exports fake
metadata for released-Installer schema checks; production preparation always
uses the public GitHub endpoint.

## Preparing Obey Voice

The source is published stable `vX.Y.Z` releases in `Obedience-Corp/obey-voice`. The
release must carry the macOS arm64, Linux amd64 and Windows amd64 archives, each with a
`.sha256` file that matches the public bytes. The desktop app zip is ignored.

```sh
go run ./tools/metadata reconcile obey-voice X.Y.Z   # or: latest
```

The first run adds the catalog entry. Installers without Obey Voice support list it and
refuse only its install.

## Preparing Festival App

The source is published stable `app-vX.Y.Z` releases in `Obedience-Corp/obey-releases`
only. `app-test-*` builds and the `app-stable` channel release never enter the catalog.

The release must carry five artifacts: the macOS Apple silicon and Intel app bundles
(`app-bundle`), the Windows installer (`nsis`), the Debian package (`deb`) and the
AppImage (`appimage`). Each has a `.sig` file whose text must equal its entry in
`latest.json`, and `latest.json` must point at the same asset URL. Each artifact's
sha256 is streamed against `SHA256SUMS` with a 512 MiB ceiling and no total timeout.
Published versions are immutable: changed bytes for an existing version fail before
any write.

```sh
go run ./tools/metadata reconcile festival-app X.Y.Z   # or: latest
```

Before the first stable App release, `latest` prints
`obedience-corp/festival-app: no published stable app-v release yet; catalog unchanged`
and exits 0 without changing files. Once the catalog lists the App, a vanished release is
an error.

Compatibility: the catalog entry is a plain `class: product` entry with `manifest_path`.
The new artifact kinds live only in the App's own manifest, so released installers keep
loading the catalog, list the App, and refuse only an App install (`E_INSTALL_TARGET` or
`E_PLUGIN_TARGET`). Installers older than the App-aware release cannot install it.

