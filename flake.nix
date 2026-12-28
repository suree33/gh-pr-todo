{
  description = "GitHub CLI extension that extracts TODO-style comments from pull request diffs";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { self, nixpkgs }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      packages = forAllSystems (
        pkgs:
        let
          version = (builtins.fromJSON (builtins.readFile ./.release-please-manifest.json)).".";
        in
        {
          default = pkgs.buildGoModule {
            pname = "gh-pr-todo";
            inherit version;
            src = self;
            vendorHash = "sha256-nEf8/Uig+iThg+IPjedRumoA0b/n0MIVGUBVEI/Y0mw=";
            env.CGO_ENABLED = "0";
            ldflags = [
              "-s"
              "-w"
            ];
            meta = {
              description = "GitHub CLI extension that extracts TODO-style comments from pull request diffs";
              homepage = "https://github.com/Suree33/gh-pr-todo";
              license = pkgs.lib.licenses.mit;
              mainProgram = "gh-pr-todo";
            };
          };
        }
      );
    };
}
