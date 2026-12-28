# The ci workflow, emitted to .github/workflows/ci.yml and never edited by hand:
#   nix eval --json --file ci/ci.nix | jq . > .github/workflows/ci.yml
{
  name = "ci";
  on = {
    # 「[Opus 5.6] A branch's commit is run by its pull request; run on its push too, each was run twice.」
    push.branches = [ "main" ];
    pull_request = { };
  };
  concurrency = import ./newest.nix;
  jobs = {
    # The sheet builds for a phone with every warning denied, the scripts
    # parse, the template evaluates, and every workflow is what its nix says.
    sheet = {
      runs-on = "macos-latest";
      steps = [
        { uses = "actions/checkout@v5"; }
        {
          uses = "dtolnay/rust-toolchain@stable";
          "with" = {
            targets = "aarch64-apple-ios";
            components = "clippy,llvm-tools";
          };
        }
        { uses = "cachix/install-nix-action@v31"; }
        {
          name = "The sheet answers for every warning";
          working-directory = "sheet";
          run = "cargo clippy --target aarch64-apple-ios -- -D warnings";
        }
        {
          name = "The scripts parse";
          run = ''
            python3 -m py_compile apple/*.py
            sh -n apple/upload.sh
          '';
        }
        {
          name = "An app's own widgets are built in, and share its session";
          run = "python3 ci/ios-project/test.py";
        }
        {
          name = "The template evaluates, with an island and without";
          run = ''
            nix eval --impure --json --expr 'import ./ci/ios.nix { tag = "v0"; profile = "p"; }' > /dev/null
            nix eval --impure --json --expr 'import ./ci/ios.nix { tag = "v0"; profile = "p"; island = { node = "https://n"; sentry = "https://s"; }; }' > /dev/null
          '';
        }
        {
          name = "Every workflow is what its nix says";
          # ci/ios.nix is the template, a function, and no workflow of this repo's.
          run = ''
            for f in ci/*.nix; do
              [ "$f" = ci/ios.nix ] && continue
              [ "$f" = ci/xcode.nix ] && continue
              [ "$f" = ci/newest.nix ] && continue
              nix eval --json --file "$f" | jq . | diff - ".github/workflows/$(basename "$f" .nix).yml"
            done
          '';
        }
      ];
    };
    # "here is the shape, the contract of what is on the boundary and people will care about when using the rns"
    # 「[Fable 5.2] buf checks proto/rns: it builds, lints, is formatted, and breaks no caller of main's.」
    # 「[Fable 5.2] rns/ is what proto/rns generates, and nothing else: generated again here, it is the same.」
    rns = {
      runs-on = "ubuntu-latest";
      steps = [
        { uses = "actions/checkout@v5"; }
        {
          uses = "actions/setup-go@v6";
          "with".go-version-file = "rns/go.mod";
        }
        {
          uses = "bufbuild/buf-action@v1";
          "with" = {
            version = "1.76.0";
            lint = true;
            format = true;
            push = false;
            pr_comment = false;
          };
        }
        {
          working-directory = "rns";
          run = ''
            go generate ./...
            git diff --exit-code -- .
            test -z "$(git status --porcelain -- .)"
            go vet ./...
          '';
        }
      ];
    };
    # "the service should own this."
    # 「[Fable 5.2] remote-notification-service keeps what proto/rns promises of it: one test a promise, named after it.」
    service = {
      runs-on = "ubuntu-latest";
      steps = [
        { uses = "actions/checkout@v5"; }
        {
          uses = "actions/setup-go@v6";
          "with".go-version-file = "remote-notification-service/go.mod";
        }
        {
          working-directory = "remote-notification-service";
          run = ''
            test -z "$(gofmt -l .)"
            go vet ./...
            go test ./...
          '';
        }
      ];
    };
    # "Designed for use by agents."
    # 「[Fable 5.2] activity's messages are generated from proto/rns by buf as it is built. Its tests pass and it」
    # 「[Fable 5.2] builds, on its pinned compiler.」
    activity = {
      runs-on = "ubuntu-latest";
      steps = [
        { uses = "actions/checkout@v5"; }
        { uses = "cachix/install-nix-action@v31"; }
        {
          working-directory = "activity";
          run = "nix develop -c sh -c 'dub test && dub build'";
        }
      ];
    };
  };
}
