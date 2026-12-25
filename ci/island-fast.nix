# 「[Opus 5.6] The island's slots drawn in the iPhone Simulator. .github/workflows/island-fast.yml is emitted from this and is」
# 「[Opus 5.6] never edited by hand:」
#
#   「[Opus 5.6] nix eval --json --file ci/island-fast.nix | jq . > .github/workflows/island-fast.yml」
#
# "the fast loop fox pixel matching?"
#
# 「[Opus 5.6] The pictures are the run's artifact island-fast: the Home Screen widget is drawn nowhere else.」
let
  paths = [ "island/**" "ci/island-fast/**" "ci/island-draw/App/**" "ci/island-fast.nix" ".github/workflows/island-fast.yml" ];
in
{
  name = "Island fast";

  on = {
    pull_request = { inherit paths; };
    workflow_dispatch = null;
  };

  jobs.fast = {
    name = "The island's slots, drawn in the iPhone Simulator";
    runs-on = (import ./xcode.nix).image;
    timeout-minutes = 20;
    steps = [
      { uses = "actions/checkout@v5"; }
      (import ./xcode.nix).step
      (import ./xcode.nix).boot
      {
        name = "Draw them";
        run = "bash ci/island-fast/sim.sh";
      }
      {
        "if" = "always()";
        uses = "actions/upload-artifact@v4";
        "with" = {
          name = "island-fast";
          path = "ci/island-fast/seen";
        };
      }
    ];
  };
}
