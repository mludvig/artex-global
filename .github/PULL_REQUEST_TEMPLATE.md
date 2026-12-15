<!--
  This PR template is specific to artex-global (the ARTEX global edition).
  Read CONTRIBUTING.en.md first for the contribution and localization policies.
-->

## Summary

<!-- In one or two sentences, describe what changes and why. -->

## Type of change

<!-- Put an x in the boxes that apply. -->

- [ ] Bug fix (`fix`)
- [ ] New feature (`feat`)
- [ ] Documentation (`docs`)
- [ ] Localization / translation (`i18n`)
- [ ] Refactoring / cleanup (`refactor` / `chore`)
- [ ] Other:

## Related issues

<!-- e.g. Closes #123 -->

## Verification

<!-- Describe which commands you ran yourself and what you checked. Attaching the result logs helps. -->

- [ ] Go changes: `go build ./...` · `go vet ./...` · `go test ./... -count=1` pass
- [ ] Web changes: `npm run check` · `npm run build:static` pass
- [ ] UI changes: screenshots attached
- [ ] User-facing changes: entry added under Unreleased in `CHANGELOG.en.md`

## Localization checklist

<!-- You can leave this section empty if the PR is unrelated to localization. -->

- [ ] Commands, payloads, code, URLs, and original log text are left untranslated.
- [ ] UI strings are not hardcoded; they are added as message keys in every `web/messages/*.json` locale, and `npm run check:i18n` passes.
- [ ] Strings the code matches on (for example the `[模型]` sentinel or chat mention labels) are unchanged.

## Authorized use

- [ ] This change does not encourage use outside the [authorized scope](../README.md#️-read-first--authorized-use-and-legal-notice)
      or applicable law. I verified it only against targets I own or am authorized
      to test, or in a local isolated environment.
- [ ] No test or scan output is included in the commit.
