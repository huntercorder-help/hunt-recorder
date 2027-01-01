# Hunt Recorder

Records Monster Hunter Wilds on a Windows PC whenever the game runs, then finds every hunt in the video: quest, clear time, faints, hits taken, personal bests. Works with the main game, the Ascendance beta tests and the prologue demo.

It only films the screen. It never opens the game's program, memory or files. See **Staying on the safe side** below.

## Start

Picture guides: [English](<docs/Guide English.pdf>), [日本語](<docs/Guide Japanese.pdf>), [繁體中文](<docs/Guide Traditional Chinese.pdf>).

1. Download [`HuntRecorder-Setup.exe`](https://github.com/huntercorder-help/hunt-recorder/releases/latest/download/HuntRecorder-Setup.exe). If you would rather not install anything, [`HuntRecorder.zip`](https://github.com/huntercorder-help/hunt-recorder/releases/latest/download/HuntRecorder.zip) holds the same app: unzip it somewhere permanent.
2. Open it. The app is not signed, so Windows may show "Windows protected your PC". Choose **More info**, then **Run anyway**.
3. Follow the three steps on screen: download FFmpeg (about 110 MB, once), run **Auto setup**, then pick your weapon.

Open the app before you play and leave it in the tray next to the clock. If you want Windows to open it for you, turn on **Open the app when Windows starts** in Settings; it is off unless you do. Then start the game. Recording begins and ends with it. When you quit, the hunts are analysed and the app tells you about clears and new bests.

You need Windows 10 (2004 or later) or Windows 11, 64-bit. A graphics card with a video encoder (nearly every NVIDIA, AMD or Intel one from the last ten years) keeps the cost to the game low.

## What it finds

| | How |
|---|---|
| Start | the large emblem the game shows |
| Clear or failure | the emblem, or the stars on the result screen. A time alone proves nothing, because the game shows one after a failure too |
| Clear time | the digits on the result screen, to the hundredth |
| Quest name | Windows' own text recognition, then by how the name looks |
| Faints, stars, party size | the result screen |
| When you fainted | the empty health gauge, and the message the game shows |
| Hits taken | drops in your health gauge, measured 12 times a second around each hit |

If something is wrong, open the hunt and choose **Correct result** or **Change quest or monster**. A corrected quest name is remembered for every later hunt.

Tempered and arch-tempered monsters are recognised from the quest name, including the event quests against arch-tempered monsters, whose names do not say so. **Change quest or monster** on a hunt sets the monster, its strength and the quest level by hand.

Returning to camp or the title screen, or confirming that you want to quit the game during a final hunt, can appear as **Gave up**. Clears, failures and give-ups each count as one try. The Records tab includes imported hunts and groups attempts by identified quest and weapon. A clear without a time still counts toward your clear rate. Detected hunts without a clear outcome appear under **Needs review**.

Weapon is not detected. New hunts get the weapon chosen in Settings, and you can change it per hunt.

## Reviewing an uncertain hunt

Choose **Needs review** under a recording to jump to the end of an uncertain hunt. This includes interrupted recordings and results where a time was visible without enough evidence to tell a clear from a failure. **Watch ending** replays the last few seconds. Use **Review result** to confirm a clear, a failure or a return to camp. Leave the time or faint count blank when unknown. **Next review** moves to the next unresolved hunt in this recording.

Pending results stay out of attempt counts, records, recommendations and challenges. Existing results from 1.9.2 stay as saved unless you choose **Analyse again** in the player. Reviewing a hunt updates its local notes and leaves the video unchanged.

## Checking recording health

Expand **Recording health** under a recording or in the player. The report stays on your PC. Analysis reads video timestamps alongside the audio waveform. **Review longest gap** in the player jumps to just before the longest interval of at least 250 ms.

The frame rate cap is a maximum. The video average includes menus and loading screens. The hunt average uses the intervals inside detected hunts, with at least five seconds of data. A pause can leave a gap even if FFmpeg reports zero dropped frames. The counters describe only what FFmpeg reported at the end of capture. Imports and recordings made before 1.9.2 can show timing after analysis, but their original counters are unavailable.

The audio check covers the mixed track. The game sound adjustment shows what was applied when recording started. To measure sync on this PC, use the test below.

## Recording interruptions and storage

Hunt Recorder checks the free space limit before starting a recording. After 20 seconds of recording, the app can estimate the remaining time from the file size and available space. A warning appears in Recordings when the estimate falls below 15 minutes. The time varies with the action on screen.

On restart, **Recovered recording** means an interrupted file could be read. **Repaired recording** means the app rebuilt its index or recovered a completed repair. For a missing index, the app needs space for a temporary copy. It checks the copy before replacing the original. If the repair fails, free some space or reconnect the drive, then choose **Retry recovery**. Imported files are never repaired. Automatic cleanup skips recordings that still need review.

## Auto setup

Close the game, wait for analysis to finish, then choose **Settings → Check that it works → Auto setup**. Keep the flashing bar visible. The check uses the app window or desktop with your selected recording and audio sources. It checks the recording drive and tries compatible encoders, preferring hardware when available. It keeps your resolution, frame rate cap, microphone and game-only choices.

With automatic sound sync, a proposed adjustment triggers a second five-second recording. The app saves the new timing only when that check measures an error of at most 60 ms. If verification fails, your previous settings stay in place. A manual sound adjustment stays manual. A check of the app window cannot predict performance under game load.

## Checking sound sync

When upgrading from 1.8, look for **Open sound test** in Recordings while the game is closed. The reminder opens the test controls and waits for you to start recording. It goes away after a successful check or when you choose **Dismiss**. You can always run the test again in Settings.

**Settings → Sound → Sound sync** defaults to **Automatic**. With sound enabled, choose **Settings → Check that it works → Record a five-second test** and keep the flashing bar visible. The test uses the app window or desktop. Hunt Recorder measures the recorded flashes and beeps locally.

When at least three pairs give a consistent gap over 60 ms, the test saves a correction within the supported range for the same recording configuration. The change applies to future recordings. **Test again** checks the new timing. If the cues are unclear or the adjustment is outside the supported range, the previous setting stays in place. Changing the encoder, capture method, frame rate, size setting, quality or selected audio device can require a fresh test. Game performance can differ from a window test.

Existing nonzero adjustments stay in **Manual (advanced)**. To use automatic calibration instead, choose **Automatic** and run the test. Only game or PC audio is adjusted. The microphone and existing videos stay unchanged. A fixed adjustment cannot fix stuttering or a gap that grows over time.

## After a hunt

**Session summary** appears in **Recordings** after analysis. The header covers the whole recording. Choose a quest and weapon to compare with the last recorded session in which you tried that combination. Imported videos can set a personal best but do not create practice sessions. Times use timed clears only. The hit average uses attempts with a readable health gauge. A dash means data is missing. Faints may include other players.

Choose **Review best run** to replay the fastest clear or **Copy summary** to copy the selected stats as text. **Set challenge** opens an editable goal. The suggestion uses up to ten attempts for that quest and weapon, through the selected recording. It explains when to work on finishing, surviving, consistency or speed. A steady pace near your best can prompt a five-second improvement. You decide whether to start. Everything is calculated locally.

- **Saved hunts.** Press Ctrl+Shift+F8 when the result is on screen. A few seconds later the hunt is its own video on the timeline and under **Saved videos**, while the game stays open. Its ending is added by itself once the result pages are over. **Save this hunt** does the same later.
- **How you fainted.** Every faint is marked on the timeline, and so is the moment a monster is defeated. The hunt lists the hits that led to each faint, with a button that plays the last seconds before it and one that saves them as a clip. It comes from the health gauge and from the message the game shows; it cannot tell which attack hit you.
- **Moving around in a hunt.** Click or drag on the hunt bar to go to any point. A click on a skull plays from 4 seconds before that faint, a click on the flag from 4 seconds before the monster was defeated, and a click on a hit in the list from 2 seconds before it.
- **Run report.** Hits, time spent healing and time on low health, next to your best other clear of the same quest, and one thing to try next. It is worked out from the health gauge alone, so it cannot see attacks, positions or openings.
- **Result picture.** An image of the result to paste into a chat. The app draws it itself; the paused moment of your video can be its background if you turn that on.
- **Compare both runs.** Open a quest in **Records** and choose **Compare** on a timed clear. You need two available videos for the same quest and weapon. If your personal best is missing, the app selects the fastest other available clear.

### Comparing splits

1. Open **Split comparison** and pause at an event such as the first knockdown on the left. Type a name and choose **Mark left**.
2. Find the same event on the right, pause and choose **Mark right** with the same name. Each button saves a local bookmark. You can rename existing bookmarks in Review.
3. Select a checkpoint in the table to line up both videos at that event. Use **Shift right video** to fine-tune playback or **Quest start** to reset the alignment.

**Total gap** compares elapsed time from each quest start. **Split gap** compares just the section since the last matching checkpoint. A negative gap means the left run is faster. The finish uses the recorded clear times. Estimated starts make intermediate times approximate. Use each name once per hunt and match events in the same order. A dash in the hits column means the health gauge was hard to read.

## Good to know

- **Backup.** Settings, **Save a backup** puts times, quests, notes and graphs in one file, without the videos. **Restore a backup** adds what is missing and changes nothing that is there. The app also keeps the last five days by itself in `%LOCALAPPDATA%\HuntRecorder\backups`, which does not help if the drive fails.
- **Reset settings.** At the bottom of Settings. Puts every choice back to default after asking. Recordings, saved videos, records, the recordings folder, both languages and your weapon stay.
- **Going back.** The version before the current one is kept. Settings, **Go back** switches to it, and the version you left is not installed again by itself.
- **Full screen.** Windows minimises a game in full screen mode when you switch to another window, and a minimised game gives no picture. Recording goes on when you return to it. In borderless window mode you can switch freely, and the popup is visible.
- **Videos from other recorders work too,** for example MP4 clips exported from Steam's game recorder. Use **Import a video**. They are analysed the same way and stay where they are.
- **Keep the HUD on.** Health is read from the gauge, and the result screen must be shown long enough to be seen (a second is enough).
- **Quest names in Traditional Chinese** need Windows' text recognition for that language. It is there if 繁體中文 is one of your Windows languages. Otherwise add it under Settings, Time & language, Language & region. Without it you name each quest once and it is recognised from then on.
- **Space.** Roughly 14 GB per hour at 1440p60 with the balanced setting. Settings has a smaller quality and can delete old videos by itself while keeping all times. It is off unless you turn it on.
- **Only the game.** By default the video holds just the game's window and the game's own sound. Discord, music and other windows stay out. If the game's own sound cannot be had, the video is silent and the app says so; it never switches to recording everything by itself. This needs Windows 11. On Windows 10, turn **Record only the game** off in Settings.
- **Languages.** The app is shown in English, 日本語 or 繁體中文, and reads game text in those languages (also 简体中文 and 한국어). Both are at the top of Settings.
- **Deleting.** Every recording and saved video has **Delete**, which moves the file to the Recycle Bin. Under Records you can delete a single run or a whole record; the videos stay.
- **Updates.** The app looks for a newer release of this GitHub project when it starts, when you open its window, and every six hours, and installs it by itself: right after you open the app, or while its window is closed. It never does so while the game runs or during a recording or analysis. The download is compared with GitHub's checksum, and the new version has to start correctly before it replaces the old one. **Check for updates** in Settings does all of it at once and shows each step; if a game is running or GitHub is still building the version, it installs as soon as it can. Settings can turn this off.
- **HDR.** Recordings are standard range. If colours look washed out, turn HDR off in the game while recording.
- **Rules for submitted runs.** The recording is one uncut file per game session, and **Make a clip** copies a part without re-encoding, from a moment before the quest starts to the end of the result screen.

## Staying on the safe side

**In short:** Hunt Recorder records your screen and sound, like any screen recorder. It never touches the game. Capcom has not approved it, though, so nobody can promise that there is no risk. This is not legal advice.

| What it does | What it never does |
|---|---|
| Records the picture and sound that Windows gives to any recorder | Open, read or change the game's program, memory or files |
| Checks which programs are running, and how big the game's window is | Get around the game's protection or touch its network traffic |
| Finds the hunts in its own video after you close the game | Help you during a hunt |
| Shows a small popup after you press the save key | Press keys, or draw inside the game |

When you press the save key, the app reads its own video while the game is still open. It never reads the game's files.

### Your own responsibility

Hunt Recorder is a free tool for recording your own gameplay and reviewing how it went. **You use it at your own risk.** You are responsible for following the game's terms, Capcom's rules and the law where you live.

As far as the law allows, the author is not responsible for account bans or suspensions, legal claims, videos that are taken down, or lost data. The full wording is in the [licence](LICENSE).

### Protect your account

1. **Quit the app before ranked time quests.** Capcom suspends accounts there for "cheating or external tools" and has not said what counts. You can record those quests with Steam's own recorder and use **Import a video** afterwards. The analysis is the same.
2. **Do not use mods, trainers or damage meters.** Capcom warns about mods and changed game data, and tools that read the game's memory may count as external tools.
3. **Want nothing on top of the game?** Turn off **Show a popup after pressing it** in Settings.

### Before you post a video

Watching your recordings yourself is fine. For anything you post, [Capcom's video policy](https://www.capcom.com/video-policy) applies. The main points, as of December 2026:

| Do | Do not |
|---|---|
| Add something of your own, such as voice, captions or explanation | Post raw footage as it is, unless the platform is made for sharing footage |
| Keep it free to watch. Ads on YouTube or Twitch are fine | Sell it or put it behind a paywall |
| Make clear that it is a fan video | Make it look official, or use Capcom's logos as your own |
| Warn about spoilers | Show leaked or unreleased content, or cheating tools |
| Keep the game's music with its footage | Post the music on its own |

**A saved hunt is raw footage** until you add something to it. Speedruns and Let's Plays are named as fine. Some game music belongs to others and can still get a video flagged. Beta tests can have rules of their own, so check their page first.

### Other people

- **Voice chat inside the game is recorded** with the game's sound. Get the OK of the people you talk to first. In many places it is against the law to record a private conversation without consent.
- **Discord stays out** while **Record only the game** is on. With it off, everything your PC plays is recorded.
- **Your microphone is off** unless you turn it on. You can also turn all sound off in Settings.

### Passing the app on

- Pass on the app exactly as it is, for free, with `LICENSE.txt` and `LICENSES.txt`.
- Do not change it, put Capcom names, logos or artwork on it, or ask money for it.

### Hunt challenges

In **Records**, choose **Set challenge** before a hunt. Select a clear, a streak, a faintless clear or a strict time goal, the number of qualifying clears, and the attempt limit. For example, aim for three solo Long Sword clears under 6:00 in ten attempts. You can start before recording your first clear.

New recorded hunts count in play order once analysed. Quest, weapon and optional solo filters apply. Solo requires a confirmed party size of one. A faintless goal requires a known faint count. A time goal requires a clear time. Use **Mark reset** for a matching abandoned attempt missing from Records, or **Undo last manual reset** to correct it. Expand **Attempts** to open a recorded hunt. The tracker uses current records, so editing a result or deleting a hunt updates the count. For streaks, failures, give-ups and manual resets break the sequence. Your longest streak stays on the board. Give-ups already count. A manual reset marked during a matching recorded attempt is ignored once that hunt is detected.

Wait for analysis to finish, then choose **End challenge** to save a snapshot of the goal, qualifying clears, attempts and manual reset count. Find it in **Records → Challenge history**. Later changes to your hunts leave that result intact. Choose **Retry** to edit the same goal and start with a fresh count. One challenge can run at a time.

## Keys

| In the game | |
|---|---|
| Ctrl+Shift+F8 | save this hunt, or the one just finished, as its own video |
| Ctrl+Shift+F9 | bookmark this moment |
| Ctrl+Shift+F10 | start or stop recording |

| While reviewing | |
|---|---|
| Space | play or pause |
| Left, Right | jump 5 seconds, 1 second with Shift |
| Comma, full stop | one frame back or forward |
| P, N | previous or next hunt |
| M | bookmark |

## If something goes wrong

- **The FFmpeg download is blocked.** Download `ffmpeg-release-essentials.zip` from https://www.gyan.dev/ffmpeg/builds/ in your browser, copy `ffmpeg.exe` and `ffprobe.exe` from its `bin` folder next to `HuntRecorder.exe`, and start the app again.
- **"The game shows no moving picture yet"**, or it is minimised. Go back into the game. Recording starts by itself.
- **The test recording fails.** Update the graphics driver. If it still fails, turn **Record only the game** off in Settings and set **What to capture** to **Whole screen**.
- **No sound.** Turn **Record only the game** off in Settings, then pick the headphones or speakers you actually use. Some controllers show up as a sound device of their own.
- **"The recording folder cannot be written to."** Windows Security's *Controlled folder access* may be blocking it. Allow `HuntRecorder.exe` and `ffmpeg.exe` there, or choose another folder.
- **Windows blocks the program.** It is not signed, so Windows does not know it. Do not switch your protection off for it. What to do depends on the message:
  - *"Windows protected your PC"*: choose **More info**, then **Run anyway**. If there is no such button, right-click the zip you downloaded, choose **Properties**, tick **Unblock**, and unzip it again.
  - *"Threat found"*, or the file disappears: this can be a false alarm, but do not restore the file on trust. Have it checked on virustotal.com, or build the program yourself as described below.
  - *An alert right after an update, or after turning on* **Open the app when Windows starts**: do not allow it. Turn that setting off again, and update by hand until it is cleared up.
  - *"Smart App Control blocked an app"*: it blocks every unsigned program Windows does not know, and has no exception for a single one. Turning it off lowers the protection of the whole PC, so that is your decision. With recent Windows 11 updates you can turn it on again afterwards.
  - *A firewall question*: not expected, because the app takes no connections from outside your PC. You can refuse it.
- **Anything else.** Settings, **Report a problem** shows a short technical report without your Windows user name, to copy, save or open as a filled-in GitHub issue. Nothing is sent until you submit it there. Issues are public.

## Where things are

- The app, if installed with the installer: `%LOCALAPPDATA%\Programs\Hunt Recorder`
- Recordings and clips: `Videos\Hunt Recorder`, or the folder you chose. Each recording keeps its results next to it.
- Settings, quest names, log, FFmpeg: `%LOCALAPPDATA%\HuntRecorder`
- To remove the app: quit it from the tray, then Windows Settings, Apps, **Hunt Recorder**, Uninstall. It asks whether the settings should go too, and never touches recordings or clips. If you used the zip, delete its folder and `%LOCALAPPDATA%\HuntRecorder`.

## Building it from the source

The source is here so that you can check what the app does and that the download matches it. The [licence](LICENSE) does not allow changing it without permission. The interface is already built. With Go 1.23 or later (https://go.dev/dl) one command makes the program, run in this folder:

```
go build -trimpath -ldflags "-H windowsgui" -o HuntRecorder.exe .
```

On macOS or Linux, put `GOOS=windows GOARCH=amd64` in front of it. A program you build on your own PC does not carry the "downloaded from the internet" mark, so SmartScreen does not ask about it.

For the interface and its tests, use Node.js 24.

```
cd ui
npm ci
npm run build
cd ..
```

After a change to the icon or the version number, run `go run ./tools/winres` before building. `go test ./...` runs the tests that need no game footage.

## One combined review

On Linux, install FFmpeg with ffprobe, Go and Node.js 24. Run `npm ci --prefix ui` and `bash tools/check.sh` from the repository root. The script builds the interface and version resources, checks TypeScript, runs the UI, media, Go and focused race tests, and cross-compiles the Windows app. The media tests generate temporary recordings. No personal videos are required.

For a single Windows play session, use this checklist.

1. Run **Auto setup** with the game closed. Verify the chosen encoder and sound result, then restart the app to check persistence.
2. Record a normal hunt and return to the title screen during another. Check live FPS, audio timing and the **Gave up** label after analysis.
3. Open **Recording health**. If a gap is listed, review its timestamp. Check the session totals and the challenge count.
4. Import a short clip that ends during a hunt. Open **Needs review**, watch the ending and confirm the outcome. Run **Analyse again** and verify the correction remains. Imported hunts stay out of recorded challenges.

The automated checks cover low disk space and damaged files. There is no need to fill a drive or interrupt a real recording to test those cases.

## Code signing policy

Releases are not signed yet. See the [code signing policy](CODE_SIGNING.md) for who builds and approves them.

## Privacy

There is no account, no upload and no tracking. The app goes online to download FFmpeg once and to ask GitHub for a newer version. Details are in the [code signing policy](CODE_SIGNING.md#privacy). Its window talks to the program over a private address that only works on your own PC.

## Licences

You may use the app for free and pass on unchanged copies. You may not modify it, or share modified versions, without written permission from the author. The full terms are in the [licence](LICENSE); they apply to version 1.8.3 and later. The source can be viewed so that anybody can check what the app does. It contains React (MIT), the Go runtime (BSD) and the Fira Sans typeface (SIL Open Font License). FFmpeg is a separate program under the GPL and is downloaded from its Windows distributor, not included here. Details are in `LICENSES.txt`.

Monster Hunter and Monster Hunter Wilds are trademarks of Capcom. This is a fan-made tool. It is not made, approved or supported by Capcom, and it contains no game files, artwork or sounds.

## Publishing a new version

1. Change `Version` in `internal/app/app.go`, run `go run ./tools/winres`, and push to `main`.
2. Publish a release on GitHub with the tag `v` plus that version, for example `v1.7.0`.

GitHub then builds the program (`.github/workflows/release.yml`) and attaches `HuntRecorder.zip`, which installed copies pick up, and a few minutes later `HuntRecorder-Setup.exe` for new players. The installer is made with Inno Setup on a Windows machine at GitHub, which also installs and removes it once in each language.

To try a version yourself first, tick **Set as a pre-release** when you publish. Only copies with **Get test versions first** turned on in Settings receive it. When it is fine, edit the release and untick the box, and everyone gets it.

The picture guides are made by `tools/guide/build.py`.
