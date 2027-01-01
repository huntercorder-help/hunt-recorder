Hunt Recorder 1.9.6

Records Monster Hunter Wilds whenever it runs, then finds every hunt in the
video: quest, clear time, faints, hits taken and personal bests.


Start

The guide with pictures is in this folder, in English, Japanese and Traditional
Chinese.

1. If you unzipped this folder, put it somewhere permanent, for example in
   Documents.
2. Double-click HuntRecorder.exe. If Windows says "Windows protected your PC",
   choose "More info", then "Run anyway". It asks because the app is not signed.
3. Follow the three steps on screen: download FFmpeg (about 110 MB, once),
   record a five-second test, pick your weapon.

Then leave it next to the clock and start the game. Recording begins and ends
with the game. The hunts are analysed after you quit.

You need Windows 10 (version 2004 or later) or Windows 11.


If something goes wrong

- Windows blocks the program: it is not signed, so Windows does not know it.
  "Windows protected your PC" has "More info", then "Run anyway". For any other
  message, ask the person who gave you the app. Do not switch your protection
  off for it.
- Nothing is recorded: go into the game. In full screen mode Windows minimises
  it when you switch to another window. Borderless window mode avoids that.
- The test recording fails: update the graphics driver. If it still fails, turn
  "Record only the game" off in Settings and set "What to capture" to "Whole
  screen".
- No sound: turn "Record only the game" off in Settings, then pick the
  headphones or speakers you actually use.
- A quest name or time is wrong: open the hunt and correct it there.
- A new version causes trouble: Settings, "Go back".
- Anything else: Settings, "Report a problem" makes a short technical report
  that you can copy, or open as a filled-in issue on GitHub. Nothing is sent
  until you submit it there.


Keep a hunt you are happy with

- In the game: press Ctrl+Shift+F8 when the result is on screen. A few
  seconds later the hunt is its own video on the timeline, while the game
  stays open. Its ending is added by itself.
- Later: open the hunt and choose "Save this hunt".
- The videos are in the Clips folder inside your recordings folder.


Good to know

- The app only films the screen. It never opens the game's program, memory or
  files, adds nothing to the game and never presses anything. The small
  popup after the save key is a window of its own and can be turned off.
- It records only the game's window and sound (Windows 11). Voice chat inside
  the game is part of that, so get the OK of the people you talk to there.
- If you post videos, follow https://www.capcom.com/video-policy: add something
  of your own such as voice or captions, keep them free to watch, do not make
  them look official, and post nothing unreleased.
- Capcom warns about "external tools" in ranked time quests without saying what
  counts. The most careful way is to quit this app before those.
- Recordings are in Videos\Hunt Recorder. Settings, quest names and FFmpeg are
  in %LOCALAPPDATA%\HuntRecorder.
- New versions install by themselves, never while the game runs. Settings can
  turn that off.
- Open the app before you play, or turn on "Open the app when Windows starts" in
  Settings. It is off unless you do.
- To remove the app, quit it from its icon next to the clock, then use Windows
  Settings, Apps, Hunt Recorder. If you unzipped it instead, delete this folder
  and the one above. Your recordings stay.
- Settings, "Save a backup" keeps your times and records in one file.

The zip of this app also holds the complete source code and a longer guide
(source\README.md).

This is a fan-made tool. It is not made, approved or supported by Capcom, and
it contains no game files, artwork or sounds. Monster Hunter Wilds is a
trademark of Capcom.

You use this app at your own risk. It is a free tool for recording your own
gameplay and reviewing how it went. You are responsible for following the
game's terms, Capcom's rules and the law where you live. As far as the law
allows, the author is not responsible for account bans or suspensions, legal
claims, videos that are taken down, or lost data.

You may use this app for free and pass on unchanged copies. You may not modify
it, or share modified versions, without written permission from the author. The
full terms are in LICENSE.txt. They apply to version 1.8.3 and later. Software
by others in the app keeps its own licence, listed in LICENSES.txt.
