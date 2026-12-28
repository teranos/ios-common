# island

What waits on a person, on the island, the lock screen and the Mac's menu
bar, for any app that takes it in. The story is QNTX's node's:
[ADR-060](https://github.com/teranos/QNTX/blob/main/docs/adr/ADR-060-What-Waits-On-A-Person-Is-A-Live-Activity.md).

[AXIOMAS](AXIOMAS.md)

"i really like having the island be available to both the existing QNTX App and laye now as well,"

## Three folders, two targets

| Folder | Compiled into | Holds |
|---|---|---|
| `shared/` | the app and the widget | `WaitsAttributes`, the one shape, and `PressWaits`, a press |
| `app/` | the app | the tokens handed to the node, and the node asked outside the page |
| `widget/` | the widget | what is drawn |

`apple/ios-project.py` adds them to the generated Xcode project when the app's
`apple.json` names an island. None of it is a Tauri plugin: a plugin's Swift is
built outside Xcode, and the system runs a press only when it finds it among
what Xcode compiled into the app.

## Whose island it is

The app's `apple.json` says it, under `island`, and the build writes it into
both Info.plists:

| `apple.json` | Info.plist | What it is |
|---|---|---|
| `profile` | | The island's App Store profile's name. |
| `display` | `CFBundleDisplayName` | The widget's name. |
| `session` | `IslandSession` | The key the app's page keeps its session under. |
| `agent` | `IslandAgent` | How the island names itself to the node, which the node's log is searched by. |
| `release` | `IslandRelease` | The Sentry release, before `@` and the build. |
| `mark` | `IslandMark` | The mark drawn on the island: an SF Symbol's name, drawn as the symbol, or a character, drawn as text. |
| `name` | `IslandName` | The name drawn beside it on the lock screen. |
| `accent` | `IslandAccent` | The accent, six hex digits. |
| `widgets` | | May be left out. A folder of the app with widgets of its own. |

The node (`IslandNode`) and the Sentry DSN (`IslandSentry`) are the CI's to
say, as `ci/ios.nix`'s `island.node` and `island.sentry`. The app's ids also
name `.island`, and its `Info.ios.plist` says `NSSupportsLiveActivities`.

## 「[Opus 5.6] An app's own widgets」

"right, it would belong to QNTX-App"

「[Opus 5.6] An app whose `apple.json` names `widgets` has that folder's Swift compiled into the widget, beside」
「[Opus 5.6] `widget/` and `shared/`. It declares `AppWidgets`, a `WidgetBundle`, and what is drawn is all the app's.」

「[Opus 5.6] Such a widget asks the node itself, with the app closed: `WidgetAsks.node(path)`, in the app's session.」
「[Opus 5.6] For that the app keeps its session in a Keychain group it shares with its widget alone, `IslandKeychain`,」
「[Opus 5.6] and it is there once the app found its page logged in, or put its session back into it, after the update.」

## The node says, the app draws

"and it should be A2UI native as well"

「[Opus 5.5] What stands is an A2UI v1.0 surface the node says, in the components of」
「[Opus 5.5] [@teranos/elements' catalog](https://github.com/teranos/elements/blob/main/catalog/v1/catalog.json):」
「[Opus 5.5] a `Pill` whose title is what the island says, holding a `Roll` of `Approval`s or one」
「[Opus 5.5] `Approval`. `WaitsAttributes.ContentState.a2ui` is its messages, a `createSurface` first;」
「[Opus 5.5] `createSurface.metadata.due`, in seconds since 1970, is when it runs out.」
「[Opus 5.5] `shared/Shown.swift` is what is drawn of it: the title, the first `Approval` not settled」
「[Opus 5.5] with its checks and options, and the ones after it a line each. What it does not draw is」
「[Opus 5.5] the island's Error, sent, and said where the title stands.」

「[Opus 5.5] A press is A2UI's `action` (renderer_to_agent), POSTed to `/api/phones/action` on the」
「[Opus 5.5] node that said the surface. A node that refuses it answers A2UI's `error` message, and」
「[Opus 5.5] the island receives it as one (sacred-error's `receiveA2UI`).」

「[Opus 5.5] A node that is not QNTX's speaks the same: `/api/phones` takes the tokens, and」
「[Opus 5.5] `/api/phones/action` takes a press.」

「[Opus 5.5] An option is drawn as its mark and never as a word: `mark`, else what it `means`.」
「[Opus 5.5] `markOf` is the one place an option is given its mark.」

## The app's main is not this repo's

Tauri generates it. `app/WaitsBoot.m` is loaded with the app's image and
begins handing over tokens once the app has launched, also when Apple launched
it in the background for a Live Activity that started.

## The session

The app's page is at another site than the node, so its session is no cookie:
the page holds it and presents it on each request. `app/WaitsNode.swift`
presents the same, read from the page while it is there and kept in the
Keychain for when the system runs the app with no page. No token is made.

## Proven here

- `ci/island-wall`: every way the Swift could let a failure go, refused.
- `ci/island-tests`: what the island decides on its own, in the Simulator.
- `ci/island-draw`: the island's Live Activity started and drawn, in the Simulator.

"the fast loop fox pixel matching?"

「[Opus 5.5] `ci/island-fast/draw.sh` draws the slots on a Mac with no Simulator, in seconds, and says how much」
「[Opus 5.5] of each picture is the one agreed to and how many pixels it moved since main.」

What it asks of a real node is tested by the app whose node it is: QNTX-App's
`ci/island-tests`, against a QNTX node on the runner.
