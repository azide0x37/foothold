# Preparing a Foothold release

Only the repository owner publishes releases. No workflow creates a tag, draft or release. **Hold the first release until the v4 [hardware checks](hardware.md) pass** and the owner explicitly decides to release. Record the tested revision, results, upgrade steps and cases requiring a new card. Never include actual network details or a setup QR in release notes.

## Rehearse without releasing

The [build workflow](https://github.com/azide0x37/foothold/actions/workflows/check.yml) tests the Go minimum declared in `go.mod` with toolchain switching disabled and builds with the pinned current Go version. Check the race, browser and four native bundle jobs. Each archive includes the host tool, Linux publisher tools, ARMv6 and ARM64 Pi daemons, documentation and notices. Run `make bundle` and `bash scripts/check-bundle.sh` for the local platform.

Only successful pushes to protected main or verified version tags produce candidates. A separate GitHub-hosted job checks the four archive hashes and creates [build attestations](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/use-artifact-attestations). It never checks out the repository or executes the archives. This establishes build origin. Platform signing, hardware validation and publication are separate decisions.

From a trusted, up-to-date clone with GitHub CLI, jq, shasum and tar, select the main **push** run and independently record its full commit SHA. Set `RUN_ID` and `SHA`, then run the following command with an unused destination.

```sh
bash scripts/verify-candidate.sh "$RUN_ID" "$SHA" refs/heads/main ~/foothold-rehearsal
```

The verifier requires all eight successful build jobs in the same attempt, exactly four unexpired artifacts, the expected hashes, regular files from the commit’s manifest, and GitHub-hosted build provenance matching the repository, workflow, ref, SHA, run and attempt. If any check fails, discard the candidate directory. Never combine runs. Smoke-test the verified native tool with `./dist/foothold help` and both previews.

## Publish only after an explicit release decision

1. Verify the exact main revision and hardware results above. Only then may the owner create an annotated `vMAJOR.MINOR.PATCH` tag at that commit. Treat tags as permanent. Use a new PR and version for corrections.
2. Wait for the **tag push** run. Set `TAG_RUN_ID` to its run ID and `TAG` to the version including the leading v. Keep the original tested SHA. Run `bash scripts/verify-candidate.sh "$TAG_RUN_ID" "$SHA" "refs/tags/$TAG" ~/foothold-release`. This also checks the annotated tag target. Rerun all jobs on the same tag if artifacts expire.
3. Only after verification, prepare a draft using the existing tag. Attach the four archives and their four checksums. Include the commit, source run, compatibility, hardware results, known issues and upgrade instructions. Verify the complete draft before publishing. Published releases are immutable. Independently download the public assets and compare their hashes with the verified candidates.

## Repository controls

Two rulesets protect `main`. Every merge requires a current PR with resolved conversations and all required GitHub Actions checks. The owner can merge their own passing PRs. Other contributors need owner review. Only the owner can create `v*` tags. Separate restrictions prevent their update or deletion.

The required **Foothold policy** status is posted to the exact PR head by [Check CI policy](../.github/workflows/policy.yml) from protected main. It compares Git tree entries, including modes, for workflows, build scripts, tests, dependencies and repository controls. The privileged job consumes only GitHub metadata. Never check out PR code, load caches or download PR artifacts in it.

When these controls change, inspect the full diff against current main, including script contents and pinned actions. Confirm run permissions, the independent tests and the complete reviewed head SHA. Only the owner can explicitly approve that SHA. Run the following from a trusted shell with `PR` and `REVIEWED_SHA` set.

```sh
gh workflow run policy.yml --repo azide0x37/foothold --ref main -f pr="$PR" -f approve_head="$REVIEWED_SHA"
```

Omit `approve_head` to recheck without granting approval. Every new head needs a fresh result. Verify the status links to the protected policy workflow and review the individual build jobs before merging. The GitHub Actions app identity is shared by workflows, so keep repository write access restricted to the owner. Keep full-SHA action pins and the allowlist enabled. The only write scopes in CI are the isolated commit status and provenance jobs. Use [private reporting](https://github.com/azide0x37/foothold/security/advisories/new) for suspected compromise.
