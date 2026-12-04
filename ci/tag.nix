# 「[Opus 5.5] What main is, tagged. .github/workflows/tag.yml is emitted from this and is」
# 「[Opus 5.5] never edited by hand:」
#
#   「[Opus 5.5] nix eval --json --file ci/tag.nix | jq . > .github/workflows/tag.yml」
#
# "This is broken"
# "I should not have to do this"
#
# 「[Opus 5.5] Every merge to main is the next patch tag, so what laye takes is never waiting on a」
# 「[Opus 5.5] person to push one: its message is the merged pull request's title, as the tags before it」
# 「[Opus 5.5] were. A commit already tagged is not tagged again.」
{
  name = "Tag";

  on.push.branches = [ "main" ];

  permissions = {
    contents = "write";
    pull-requests = "read";
  };

  concurrency = {
    group = "tag";
    cancel-in-progress = false;
  };

  jobs.tag = {
    name = "main is the next tag";
    runs-on = "ubuntu-latest";
    timeout-minutes = 5;
    steps = [
      {
        uses = "actions/checkout@v5";
        "with".fetch-depth = 0;
      }
      {
        name = "Tag main";
        env.GH_TOKEN = "\${{ github.token }}";
        run = ''
          set -euo pipefail
          git config user.name "github-actions[bot]"
          git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
          last=$(git tag --list 'v*' --sort=-v:refname | head -1)
          # 「[Opus 5.5] Every merge on main since the newest tag, oldest first: a run waiting behind another is」
          # 「[Opus 5.5] dropped by GitHub when a newer one arrives, so the run that does go tags what it skipped.」
          for sha in $(git rev-list --reverse --first-parent "$last..HEAD"); do
            if git tag --points-at "$sha" | grep -q '^v'; then
              continue
            fi
            IFS=. read -r major minor patch <<< "''${last#v}"
            next="v$major.$minor.$((patch + 1))"
            # 「[Opus 5.5] The merged pull request's title; a merge commit's own message only names the branch.」
            title=$(gh api "repos/$GITHUB_REPOSITORY/commits/$sha/pulls" --jq '.[0].title // empty' || true)
            [ -n "$title" ] || title=$(git log -1 --format=%s "$sha^2" 2>/dev/null || true)
            [ -n "$title" ] || title=$(git log -1 --format=%s "$sha")
            git tag -a "$next" -m "$next: $title" "$sha"
            git push origin "$next"
            echo "$next on $(git rev-parse --short "$sha"): $title"
            last=$next
          done
        '';
      }
    ];
  };
}
