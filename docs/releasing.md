# Preparing a Foothold release

Only the repository owner publishes releases. Builds run on GitHub-hosted runners with read-only repository access. No job creates a tag, a draft or a release. Anyone can reproduce a local build with `make bundle` and `bash scripts/check-bundle.sh`. A passing build still needs hardware validation.

## Rehearse without releasing

Use the [build workflow](https://github.com/azide0x37/foothold/actions/workflows/check.yml) on protected `main`. Review the source guard, race tests, browser tests and all four native bundles. Every bundle contains the host tool, Linux publisher tools, ARMv6 and ARM64 Pi daemons, documentation and license notices. The manifest excludes per-household configuration, SD images and credentials. The archives are unsigned command-line builds.

Record the [hardware checks](hardware.md) performed for this revision. Document any gaps, upgrade steps and cases requiring a new card. Never use real network details or a setup QR in release notes.

## Publish only after an explicit release decision

1. Start from a clean, current `main`. Check the merged commit's **push** run and its exact SHA. Wait for **Foothold CI** and every individual job to succeed. For a release, the owner creates an annotated tag of the form `vMAJOR.MINOR.PATCH` at that commit. Treat tags as permanent. If a release build needs a code change, submit a PR and choose a new version.
2. Wait for a fresh successful **push** run on the version tag. Confirm its SHA matches the tag and the tested main commit. Never publish a PR artifact, a manual run or a mixture of runs. If artifacts have expired, rerun all jobs on the same tag and verify the revision again.
3. Download exactly four `foothold-*` artifacts from that run into an empty directory using `gh run download RUN_ID --repo azide0x37/foothold --pattern 'foothold-*'`. Expect one archive and one checksum each for `darwin-amd64`, `darwin-arm64`, `linux-amd64` and `linux-arm64`.
4. Verify each checksum from its artifact directory with `shasum -a 256 -c *.tar.gz.sha256`. Compare each archive listing with `scripts/bundle-files.txt` at the tag. Smoke-test the native tool with `./dist/foothold help` and both previews. Check that the README, LICENSE, NOTICE and dependency notices are intact.
5. Only then prepare a draft on the existing tag. Attach only the four archives and four checksum files. Include the commit, source run, compatibility, hardware results, known issues and upgrade instructions. Verify the complete draft before publishing. Published releases are immutable. Afterwards, independently download the public assets and compare their hashes with the verified candidates.

## Repository controls

Two rulesets protect `main`. Every merge needs a current pull request with resolved conversations and all required checks from GitHub Actions. The owner can merge their own passing PRs. Other contributors need owner review. A separate rule limits `v*` tag creation to the owner and prevents tag changes and deletion.

Keep Actions restricted to the necessary repositories and full commit IDs. Review workflow, dependency, manifest and policy changes together. Keep token permissions read-only, credential persistence off and signing credentials outside CI. Use [private reporting](https://github.com/azide0x37/foothold/security/advisories/new) for suspected compromise.
