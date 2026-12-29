# Building Ikemen GO

Ikemen GO links against **FFmpeg** (background video: VP8/VP9/Opus/Vorbis in WebM/Matroska), **libxmp** (module music: MOD/XM/S3M/IT, etc.), and **SDL2** (windowing, input, and game controller support via go-sdl2).
All three must be available as development packages via **pkg-config** (`libav*`, `libxmp`, and `sdl2`).
`build/build.sh` **auto-detects your OS** and, by default, **auto-builds a decoder-only libvpx and minimal FFmpeg**
(same config as CI). You don't need system FFmpeg dev packages unless you prefer them.

## Go version requirement

Ikemen GO requires **Go 1.27 or newer** (`go.mod` declares `go 1.27.0`; CI builds with 1.27.x).

> **Distro Go packages are usually too old.** Ubuntu 24.04's `golang-go` is 1.22
> and Debian 12's is 1.19. Install an official toolchain from
> <https://go.dev/dl/> (or a channel that tracks upstream, e.g. `snap install go
> --classic`) rather than `apt install golang-go`.

## What the builds require at runtime

See [README.md](./README.md#system-requirements) for the user-facing table.

- **Windows 10 / macOS 13** are Go 1.27's own minimums. `releases.yml` pins the
  macOS deployment target to 13.0 so it does not follow the runner's SDK.
- **Linux glibc 2.35** comes from `libavutil` (`hypot@GLIBC_2.35`).
  `build/glibc_compat.h` remaps glibc 2.38's `__isoc23_*` and `fmod` aliases, and
  release builds set `BUILD_SDL2=yes` so SDL2 is not taken from the runner
  (Ubuntu's needs 2.38). The workflow prints the measured floor of every shipped
  ELF; check the build log rather than assuming.

Local builds use system SDL2 (`BUILD_SDL2` defaults to `no`), so they match your
distro. The floors above apply to the published archives.

---

## Windows (MSYS2 / UCRT64)

### Dependencies
Install MSYS2 from https://www.msys2.org and open **MSYS2 UCRT64**, then:
```bash
pacman -Syu --noconfirm
pacman -S --noconfirm \
  git make diffutils mingw-w64-ucrt-x86_64-pkg-config \
  mingw-w64-ucrt-x86_64-go mingw-w64-ucrt-x86_64-toolchain \
  mingw-w64-ucrt-x86_64-nasm \
  mingw-w64-ucrt-x86_64-tools mingw-w64-ucrt-x86_64-libxmp \
  mingw-w64-ucrt-x86_64-SDL2
```

> On MSYS2 we auto-fix "trimmed" Go by setting `GOROOT=/ucrt64/lib/go` if needed.

> **Coming from MINGW64?** MSYS2 deprecated it and is removing its packages.
> Install the packages above and build from the UCRT64 shell. `build.sh` rebuilds
> its cached libs on the first run.

### Build (Ikemen_GO.exe)

```bash
git clone https://github.com/ikemen-engine/Ikemen-GO.git
cd Ikemen-GO
# build.sh (matches CI default)
./build/build.sh Win64
# or make
make Ikemen_GO.exe
```

32-bit Windows is not supported.

### Run (Windows)

```bash
./Ikemen_GO.exe
```

### Use system FFmpeg instead (optional)

Install `mingw-w64-ucrt-x86_64-ffmpeg`, then:

```bash
BUILD_FFMPEG=no ./build/build.sh Win64
```

---

## Linux

### Dependencies (Debian/Ubuntu)

Install Go 1.27+ from <https://go.dev/dl/> (see "Go version requirement" above),
then the C toolchain and libraries:

```bash
sudo apt update && sudo apt install -y \
  git pkg-config make nasm yasm build-essential \
  libxmp-dev libsdl2-dev
