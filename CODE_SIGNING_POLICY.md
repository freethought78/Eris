# Code signing policy

**Signing hasn't started yet.** Windows releases are built as described here, but not signed so
far; this is how they will be once it starts.

Windows releases of Eris are signed so that Windows can tell they come from this project
and haven't been changed.

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by
[SignPath Foundation](https://signpath.org).

## How releases are built and signed

- Every signed file is built from this repository's source code by GitHub Actions, on
  GitHub's own machines, from the exact code of the release. Nothing is built
  or signed on anyone's own PC.
- Each signing request is approved by hand by one of the approvers below before it is
  signed.
- Only Eris's own programs are signed, each carrying Eris's name and the release's version.
  Parts from other open-source projects that Eris includes (Electron, SDL and the ViGEmBus
  controller driver's installer) or downloads (FFmpeg) keep their own authors' signatures, or
  none.

## Team roles

- **Committers and reviewers:** [freethought78](https://github.com/freethought78) (owner)
  and [tinducvo](https://github.com/tinducvo). Changes from anyone else are reviewed by one
  of them before they're merged.
- **Approvers:** [freethought78](https://github.com/freethought78).

All of them use two-factor authentication on GitHub and SignPath.

## Privacy

See [PRIVACY.md](PRIVACY.md): what the Eris app sends, to whom, and how to turn it off.
