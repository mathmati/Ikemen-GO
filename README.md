# Ikemen GO in the browser

[**Host a Quick Match**](#host-a-quick-match) · [Play Quick VS in two tabs](https://mathmati.github.io/Ikemen-GO/quick-vs/) · [Play the main demo](https://mathmati.github.io/Ikemen-GO/) · [Try the stock game](https://mathmati.github.io/Ikemen-GO/test/a68a829/) · [Review the WebAssembly port](https://github.com/ikemen-engine/Ikemen-GO/pull/4310)

This is my browser development branch. [PR #4310](https://github.com/ikemen-engine/Ikemen-GO/pull/4310) covers the offline WebAssembly port. The netplay tests here build on [ValorZard’s WebRTC work for GGPO](https://github.com/ikemen-engine/ggpo/pull/4) and are separate from that PR.

## Host a Quick Match

[**Download Fight Rooms for Windows x64**](https://github.com/mathmati/Ikemen-GO/releases/download/quick-match-v0.2.0-test.1/Ikemen-GO-Fight-Rooms-Windows.zip) · [Release notes and checksum](https://github.com/mathmati/Ikemen-GO/releases/tag/quick-match-v0.2.0-test.1) · [Build from source](BUILDING.md#temporary-invite-experiment) · [Original two-player test](https://github.com/mathmati/Ikemen-GO/releases/tag/quick-match-v0.1.0-test.1)

Only the host needs the Windows kit. Everyone else joins in a browser. I played the earlier two-player build between my Android phone and PC. This test adds shared rosters, tournaments, live viewing and room chat.

**Testing the latest changes?** The Windows download is test 2. [Build the host from this branch](BUILDING.md#temporary-invite-experiment) to try the new match loading screen, faster relay fallback and fixes for slow fights and spectator video when switching tabs.

1. Extract the whole ZIP and run **Host.cmd**. The test build is unsigned. Choose **1** for separate browser profiles on this PC. For a phone or another computer, install [cloudflared](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/downloads/) on the host and choose **2**.
2. Open the **organiser link** yourself. Keep it private. Use **Copy invite** or **QR** inside the room to share the player link with trusted friends. You can save the QR as a PNG. The code shown on this page opens the download page.
3. Pick a name and fighter. Choose **Fight** on both devices. The first player can **Wait** or **Practise vs CPU**, then accept a challenger for a fresh round. Use touch controls or the arrow keys and Z X C / A S D. Keep the game visible.
4. Choose **Back to lobby** after each match. Keep the host PC awake. Press Enter in its host window to stop the room.

<p>
  <a href="https://github.com/mathmati/Ikemen-GO/releases/tag/quick-match-v0.2.0-test.1"><img src="showcase/host-kit.png" width="27%" alt="Scan for the public host kit download"></a>
  <img src="showcase/challenger.png" width="23%" alt="A challenger arrives during CPU practice">
  <img src="showcase/direct-play.png" width="23%" alt="Direct play with touch controls">
</p>

### Play with your own roster

Before opening the host, use **Add content.cmd** or copy trusted character and stage ZIPs into `Add-ons`. Everyone receives the same game. Only share content you have permission to distribute. Check each addition in **Play CPU** first. See [room content](BUILDING.md#room-content) for layouts and limits.

### Run a tournament

The organiser sets the stage, seconds per round and wins required. Choose **Organise a tournament** to open registration. Each of the 2–8 competitors selects **Enter tournament**, including the organiser if playing. Start the tournament and choose **Ready to fight** when your pairing comes up.

* **Round robin** awards three points for a win and one for a draw. Tied leaders play a knockout.
* **Single elimination** advances the winner. Draws are replayed.
* **Spectators** can choose **Watch** if both players tick **Allow spectators** before starting. The silent view shows just the game. Up to eight spectators can watch a fight.
* **Room chat** includes everyone in the lobby. Match chat is between the fighters. Use quick replies or hide messages. The organiser can mute a player, remove a browser session or clear the chat. Someone with the invite can return in a new profile.

Both browsers must agree on the result. The organiser can retry an interrupted game or award a walkover. Close the tournament to resume quick play. Scores and messages expire with the room.

**Keep invitations and QR images private.** Anyone with the full player link can join and download the room content. Internet mode uses a temporary Cloudflare Quick Tunnel for up to two hours. Direct play can reveal players’ IP addresses to each other. The host carries room chat and spectator video and can see game and match chat traffic on relay connections.

I’d like to hear how this runs on different devices and networks. Please include the browsers, **Direct** or **Relay** label and whether the results agreed. Hide invitations, QR codes, network addresses and private messages in screenshots.

## Offline browser demos

The main demo starts on Beginner and has seven fighter slots. The stock game uses the official screenpack and default difficulty. Both support touch, keyboard and gamepad controls.

## Local Quick VS

[**Open Quick VS**](https://mathmati.github.io/Ikemen-GO/quick-vs/) in desktop Chrome and choose **Open player 2**. Keep both tabs in the same browser profile on one computer. Select **Start match** in either tab. Keep one tab visible and use both sets of keys there.

| Player | Move | Attack |
| --- | --- | --- |
| P1 | Arrow keys | Z X C or A S D |
| P2 | I J K L | F G H or R T Y |

Choose **Rematch** for another round or **Leave match** to disconnect.

![Two browser players in a Quick VS match on Stage 0](showcase/fight.png)

Each tab runs its own copy of Ikemen GO. The tabs pair locally, then use WebRTC to exchange game data through GGPO. This experiment builds on the [GGPO WebRTC work](https://github.com/ikemen-engine/ggpo/pull/4).

In a Chrome test, I held outgoing packets for 120 ms during an input change. This delayed 35 packets. Both players finished the fight with the same result. All 3,253 recorded checksums matched. Player one won on time with 974 life to player two’s 848. I started a rematch and used **Leave match** to check that both sides disconnected.

<details>
<summary>See the two-tab controls and match result</summary>

![Quick VS lobby with two sets of keyboard controls](showcase/lobby.png)

![Player one wins the rollback test](showcase/result.png)

</details>

Quick VS uses the bundled Kung Fu Man characters and Stage 0. There’s no public matchmaking or cross-device play. The [two-browser build](BUILDING.md#local-webrtc-quick-vs-experimental) uses a helper on the same computer and checks the game files before pairing.

[Quick VS source at 15ea1db](https://github.com/mathmati/Ikemen-GO/tree/15ea1db47a4a8072d8067563f45ebe23baf4cc80) · [Changes since the offline port](https://github.com/mathmati/Ikemen-GO/compare/a68a8291285e98d8b7dfaf2e84c760a0d7bc53f4...15ea1db47a4a8072d8067563f45ebe23baf4cc80) · [Build locally](BUILDING.md#local-webrtc-quick-vs-experimental)

## Other experiments

These are independent of the [offline port](https://github.com/ikemen-engine/Ikemen-GO/pull/4310). They use earlier engine revisions and need to be checked against the version that lands upstream.

| Area | Work to review |
| --- | --- |
| Input | [Compatibility with the proposed input changes](https://github.com/mathmati/Ikemen-GO/tree/web-option-input-4171) |
| Audio | [FLAC](https://github.com/mathmati/Ikemen-GO/tree/web-option-flac) and [tracker playback](https://github.com/mathmati/Ikemen-GO/tree/web-option-tracker) |
| Graphics | [Directional shadows for 3D models](https://github.com/mathmati/Ikemen-GO/tree/web-option-model-shadows) |
| Testing | [Mobile browser checks](https://github.com/mathmati/Ikemen-GO/tree/web-option-mobile-checks) and [native checks](https://github.com/mathmati/Ikemen-GO/tree/web-option-native-checks) |
| Maintenance | [Go vet cleanup](https://github.com/mathmati/Ikemen-GO/tree/maintenance-go-vet) |

[Ikemen GO](https://github.com/ikemen-engine/Ikemen-GO) and [GGPO](https://github.com/ikemen-engine/ggpo) are community projects. The browser demonstrations are free for noncommercial use. Screenshots feature Kung Fu Man by Elecbyte and the [official screenpack](https://github.com/ikemen-engine/Ikemen-GO-Screenpack). [Credits and licences](https://mathmati.github.io/Ikemen-GO/quick-vs/NOTICES.txt)

---

## About the engine

<p align="center">
  <a href="https://ikemen-engine.github.io/">
    <img src="https://github.com/user-attachments/assets/0dcd7ae1-5c9d-44e1-aa32-9ec4b9ed3952" style="width: 699px; alt="IKEMEN GO Logo"/>
  </a>
</p>

Ikemen GO is an open source fighting game engine that supports resources from the [M.U.G.E.N](https://en.wikipedia.org/wiki/Mugen_(game_engine)) engine, written in Google’s programming language, [Go](https://go.dev/). It is a complete rewrite of a prior engine known simply as Ikemen.

## Features
Ikemen GO aims for backwards-compatibility on par with M.U.G.E.N version 1.1 Beta, while simultaneously expanding on its features in a variety of ways.

This does not mean bug-for-bug emulation. Behavior may intentionally differ when matching M.U.G.E.N would mean preserving bugs, quirks, or unnecessarily limiting the engine.

Refer to [our wiki](https://github.com/ikemen-engine/Ikemen-GO/wiki) to see a comprehensive list of new features that have been added in Ikemen GO.

## Installing
Ready-to-use builds are available in the [releases section](https://github.com/ikemen-engine/Ikemen-GO/releases). Stable releases use tags such as `v1.0.0`, while release candidates use tags such as `v1.0.0-rc.1` and are marked as pre-releases. [Nightly builds](https://github.com/ikemen-engine/Ikemen-GO/releases/tag/nightly) are updated after each commit to `develop` and may be less stable.

### System requirements
| Platform | Minimum |
|---|---|
| Windows | Windows 10 (64-bit) |
| macOS | macOS 13 Ventura (Apple Silicon) |
| Linux | x86-64 with glibc 2.35+, e.g. Ubuntu 22.04, Debian 12, Fedora 36 |
| Android | Android 13 (API 33, arm64) |
| iOS / iPadOS | iOS 17 (arm64 device; no simulator) |

A GPU supporting OpenGL 3.3, OpenGL ES 3.2 or Vulkan is required.

> Windows 7/8 and 32-bit Windows are no longer supported; use an older release if
> you need them. Intel macOS builds are not currently published.

## Running
Download the ZIP archive that matches your operating system and extract its contents to your preferred location.

On Windows, double-click `Ikemen_GO.exe`.
On macOS or Linux, double-click `Ikemen_GO.command`.
On Android, install `ikemen-go.apk` from the Android archive.
On iOS / iPadOS, sideload `Ikemen_GO-<version>-ios.ipa` with [AltStore](https://altstore.io/) / [SideStore](https://sidestore.io/) (for updates, add the `altstore-source.json` link from the same release as a source) or [Sideloadly](https://sideloadly.io/), which sign it with your Apple ID. Free Apple IDs require refreshing the app every 7 days. Jailbroken and [TrollStore](https://github.com/opa334/TrollStore) devices can install it directly.

## Developing
These instructions are for those interested in developing the Ikemen GO engine itself. Instructions for creating custom stages, fonts, characters and other resources can be found in the community forum.

### Building
For setup and platform-specific steps, see [BUILDING.md](./BUILDING.md).
It covers Windows, Linux, macOS, Android, iOS, and the [WebAssembly browser build](./BUILDING.md#web-webassembly).

### Debugging
In order to run the compiled Ikemen GO executable, you will need to download the [engine dependencies](https://github.com/ikemen-engine/Ikemen-GO-Screenpack) and unpack them into the Ikemen-GO source directory. After that, you can use [Goland](https://www.jetbrains.com/go/) or [Visual Studio Code](https://code.visualstudio.com/) to debug.

## Troubleshooting
If you run into any issues with Ikemen Go, you can report it on our [issue tracker](https://github.com/ikemen-engine/Ikemen-GO/issues). It is recommend to read [this page](https://github.com/ikemen-engine/Ikemen-GO/blob/develop/CONTRIBUTING.md) before submitting a bug report.

## References
- [The original reposity of Ikemen GO.](https://osdn.net/users/supersuehiro/pf/ikemen_go/) This project was forked from this repository due to its original author seemingly abandoning the project.

- [The default motif bundled with the engine.](https://github.com/ikemen-engine/Ikemen-GO-Screenpack) Note that this motif is licensed under CC-BY 3 rather than Ikemen GO's source, which is MIT.

## Name
"Ikemen" is an acronym of:

**い**つまでも **完**成しない **永**遠に **未**完成 **エン**ジン  
**I**tsu made mo **K**ansei shinai **E**ien ni **M**ikansei **EN**gine

## License
Ikemen GO engine is under the MIT License.
Bundled screenpack assets are under Creative Commons licenses.
See [LICENCE.txt](LICENCE.txt) for more details.
This program dynamically links FFmpeg (LGPL v2.1); the iOS build links it statically, and the full source of the engine and the iOS app is public so it can be relinked.

The exact corresponding source for the FFmpeg build is provided on the [release page](https://github.com/ikemen-engine/Ikemen-GO/releases/latest) as `src_ffmpeg.tar.gz`. You may rebuild this application against a modified FFmpeg.