```

### Build x86-64 (Ikemen_GO_Linux)

```bash
git clone https://github.com/ikemen-engine/Ikemen-GO.git
cd Ikemen-GO
# build.sh (matches CI default)
./build/build.sh Linux
# or make
make Ikemen_GO_Linux
```

### Build ARM64 on an ARM host (Ikemen_GO_LinuxARM)

> On an **ARM64 (aarch64) machine**, the same dependencies apply.

```bash
# build.sh
./build/build.sh LinuxARM
# or make
make Ikemen_GO_LinuxARM
```

> Cross-compiling x86→ARM with CGO/FFmpeg requires an ARM cross toolchain and is not covered here.

### Run (Linux)

```bash
./Ikemen_GO_Linux        # x86-64
./Ikemen_GO_LinuxARM     # ARM64
# If you need a GL fallback on some drivers:
MESA_GL_VERSION_OVERRIDE=2.1 ./Ikemen_GO_Linux
```

You can also double-click **`build/Ikemen_GO.command`** on Linux.

### Use system FFmpeg instead (optional)

```bash
sudo apt install -y ffmpeg libavcodec-dev libavformat-dev libavutil-dev libswscale-dev libswresample-dev libavfilter-dev
BUILD_FFMPEG=no ./build/build.sh Linux      # or LinuxARM
```

---

## macOS (Apple Silicon by default; Intel supported)

### Dependencies (Homebrew)

```bash
brew update && brew install git go pkg-config nasm libxmp sdl2 molten-vk
# Optional: brew install yasm
```

### Build (Apple Silicon default)

```bash
git clone https://github.com/ikemen-engine/Ikemen-GO.git
cd Ikemen-GO
# build.sh (matches CI default)
./build/build.sh MacOSARM
# or make
make Ikemen_GO_MacOSARM
```

### Build (Intel)

```bash
./build/build.sh MacOS
# or
make Ikemen_GO_MacOS
```

### App bundle (optional)

```bash
make appbundle BINNAME=bin/Ikemen_GO_MacOSARM   # or BINNAME=bin/Ikemen_GO_MacOS
open I.K.E.M.E.N-Go.app
```

You can also double-click **`build/Ikemen_GO.command`**; it starts the bundle or the binary.

### Run (raw binary)

```bash
./bin/Ikemen_GO_MacOSARM   # Apple Silicon
./bin/Ikemen_GO_MacOS      # Intel
```

### Use system FFmpeg instead (optional)

```bash
brew install ffmpeg
BUILD_FFMPEG=no ./build/build.sh MacOSARM   # or MacOS
```

---

## Android (APK via Docker)

This builds the engine **and** produces a ready-to-install **APK** inside Docker. No Android Studio required.

### Requirements

* Docker (Docker Desktop on Windows/macOS, or Docker Engine on Linux)

### Build (from repo root)

#### Option A: one-liner helper script

```bash
./build/build_android.sh
```

This script wraps the docker compose commands and runs the Android build inside the container.

### Option B: run Docker Compose directly

```bash
docker compose -f build/docker/android/docker-compose.yml build
docker compose -f build/docker/android/docker-compose.yml run --rm android-build
```

### Outputs

After a successful run, these will exist in your repo:

* `bin/ikemen-go.apk` (the APK)
* `bin/libmain.so` and `bin/libmain.h` (engine shared library + header)
* `lib/*.so` (Android runtime dependencies: SDL2, FFmpeg libs, libxmp, etc.)
* `build/android-apk/ikemen-droid` (cloned Android wrapper project)

### Configuration knobs (optional)

You can override build metadata and wrapper source:

```bash
APP_VERSION=my-build APP_BUILDTIME=2026.01.13 \
ANDROID_APK_REPO=https://github.com/Jesuszilla/ikemen-droid.git \
ANDROID_APK_REF=main \
docker compose -f build/docker/android/docker-compose.yml run --rm android-build
```

To skip APK packaging (only build `.so` + deps):

```bash
BUILD_ANDROID_APK=0 docker compose -f build/docker/android/docker-compose.yml run --rm android-build
```

### Customizing the Android wrapper (package name, manifest, icons, etc.)

The APK is built from the `ikemen-droid` wrapper project, which is cloned into:
`build/android-apk/ikemen-droid`

If you need changes in that wrapper, fork it and point the build to your fork via:
`ANDROID_APK_REPO` and `ANDROID_APK_REF` (shown above).

---

## iOS / iPadOS (IPA, macOS only)

This builds the engine **and** produces an unsigned **IPA** from the
[ikemen-ios](https://github.com/Jesuszilla/ikemen-ios) Xcode wrapper.

### Requirements

* macOS with Xcode 26 or newer
* Go 1.27+ and Homebrew: `brew install pkg-config git nasm`

All other dependencies (FFmpeg, libxmp, SDL2, MoltenVK) are built or downloaded for the device automatically.

### Build (from repo root)

```bash
./build/build.sh iOS
# or
make ios-ipa
```

### Outputs

* `bin/ikemen-go.ipa` (unsigned IPA, see [Running](./README.md#running))
* `bin/libikemen.a` and `bin/libikemen.h` (engine static library + header)
* `build/ios-app/ikemen-ios` (cloned wrapper project, ready to open in Xcode)

To run it straight from Xcode instead, open `build/ios-app/ikemen-ios/I.K.E.M.E.N-Go.xcodeproj`,
choose your team under *Signing & Capabilities*, and press Run with your device connected.
Simulator builds are not supported.

### Customizing the iOS wrapper

Same as Android: fork `ikemen-ios` and point the build to it with `IOS_APP_REPO` and
`IOS_APP_REF`, or set `IOS_WRAPPER_DIR` to use an existing local checkout in place.

---

## Web (WebAssembly)

Use the same Go toolchain as the native builds, plus Bash, Git and Python 3.
The browser build uses WebGL 2 and Web Audio, so it skips the native SDL,
FFmpeg and libxmp dependencies.

Run both commands from the repository root.

```bash
./build/build.sh Web
python3 bin/Ikemen_GO-Web/serve.py 8080
```

Open <http://127.0.0.1:8080/>. The development server listens only on the local machine.

The first build clones [Ikemen-GO-Screenpack](https://github.com/ikemen-engine/Ikemen-GO-Screenpack)
under `build/screenpack` and combines its runtime files with the engine's
`data`, `external` and `font` directories. Subsequent builds reuse that checkout.
Set `SCREENPACK_DIR` to use a different checkout.

To package your own game, pass its directory as the second argument or set
`CONTENT_DIR`. Supply a complete game with the directory layout of a desktop
installation, including the scripts, fonts, motif, characters and stages.
The packager includes `chars`, `data`, `external`, `font`, `modules`, `music`,
`sound`, `stages` and `video`. Use a clean copy of those directories.

Both screenpacks and complete games can supply `resources/defaultConfig.ini`
to override the built-in defaults. The packager skips other files in
`resources` and leaves out the player's `save` directory.

```bash
./build/build.sh Web /path/to/game
```

Publish the contents of `bin/Ikemen_GO-Web/` except `serve.py` on a static HTTPS server.
Keep `ikemen.wasm` and the matching `wasm_exec.js` together. Serve the WASM
file as `application/wasm`. HTTP byte ranges let the browser fetch characters
and stages on demand. Hosts without range support send the full `content.zip`
before startup. Browser use requires WebAssembly, WebGL 2, Web Audio and
`DecompressionStream` with `deflate-raw` support.

### Local WebRTC Quick VS (experimental)

Use a separate checkout of [GGPO #4](https://github.com/ikemen-engine/ggpo/pull/4)
at commit `be5d1da4680ccc8f9b9fe9e29eced8c3c2216cc1`. It exposes a different
transport API. Put both checkouts next to each other on the same drive.
Go records the relative path of the GGPO checkout in the WebAssembly file.
The optional build uses a temporary module file under
`bin/webnet` and leaves the engine's regular GGPO dependency in place.

```bash
GGPO_WEBRTC_DIR=/path/to/ggpo ./build/build.sh Web
cd bin/Ikemen_GO-WebRTC
./lobby -port 8080
```

Use `lobby.exe` on Windows. Open the printed loopback URL in two browsers on
the same computer. Both players need the stock screenpack, the accompanying
Quick VS script and rollback enabled. Use **Host match** in one browser and
enter the room code in the other. Both sides use player-one controls.
**Return to lobby** reloads the page for a fresh room.

For automatic pairing, CPU practice and chat, use the separate
[temporary invite host](#temporary-invite-experiment) below.

To try Quick VS in two tabs without the lobby process, run
`python3 serve.py 8081` from `bin/Ikemen_GO-WebRTC` and open
<http://127.0.0.1:8081/tabs.html> in a desktop browser. Choose **Open player 2**
and **Start match**. Keep both tabs open and one visible. Either tab accepts
both sets of keys. Choose **Rematch** to open a fresh room in the same tabs.

The tabs use BroadcastChannel for local pairing, display timing and shared
keyboard controls. The engine handshake and rollback packets use the two
WebRTC channels. The demo requires the same browser profile and origin.
It uses the stock game, with no player saves or custom ZIPs. It does not
connect separate devices or require a public signaling service.

The six-letter room code only works with the same mounted game files.
The lobby uses file paths, sizes and ZIP checksums, including any installed
game overlay. It ignores the save directory. If a room cannot be found,
check the code and use **Reset to default game** on both sides or load the
same game files. This check covers accidental content differences. It
does not authenticate a peer or compare engine binaries.

This helper serves the local test package and the GGPO signaling handler.
It has no authentication or relay service. Keep it on loopback with trusted
players. The ordinary Web build does not need this server.

To check the package, run `node build/wasm/netplay/smoke.cjs` from the
repository root with `playwright-core` and its Chromium browser installed
(tested with Playwright 1.58.2). The test starts its own loopback server,
delays input during a match, compares both players' checksums and results,
then checks that both players can leave and play again in a new room.
To include the mismatch check, run
`node build/wasm/netplay/smoke.cjs bin/Ikemen_GO-WebRTC /path/to/changed.zip`.
Use a trusted ZIP that changes a game file, such as a character's starting
life. The test restores the default files and joins the original room.

---

## Assets required to run (desktop builds)

Place these folders **next to the executable or app bundle**:
`data`, `external`, `font`, and a screenpack (see our Elecbyte screenpack repo).
The release CI bundles these automatically.

---

## Notes & licensing

* The minimal FFmpeg we build matches CI: shared libs (static on iOS, where apps cannot ship their own dylibs); `file` protocol; Matroska/WebM demuxers;
  libvpx VP8/VP9 decoders (including WebM alpha), Opus/Vorbis decoders, and parsers; no FFmpeg CLI tools.
* FFmpeg is used under **LGPL v2.1**; releases attach the corresponding source snapshot.
* libvpx is statically linked into FFmpeg and used under its BSD-style license.
* Ikemen GO sources are MIT; bundled screenpack assets have their own licenses.

---

## Troubleshooting

* **Missing tools**: re-run the dependency commands for your OS/arch.
* **FFmpeg link errors**: use the default `build.sh` (auto-builds FFmpeg), or install system FFmpeg dev packages and run with `BUILD_FFMPEG=no`.
* **libxmp not found**: install libxmp-dev (Linux), libxmp (macOS/Homebrew), or the MSYS2 package mingw-w64-ucrt-x86_64-libxmp on Windows.
* **SDL2 not found / pkg-config errors**: if you see an error mentioning that the sdl2 package is missing from the pkg-config search path, install SDL2 development files.
* **Windows DLLs**: verify `.\lib\*.dll` exists (local build places FFmpeg DLLs there).
* **Linux GL compatibility**: try `MESA_GL_VERSION_OVERRIDE=2.1` for a fallback.

### Temporary invite experiment

Build the separate WebRTC game above with GGPO be5d1da. The invite host
uses that build's game files and the same GGPO signaling service.
Set `GGPO_WEBRTC_DIR` to the absolute path to the same GGPO checkout.
Run the following from the engine root in Bash with Go, Python 3 and npm.
The QR library is packaged locally. The browser sends no invitations to
a QR service. For Windows, use `"$out/invite.exe"` as the output path.

```bash
netplay="$PWD/build/wasm/netplay"
out="$PWD/bin/Ikemen_GO-WebRTC"
host_files=("$netplay"/{invite,roster,room,tournament,watch,chat,host,bridge,queue,duel,studio}.go)
go -C "$GGPO_WEBRTC_DIR" test -mod=readonly "${host_files[@]}" "$netplay"/*_test.go
go -C "$GGPO_WEBRTC_DIR" build -mod=readonly -trimpath -o "$out/invite" "${host_files[@]}"
npm ci --prefix "$netplay" --ignore-scripts
python3 "$netplay/prepare.py" "$out"
cd "$out"
./invite -interactive
```

Include the appropriate game and dependency credits in NOTICES.txt before
sharing any build. Choose **1** for two browsers on this PC or **2** to
start a temporary [Cloudflare Quick Tunnel](https://developers.cloudflare.com/tunnel/get-started/quick-tunnels/).
Install cloudflared separately for the internet option. The host checks
the landing page before printing two links. A new public address may take
several minutes to work. Leave the window open. The host waits up to 18
minutes and shows progress once a minute. Restarting assigns a different
address and starts the wait again. Open the organiser link
yourself and share only the player link. Use one profile per player.
Anyone with the full link can join. The host accepts up to 32 browser
sessions. Each host has its own queue. Keep the window open and press
Enter to stop. The game runs on a random loopback port in both modes.
Use a fresh build directory for this host. The packaging script adds the
engine size and checksum to the loader. Run it again after rebuilding.

During a match, choose **Fullscreen** to use the whole display where
supported. The game keeps its 4:3 proportions. Wide screens use the
side margins for controls. On a 4:3 fullscreen view, move the pointer
or tap above the pads to bring back the controls. Use the gamepad
button to hide or show touch controls.

For a portable Windows host, put `build/wasm/netplay/Host.cmd` at the
top of an empty directory, alongside `Add content.cmd` and `Choose-Zips.ps1`. Put `invite.exe` in `bin/` and only the
following prepared files in `game/`. Keep saves and launcher state out
of the package.

```text
bridge.js  challenge.js  chat.js  content.zip  enter.html  enter.js
find.css  find.html  find.js  fs-shim.js  ikemen.wasm  ikemen.wasm.gz
ikemen.svg  invite-card.js  LICENCE.txt  loader.js  main.js  NOTICES.txt
room.css  room.js  tabs.css  touch.js  tournament.js  version.txt  wasm_exec.js  watch.js
```

Use `Studio.cmd` beside `Host.cmd`, or run `./invite -interactive -studio`,
to preview a tournament on one PC. Use one profile per player. Open
the **local broadcast view** in a clean window or an OBS Browser Source
at 1280 × 720. Clear **Custom CSS** in OBS. The viewer supplies its own
styles and blocks injected styles. Use only the printed localhost URL
for capture. The launcher, organiser and player windows contain private
links.

The separate view displays tournament positions under aliases, the
schedule, confirmed scores and connection status. Anyone on this PC
with that URL can view the scoreboard. The silent picture appears only
when both fighters allow spectators. Check custom content for personal
details before sharing a picture. The view has no room controls or chat
and does not start a stream. Close the host to end the preview.

Run `Host.cmd` in the extracted folder. Each person can start a separate
session. Players who want to face each other must join the same invitation.

Both players choose **Fight**. The first waiting player becomes the host.
Choose **Wait** to stay in the queue or **Practise vs CPU** for a warm-up.
Practice starts automatically after 45 seconds unless you select **Wait**.
During practice, **Fight now** accepts a new challenger and starts a fresh
match at full health. **Keep practising** closes the open challenge.
Session standings count only human matches with matching reports.
Wins earn three points and draws earn one. Scores expire with the session.
Match chat and game traffic use a direct WebRTC connection if
both players can connect, or a paired WebSocket through the host otherwise.
Direct play can reveal IP addresses to the other player. The relay can see
traffic and may add latency. This experiment is intended for trusted players.

The host exits after two hours. For a scripted local test, use `-preview`.
For a manual internet test, omit both flags and pass the exact assigned
HTTPS Quick Tunnel origin on standard input after connecting the tunnel to
the printed loopback address. Keep the first window open. Never expose
the development server or its game picker.

### Room content

Use **Add content.cmd** or copy trusted ZIPs into `Add-ons` beside
`Host.cmd`. Restart the host after changing the contents. The launcher lists
the resulting roster before you choose a connection. Guests can download
the game files, so only share content you have permission to redistribute.
Remove unwanted ZIPs before starting. The original game archive stays intact.

Use `chars/guest/guest.def` and its dependencies or `stages/arena.def` with
the matching stage resources. Standard single-fighter ZIPs with a top-level
definition are also accepted. Keep file names and case consistent. The host
allows up to 256 MiB of additional uncompressed resources and rejects
overlapping paths. It checks required sprites and animations, but a complete
compatibility test still requires playing the character or stage.

### Change a Quick Match fighter

The host window shows two separate links. Open the organiser link on a
trusted device to choose the stage, round length and wins required. Keep
that link private. Share the **player** link. Both **Copy invite** and **QR** use the player link.
Local invitations only work on the host PC. Players can join the same room from separate
browser profiles or devices. Each player enters a name, picks their fighter
and chooses **Fight**. The practice opponent only affects CPU play. Both
players receive the same locked matchup. The game fetches the selected
fighters and stage before each browser signals that it is ready.

### Test a fight room

On Windows with Chrome and `playwright-core` installed, run
`node build/wasm/netplay/room-smoke.cjs /path/to/Ikemen-Quick-Match`.
This starts a temporary loopback host with the stock roster and three
separate browser profiles. It checks the player invitation, tournament
pairing, live picture, chat, confirmed results and return to the lobby.

Use the host and browser files from the same revision. Add `--timing` to
switch away from the player sharing the game and check that the match and
spectator video keep advancing. Add `--relay` to simulate a browser without
WebRTC and verify that the other player switches to the relay. The two
options can be combined. These checks use Chrome on loopback.

Use `--recovery` to cancel while a fighter loads and immediately rematch.
The test also drops one result request and one reply, then checks that
both clients confirm a single result. The host waits up to 30 seconds for
the second report. A missing or mismatched report leaves the fixture on
hold for the organiser.

Use `--quick` to test two quick matches instead of a tournament. The test
disconnects a viewer and drops a rematch reply. It checks that both
clients receive the same reservation and only the two games score.

For quick play, finish a player match. Once the result is confirmed,
choose **Rematch** on both devices within 20 seconds. This starts a fresh
match with the same players, fighters and rules. **Cancel rematch** or
**Back to lobby** ends the offer. Tournaments use their schedule instead.

For a manual test, start with **Organise a tournament**, open registration
and enter from two profiles. Enable **Allow spectators** in both. Start
the tournament and ready both players. Use **Watch** in a third profile.
Each player browser runs the game. When both agree to share, player one
sends a silent 480 × 360 game view to the host while spectators are present.
Only one picture is encoded at a time. Local sessions target up to 30 fps.
Internet sessions target up to 18 fps and use a smaller upload budget.
When the publishing browser reports data saver mode the limit is 10 fps.
If the video connection drops, the viewer retries the same match.
Choose **Stop watching** to cancel. Leaving a fight ends the match.
Slow viewers skip frames. Room messages and video go through the host.

During a match, use **Leave match**. Check that no win is awarded. The
organiser can retry the fixture or explicitly award a walkover. Results
are for friendly play and rely on the two players’ reports. A tournament
lasts at most as long as the two-hour room. For a larger group, use short
rounds or single elimination.
