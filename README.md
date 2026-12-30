# Citizen Blueprint Studio

A small Star Citizen companion that edits in-game text, adds tags to item names, adds blueprint and mission info to missions, and keeps track of the blueprints you own by reading the game log and syncing with [SCMDB](https://scmdb.net).

## Use

Download `citizen-blueprint-studio.exe` from the [Releases page](https://github.com/Psychoboy/citizen-blueprint-studio/releases) and run it. There is nothing to install. It stays in the system tray and opens its page in your browser. The version is shown next to the name at the top of the page, and when you point at the tray icon. Closing the page leaves the app running; use Quit in the tray menu to stop it.

The file is not signed, so Windows may warn about an unknown publisher. `SHA256SUMS.txt` on the Releases page lets you check your download. For Linux, see [Linux (untested)](#linux-untested).

On first start it looks for installed games. If yours is not found, add its location under Other places to look for games, save, and choose Find games. You can also choose Add channel and enter the folder that contains `Data.p4k`. Check reads the game's original text and missions and shows how many it found.

### Adding tags and mission info

Item tags and mission info are on from the start. Choose Apply to game to put them in the game, then restart the game if it is running.

The Game text page sets what is added:

- **Item name tags:** type a format such as `{name} [{class}-{size}-{grade}]`, or pick one. Short labels changes `MIL` to `M`, for example. An item keeps its normal name when the game does not say what is needed for the tag.
- **Mission info:** switch each part on or off. `[BP]` in a title means every version of the mission gives a blueprint. `[BP?]` means only some versions do, or it depends on chance. The mission text then says which versions give one, by name, place or reputation, if the game files tell them apart.

### Your blueprints

Keep the app running while you play. It reads the game log and ticks each blueprint you receive. On first start it also reads the old logs in `logbackups`, and later it catches up on anything it missed while closed.

The Blueprints page lists names it is not sure about, so you can tick the right one. You can tick or untick anything yourself, and a blueprint you untick stays that way. Read all logs again starts over and ticks everything found in the logs.

To find what you still need, choose Missing next to the search. You can also filter by type, manufacturer and mission, and combine all of them. For a mission, pick a title from the list or type part of one. `...` in a title is a part the game fills in, such as a place or a name.

**Crafting:** Recipe on a blueprint shows the craft time, the parts, how much of which material each needs, and how the quality of that material changes the item. A material that needs a minimum quality says so. Choose a material in the filters to see what uses it, for example together with Owned.

The missions button on a blueprint lists the missions that can give it, with the place, chance, difficulty, cooldown and reputation, and how many of that mission's blueprints you are missing. "No mission found" means the game files do not link it to a mission.

Old logs may not go back to your first blueprint. Import from Smart Citizen adds the ones it knows about. It only adds, Smart Citizen's own data is not changed, and you do not need Smart Citizen afterwards.

**Backup or another PC:** Save as JSON or Save as CSV writes your owned blueprints to your downloads. Import file reads them back. It also takes the JSON and CSV files of Smart Citizen and SCMDB (on SCMDB, use Export JSON on your profile). Importing only adds and never removes. Names that match more than one blueprint, or none, are listed for you.

Owned blueprints are marked `[Owned]` in mission text, and a mission shows `[BP Complete]` when you own all of its blueprints. Choose Apply to game after changing the list yourself.

### Missions

The Missions page lists the missions in the game with who offers them, their type and star system. Filter by those, or choose With missing blueprints and sort by Most missing blueprints to see what is worth running next. Details shows the difficulty, cooldown, reputation, expected time, entry fee, whether it is illegal or cannot be shared, the mission text, every blueprint it can give, and item rewards such as scrip or the ships Wikelo trades. You can also search for a reward by name.

The two pages are linked: a mission title in a blueprint's list opens that mission, and Show next to a blueprint in a mission opens the blueprint. Missions with the same title are shown as one. Pay is not listed, because the game works it out itself, and neither are missions from the older mission system.

### Syncing with SCMDB

The app never needs your SCMDB login. Your own SCMDB page talks to the app, so it must be open and signed in. If it is closed or signed out, nothing breaks, and it catches up the next time you open it.

**From SCMDB to the app:** on the SCMDB page of the app, choose Create link and copy it. On scmdb.net, open your profile, add a sink under Sync Sinks, paste the link and tick Blueprints. Treat the link like a password.

**From the app to SCMDB:** tick Send blueprints from the game log, then switch on Watcher on the SCMDB page. It sends blueprints from the current game session. It cannot run together with the SCMDB Log Watcher program, and it does not send missions or timers.

**Older blueprints:** Save import file on the SCMDB page writes the ones SCMDB does not have. Save for SCMDB on the Blueprints page writes all you own, for example for a new SCMDB account, and is there only for LIVE and HOTFIX. Neither includes the starter blueprints, which SCMDB adds by itself. To load either file on SCMDB, open the Watcher panel, choose Import past session history, and confirm.

Your browser may ask whether scmdb.net may reach apps or devices on your network. Sync works only if you allow it.

Removing a blueprint on one side never removes it on the other. The app's SCMDB page lists the differences. Only LIVE and HOTFIX sync.

### Staying up to date

After you have applied once, the app helps to keep the game text current. Both options are on the Config page:

- **Update the game text when a blueprint comes in from the game log or SCMDB:** happens by itself. If you have other changes that are not applied yet, nothing is updated until you apply them.
- **Ask to update when the game text is out of date:** for example after a game update, or when you forgot to apply. A window asks, and nothing changes unless you choose Yes. It waits until the game is closed.

The game reads its text when it starts, so new marks show after a restart.

LIVE and HOTFIX share one list. A channel set to keep a separate blueprint list has its own.

### Editing text

1. On the Strings page, search by name or text and click the text you want to change.
2. Type your change. It saves by itself. Undo, or an empty box, brings back the text from before.
3. Change as many as you like, then choose Apply to game. Restart the game if it is running.

See changes lists everything Apply would change.

Keep `~mission(...)` parts, which the game fills in, and close every tag such as `<EM4>`. The app warns you if something is missing.

Your own changes always win over tags and mission info. A mission text you edit yourself no longer gets new info, until you undo the edit.

Text that another program such as Smart Citizen added is kept, except where this app adds its own. To remove it, choose See changes, then Remove it. The app asks every time and never remembers that choice. If that program writes the file again later, apply your edits again.

Applying writes `data\Localization\<language>\global.ini` and, if needed, the `g_language` line in `user.cfg`. The previous language file is backed up first. The app keeps the oldest backup and the five newest. Backups also has a button that returns the game to its built-in text.

### Seeing what it does

The Log page shows what the app has done since it started: blueprints found, game text updates, SCMDB messages and problems. It reads the log file only while you have that page on screen.

### Linux (untested)

There is a Linux build for 64-bit Intel and AMD PCs, but nobody has tested it with the game running under Wine or Proton yet. Please [report](https://github.com/Psychoboy/citizen-blueprint-studio/issues) what works and what does not.

Download `citizen-blueprint-studio-linux` from the Releases page, then:

```
chmod +x citizen-blueprint-studio-linux
./citizen-blueprint-studio-linux
```

It looks for the game in the Wine folders `~/Games/star-citizen` and `~/.wine`. For any other place, choose Add channel on the Config page and enter the folder that contains `Data.p4k`.

What is different from Windows:

- There is no tray icon. Open `http://127.0.0.1:17423` to get the page back, and press Ctrl+C in the terminal to stop the app.
- It does not ask to update when the game text is out of date, so choose Apply to game yourself. Updates when a blueprint comes in still happen by themselves.
- Import from Smart Citizen does not work. Use Import file with a file saved from Smart Citizen or SCMDB.
- Settings are in `~/.config/Citizen Blueprint Studio/config.json`.

### Options

| Option | Effect |
|---|---|
| `-background` | Start without opening the page |
| `-check` | Read the text and missions of every channel, then exit |
| `-config <file>` | Use another settings file |

On Windows, settings are in `%AppData%\Citizen Blueprint Studio\config.json`, with a log beside them. Cached game text is in the data folder shown on the Config page.

## Build

Needs Git and [Go](https://go.dev/dl/), at least the version named in `go.mod`. No C compiler is needed.

```
git clone https://github.com/Psychoboy/citizen-blueprint-studio.git
cd citizen-blueprint-studio
go test ./...
```

- **On Windows:** `go build -trimpath -ldflags "-s -w -H=windowsgui" -o citizen-blueprint-studio.exe .`
- **On Linux:** `go build -trimpath -ldflags "-s -w" -o citizen-blueprint-studio-linux .`
- **Both at once, from Linux or WSL:** `./build.sh` writes them to `dist/`.

Every push to `main` and every pull request is tested and built by GitHub Actions, which keeps the executables on the run's page. To publish a release, push a version tag:

```
git tag v1.0.0
git push origin v1.0.0
```

`build.sh` puts the version in the executables: the tag for a release, otherwise the last tag, the number of commits since and the commit, such as `v1.0.0-3-g1a2b3c4`. Set `VERSION` to use another.

A tag with a hyphen, such as `v1.1.0-beta1`, becomes a pre-release.

## Disclaimer

This is an unofficial fan project. It is not affiliated with Cloud Imperium Games, SCMDB or Smart Citizen.

## License

[MIT](LICENSE)
