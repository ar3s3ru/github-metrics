{
  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";

    devshell.url = "github:numtide/devshell";
    devshell.inputs.nixpkgs.follows = "nixpkgs";
  };

  outputs = { nixpkgs, flake-utils, devshell, ... }:
    flake-utils.lib.eachDefaultSystem
      (system:
        let
          overlays = [
            devshell.overlays.default
          ];

          pkgs = import nixpkgs {
            inherit system overlays;
            config.allowUnfree = true;
          };
        in
        {
          devShell = with pkgs; pkgs.devshell.mkShell {
            packages = [
              go_1_24
              delve
              gopls
              gotools
              go-outline
              gopkgs
              nil
              golangci-lint
              gci
            ];

            env = [
              # Provide binary paths for tooling through environment variables.
              {
                name = "GO_BIN_PATH";
                value = "${go}/bin/go";
              }
              {
                name = "GOPLS_PATH";
                value = "${gopls}/bin/gopls";
              }
              {
                name = "DLV_PATH";
                value = "${delve}/bin/dlv";
              }
            ];
          };
        }
      );
}
