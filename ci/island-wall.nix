# The island's wall. .github/workflows/island-wall.yml is emitted from this and
# is never edited by hand:
#
#   nix eval --json --file ci/island-wall.nix | jq . > .github/workflows/island-wall.yml
#
# "we can also keep it at full compliance for this critical piece of infrastructure"
#
# Every way the island's Swift could let a failure go is refused, read from
# its syntax (ci/island-wall). A pull request that brings one in is not merged.
{
  name = "Island wall";

  on = {
    pull_request.paths = [ "island/**" "ci/island-wall/**" "ci/island-wall.nix" ".github/workflows/island-wall.yml" ];
    push = {
      branches = [ "main" ];
      paths = [ "island/**" "ci/island-wall/**" ];
    };
    workflow_dispatch = null;
  };

  concurrency = import ./newest.nix;

  jobs.wall = {
    name = "The island lets no failure go";
    runs-on = (import ./xcode.nix).image;
    timeout-minutes = 30;
    steps = [
      { uses = "actions/checkout@v5"; }
      (import ./xcode.nix).step
      {
        name = "Build the wall";
        working-directory = "ci/island-wall";
        run = "swift build -c release";
      }
      {
        # A wall that refuses nothing proves nothing: it is run first on a file
        # holding every way it refuses, and must refuse each of them.
        name = "The wall refuses every way it is to refuse";
        working-directory = "ci/island-wall";
        run = ''
          set +e
          .build/release/island-wall refused > refused.txt
          status=$?
          set -e
          cat refused.txt
          test "$status" -eq 1
          tail -1 refused.txt | grep -q -F "1 files read, 17 refused"
        '';
      }
      {
        # "It want it to not budge not change , it will be rhia shape forever"
        # 「[Fable 5.2, Opus 5.6] The one file that lays the island out (AXIOMAS.md), and an approval's, held to the character:」
        # 「[Fable 5.2] a change to it fails here until this line is changed with it, in the open.」
        name = "The axioma is the one agreed to";
        run = ''
          shasum -a 256 island/widget/Axioma.swift island/shared/ApprovalDrawn.swift
          echo "f9c2fc66c468e0866add17c72faa3a54b5df7f97181dba96939a57432f2c2bc3  island/widget/Axioma.swift" | shasum -a 256 -c -
          echo "db33a1ab1f46bea801d2a016cd801449b13fa1217d41868ed0232d981838cfc5  island/shared/ApprovalDrawn.swift" | shasum -a 256 -c -
        '';
      }
      {
        name = "Read the island's Swift";
        working-directory = "ci/island-wall";
        run = ".build/release/island-wall ../../island";
      }
    ];
  };
}
