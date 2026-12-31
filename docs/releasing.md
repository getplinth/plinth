# Releasing

How a release is made, and what to do once before the repository becomes public. Releases are made by maintainers.

## Versions

Plinth follows [semantic versioning](https://semver.org). Before 1.0 a minor release (0.x) may contain breaking changes; they are
listed under **Changed** in the [changelog](../CHANGELOG.md) with how to move over, and a change to stored data always comes
with a migration. A patch release contains fixes only.

The container image, the Helm chart and the binaries share one version. The chart's `version` and `appVersion` are set from the
tag when the release is built; the values in `Chart.yaml` in the repository are a placeholder for development.

## Making a release

1. Make sure `main` is green in CI. Then, on a real cluster, upgrade with the Helm chart and put a request through each
   supported system that changed: Git host, registry, database and Kubernetes. If a driver changed, also run `make itest`,
   with the [Kubernetes test](drivers/kubernetes.md#tests) on a throwaway cluster.
2. In [CHANGELOG.md](../CHANGELOG.md) rename **Unreleased** to the new version and date, add a fresh **Unreleased**, and fix the
   comparison links at the bottom. Merge that by pull request.
3. Tag the commit and push the tag:
   ```bash
   git tag -a v0.1.0 -m "v0.1.0"      # add -s to sign it with your GPG or SSH key
   git push origin v0.1.0
   ```
4. The `release` workflow then, for the tag:
   - builds the container image for `linux/amd64` and `linux/arm64` and pushes it to `ghcr.io/<owner>/plinth` with the version
     tag, with an SBOM and build provenance;
   - packages the Helm chart with the version and pushes it as an OCI artifact to `ghcr.io/<owner>/charts`;
   - builds the `plinth` binary (with the web interface) for Linux and macOS on amd64 and arm64, with a `checksums.txt` and its signature bundle;
   - **signs** the image and the chart keylessly with [cosign](https://docs.sigstore.dev/cosign/overview/) (the signature names
     this workflow and the tag as the signer);
   - creates the GitHub release with the changelog section for the version and the binaries attached.
5. Check the release page, pull the image and install it.

### What the release notes should say

- Plinth cannot yet remove a project or what it created.
- Someone who may approve can approve a request an engineer made on their behalf.
- GitLab and Azure Container Registry are tested automatically against stand-ins only; tests against the real services need
  accounts and are not run in CI.
- Harbor has not been tried against a real service.

### Verifying a release

```bash
cosign verify ghcr.io/getplinth/plinth:0.1.0 \
  --certificate-identity-regexp '^https://github.com/getplinth/plinth/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/getplinth/plinth/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --check checksums.txt
```

Use cosign 3 or later.

The release workflow has not run yet, so expect to fix a step on the first tag. Version tags cannot be moved or deleted, and a
published release cannot be changed, so fix the problem and release the next patch. Only if nothing at all was published for
a tag, you may disable the `protect-release-tags` ruleset, delete the tag, and enable the ruleset again. A published version
is never reused.

## Security fixes

A fix for a reported vulnerability is developed in the private advisory's temporary fork, released as a patch version, and then
published together with the advisory. See [SECURITY.md](../SECURITY.md).

## Repository settings

These are configured on `getplinth/plinth` (Settings), and are written down here so they can be checked and restored:

- **Public**, in the `getplinth` organisation, licence detected as Apache-2.0, with a description and topics.
- **Private vulnerability reporting**, **secret scanning with push protection**, and **Dependabot** alerts and security updates are on.
  [SECURITY.md](../SECURITY.md) depends on the first.
- **Ruleset "protect main"** on the default branch: no deletion, no force-push, changes only through a pull request with resolved review
  threads, and the checks `go`, `web`, `helm` and `integration` must pass. No approval is required, because a sole
  maintainer cannot approve their own pull request. Nobody can bypass the ruleset, admins included.
- **Ruleset "protect-release-tags"**: `v*` tags cannot be moved or deleted, with no bypass.
- **Immutable releases** are on: the tag and the files of a published release cannot be changed.
- **Merging**: squash only, the branch is deleted after merge, and the squash keeps the commit messages.
- **Pull requests from outside contributors** do not run workflows until a maintainer approves the run. Workflows get a read-only token by default.
- **Discussions** are on, and the labels `driver`, `dependencies` and `security` exist next to GitHub's defaults.

## Still to do by hand

- [ ] After the first release, make the **packages** on `ghcr.io` (the image and the chart) public so they can be pulled without signing in.
- [ ] Add a second maintainer when there is one, and then require an approval in the ruleset.

The author name and e-mail address on the commits became public with the repository. Rewriting the history now would not remove copies that
others have already fetched, so only do it if you must, and expect to disable the "protect main" ruleset
for the force-push.
