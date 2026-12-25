"""「[Opus 5.5] The island's Swift as the Mac compiles it: sources.py <island/> <where>.」

「[Opus 5.5] The Mac has no ActivityKit, so its import goes and StandIn.swift stands in for it. Axioma.swift is」
「[Opus 5.5] taken up to the widget that hands its slots to the system, and Slots.swift, which draws the same」
「[Opus 5.5] slots, is put after it in one file: the slots are private to theirs.」
"""

import pathlib
import sys

island, where = map(pathlib.Path, sys.argv[1:])


def until(text, mark, path):
    if text.count(mark) != 1:
        raise SystemExit(f"{path} says {mark!r} {text.count(mark)} times, and once is asked")
    return text[: text.index(mark)]


def put(path, text):
    (where / path.name).write_text(text.replace("import ActivityKit\n", ""))


for path in [*(island / "shared").glob("*.swift"), island / "widget/WaitsNode.swift"]:
    put(path, path.read_text())

axioma = island / "widget/Axioma.swift"
slots = until(axioma.read_text(), "@available(iOS 17.2, *)\nstruct WaitsLiveActivity: Widget", axioma)
put(axioma, slots + (pathlib.Path(__file__).parent / "Slots.swift").read_text())

widget = island / "widget/IslandWidget.swift"
put(widget, until(widget.read_text(), "@main\n", widget))
