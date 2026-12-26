# Code signing policy

**Status:** releases are not signed yet. The project intends to apply to SignPath Foundation. Once it is accepted, this will apply to every release:

> Free code signing provided by [SignPath.io](https://signpath.io), certificate by [SignPath Foundation](https://signpath.org).

## What is signed

Only `HuntRecorder.exe` and `HuntRecorder-Setup.exe`, both built from the source in this repository by GitHub Actions (`.github/workflows/release.yml`). Nothing built on a private computer is signed. FFmpeg is not part of the download and is not signed by this project.

## Who does what

| Role | Who |
|---|---|
| Authors and reviewers | [kkwok0915-a11y](https://github.com/kkwok0915-a11y) |
| Approver of every signed release | [kkwok0915-a11y](https://github.com/kkwok0915-a11y) |

Changes from anyone else come in as pull requests and are reviewed before they are merged. Everyone with a role uses two-factor sign-in for GitHub and SignPath. Every release is approved by hand.

## Privacy

This program does not send recordings, results, settings or any other personal information to anyone. It goes online for two things only:

- **FFmpeg**, once, when the player presses the download button during setup. It comes from https://www.gyan.dev/ffmpeg/builds/.
- **New versions.** The app asks GitHub for this project's newest release and downloads it from there. GitHub sees the request, as with any website, under its [privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement). **Install new versions by itself** in Settings turns the automatic download off.

A problem report is shown to the player first. **Report on GitHub** opens a filled-in issue in the browser, without folder names or the Windows user name. It is sent only if the player submits it there, and it is then public.

## Changes to the PC

The app starts with Windows only if the player turns on **Open the app when Windows starts** in Settings. It is off by default, and turning it off or uninstalling the app removes the entry.

## Removing the app

Windows Settings, Apps, **Hunt Recorder**, Uninstall. The recordings stay.

## Something wrong with a release?

Please open an [issue](https://github.com/kkwok0915-a11y/mhwilds-video-record-tool/issues).
