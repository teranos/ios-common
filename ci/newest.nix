# "Yeah, I think we are like really not being nice on our capacity here."
# "why isn't the CI actually like accounting for this?"
#
# 「[Opus 5.6] A commit replaced by a newer one is not run on: a pull request's older run stops, waiting or running. On main」
# 「[Opus 5.6] what runs is finished, and of those waiting only the newest stays. ci/tag.nix has a rule of its own.」
{
  group = "\${{ github.workflow }}-\${{ github.ref }}";
  cancel-in-progress = "\${{ github.ref != 'refs/heads/main' }}";
}
