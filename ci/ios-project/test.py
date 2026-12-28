#!/usr/bin/env python3
"""「[Opus 5.6] What ios-project.py writes of an app with an island, with widgets of its own and without, for a template and」
「[Opus 5.6] profiles that are made up.」

    ci/ios-project/test.py [<where to leave the projects>]
"""
import base64
import importlib.util
import json
import os
import plistlib
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
LEAVES = Path(sys.argv.pop(1)).resolve() if len(sys.argv) > 1 else None
APP = "org.example.app"
GROUP = "TEAM." + APP + ".session"
TEMPLATE = """name: app
options:
  bundleIdPrefix: org.example
  deploymentTarget:
    iOS: 14.0
targets:
  app_iOS:
    type: application
    platform: iOS
    sources:
      - path: Sources
      - path: LaunchScreen.storyboard
    info:
      path: app_iOS/Info.plist
      properties:
        LSRequiresIPhoneOS: true
    entitlements:
      path: app_iOS/app_iOS.entitlements
    settings:
      base:
        ENABLE_BITCODE: false
      PRODUCT_BUNDLE_IDENTIFIER: """ + APP + """
    dependencies:
      - sdk: WebKit.framework
"""


def profile(name, of, shares=("TEAM.*",), **more):
    return base64.b64encode(plistlib.dumps({
        "Name": name, "UUID": name.replace(" ", "-"),
        "Entitlements": {"application-identifier": "TEAM." + of, "keychain-access-groups": list(shares), **more},
    })).decode()


class Project(unittest.TestCase):
    def written(self, island_shares=("TEAM.*",), **widgets):
        with tempfile.TemporaryDirectory() as made:
            made = Path(made).resolve()
            at = made / "gen/apple"
            for folder in ("gen/apple/app_iOS", "gen/apple/Sources", "own", "home"):
                (made / folder).mkdir(parents=True)
            (at / "LaunchScreen.storyboard").write_text("")
            (at / "project.yml").write_text(TEMPLATE)
            (at / "app_iOS/app_iOS.entitlements").write_bytes(plistlib.dumps({}))
            (made / "tauri.conf.json").write_text(json.dumps({"identifier": APP}))
            (made / "apple.json").write_text(json.dumps({"island": {
                "profile": "example island", "display": "Example", "session": "example.session", "agent": "example-waits",
                "release": "example-island", "mark": "•", "name": "example", "accent": "7dba8a", **widgets}}))
            says = {
                "HOME": str(made / "home"), "APPLE_DEVELOPMENT_TEAM": "TEAM", "PROVISIONING_PROFILE": "example",
                "IOS_MOBILE_PROVISION": profile("example", APP, **{"aps-environment": "production"}),
                "IOS_ISLAND_MOBILE_PROVISION": profile("example island", APP + ".island", island_shares),
                "ISLAND": str(ROOT / "island"), "ISLAND_NODE": "https://node.example.org",
                "ISLAND_SENTRY_DSN": "https://key@sentry.example.org/1",
            }
            before, stood = dict(os.environ), os.getcwd()
            os.environ.update(says)
            os.chdir(made)
            try:
                spec = importlib.util.spec_from_file_location("ios_project", ROOT / "apple/ios-project.py")
                project = importlib.util.module_from_spec(spec)
                spec.loader.exec_module(project)
                # 「[Opus 5.6] Apple signs a profile, and a made up one is signed by nobody.」
                project.read_profile = lambda held, named: plistlib.loads(base64.b64decode(held))
                project.main(str(at / "project.yml"))
            finally:
                os.chdir(stood)
                os.environ.clear()
                os.environ.update(before)
            said = (at / "project.yml").read_text()
            if LEAVES:
                (LEAVES / (self._testMethodName + ".yml")).write_text(said)
            return said.replace(str(made), "")

    def test_an_app_that_names_no_widgets_has_none(self):
        said = self.written()
        for none in ("IslandKeychain", "ISLAND_WIDGETS", "keychain-access-groups", "IslandWidget.entitlements"):
            self.assertNotIn(none, said)

    def test_an_apps_own_widgets_are_built_in_and_share_its_session(self):
        app, widget = self.written(widgets="own").split("  IslandWidget:\n")
        self.assertIn('        "keychain-access-groups": ["TEAM.' + APP + '", "' + GROUP + '"]\n', app)
        self.assertIn('        IslandKeychain: "' + GROUP + '"\n', app)
        self.assertIn('      - path: "/own"\n', widget)
        self.assertIn('        SWIFT_ACTIVE_COMPILATION_CONDITIONS: "$(inherited) ISLAND_WIDGETS"\n', widget)
        self.assertIn('        keychain-access-groups: ["' + GROUP + '"]\n', widget)
        for said in ('IslandKeychain: "' + GROUP + '"', 'IslandNode: "https://node.example.org"',
                     'IslandSession: "example.session"', 'IslandAgent: "example-waits"'):
            self.assertIn("        " + said + "\n", widget)

    def test_a_profile_that_does_not_share_is_refused(self):
        with self.assertRaises(SystemExit) as refused:
            self.written(island_shares=("TEAM." + APP + ".island",), widgets="own")
        self.assertIn("does not let the island into the Keychain group " + GROUP, str(refused.exception))

    def test_a_folder_that_is_not_there_is_refused(self):
        with self.assertRaises(SystemExit) as refused:
            self.written(widgets="elsewhere")
        self.assertIn("'elsewhere', which is no folder here", str(refused.exception))


if __name__ == "__main__":
    unittest.main(warnings="ignore", buffer=True)
