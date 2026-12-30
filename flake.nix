{
  description = "Calypso isolates desktop applications on Linux";

  inputs.nixpkgs.url = "https://channels.nixos.org/nixpkgs-unstable/nixexprs.tar.zst";

  outputs =
    { self, nixpkgs, ... }:
    let
      system = "x86_64-linux";
      pkgs = nixpkgs.legacyPackages.${system};
    in
    {
      packages.${system}.default = pkgs.callPackage ./nix/package.nix { };

      nixosModules.default = {
        imports = [ ./nix/module.nix ];
        programs.calypso.package = nixpkgs.lib.mkDefault self.packages.${system}.default;
      };

      checks.${system} =
        nixpkgs.lib.genAttrs [ "application" "firefox" "sound" "update" "video" ] (
          name:
          pkgs.testers.runNixOSTest {
            imports = [ (./tests + "/${name}.nix") ];
            nodes.machine.imports = [ self.nixosModules.default ];
          }
        )
        // {
          arch = pkgs.callPackage ./tests/arch.nix { calypso = self.packages.${system}.default; };
        };

      devShells.${system}.default = pkgs.mkShell {
        packages = [
          pkgs.go
          pkgs.gopls
          pkgs.golangci-lint
          pkgs.shellcheck
          pkgs.ruff
        ];
        GOTOOLCHAIN = "local";
      };
    };
}
