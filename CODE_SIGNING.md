# Code signing policy

**Status:** releases are not signed, so Windows may show a warning before the first start. Download the app only from the releases of this project.

## How releases are made

`HuntRecorder.exe` and `HuntRecorder-Setup.exe` are built from the source in this repository by GitHub Actions (`.github/workflows/release.yml`), never on a private computer. If releases are signed one day, only these two files will be. FFmpeg is not part of the download.

## Who does what

| Role | Who |
|---|---|
| Authors and reviewers | [huntercorder-help](https://github.com/huntercorder-help) |
| Approver of every release | [huntercorder-help](https://github.com/huntercorder-help) |

Nobody else can change the project. Every release is approved by hand.

## Privacy

Recordings, results, and settings stay on the PC. Hunt Recorder uses these network services:

- **FFmpeg**, once, when the player presses the download button during setup. It comes from https://www.gyan.dev/ffmpeg/builds/.
- **New versions.** The app asks GitHub for this project's newest release and downloads it from there. GitHub sees the request, as with any website, under its [privacy statement](https://docs.github.com/en/site-policy/privacy-policies/github-general-privacy-statement). **Install new versions by itself** in Settings turns the automatic download off.

- **Optional hunt activity count.** Under Settings → Privacy, the player can share a random installation ID and the UTC date of a detected hunt in a recording made after opting in. The default is off. Imports and app launches do not contribute. Outstanding activity can be retried while the app is running. Turning the switch off cancels pending reports. Previously reported activity ages out of the 30-day count. The ID stays on this installation so that turning the option back on does not create another installation.

  A Vercel function receives the request, so the hosting provider processes ordinary connection information such as the IP address. The private activity store keeps a hash of the ID and a date. A daily job removes dates outside the window and writes an owner-only aggregate report.

A problem report is shown to the player first. **Report on GitHub** opens a filled-in issue in the browser, without folder names or the Windows user name. It is sent only if the player submits it there, and it is then public.

## Changes to the PC

The app starts with Windows only if the player turns on **Open the app when Windows starts** in Settings. It is off by default, and turning it off or uninstalling the app removes the entry.

## Removing the app

Windows Settings, Apps, **Hunt Recorder**, Uninstall. The recordings stay.

## Something wrong with a release?

Please open an [issue](https://github.com/huntercorder-help/hunt-recorder/issues).
