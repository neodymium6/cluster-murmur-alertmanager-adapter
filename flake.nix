{
  description = "Narrow Alertmanager adapter for Cluster Murmur external events";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
      pkgsFor = forAllSystems (system: import nixpkgs { inherit system; });
      version = nixpkgs.lib.removeSuffix "\n" (builtins.readFile ./VERSION);
      source = nixpkgs.lib.fileset.toSource {
        root = ./.;
        fileset = nixpkgs.lib.fileset.unions [
          ./.github
          ./.markdownlint.yaml
          ./AGENTS.md
          ./DESIGN.md
          ./LICENSE
          ./README.md
          ./SECURITY.md
          ./VERSION
          ./cmd
          ./examples
          ./go.mod
          ./internal
        ];
      };
      goPackageFor =
        system:
        let
          pkgs = pkgsFor.${system};
        in
        pkgs.buildGoModule {
          pname = "cluster-murmur-alertmanager-adapter";
          inherit version;
          src = source;
          vendorHash = null;
          subPackages = [ "cmd/cluster-murmur-alertmanager-adapter" ];
          env.CGO_ENABLED = "0";
          ldflags = [
            "-s"
            "-w"
            "-X main.version=${version}"
          ];
          preCheck = "go vet ./...";
        };
      containerBinaryFor =
        system:
        let
          pkgs = pkgsFor.${system};
        in
        pkgs.runCommand "cluster-murmur-alertmanager-adapter-container-binary"
          { nativeBuildInputs = [ pkgs.removeReferencesTo ]; }
          ''
            install -Dm755 \
              ${goPackageFor system}/bin/cluster-murmur-alertmanager-adapter \
              "$out/bin/cluster-murmur-alertmanager-adapter"
            remove-references-to \
              -t ${pkgs.mailcap} \
              -t ${pkgs.iana-etc} \
              -t ${pkgs.tzdata} \
              "$out/bin/cluster-murmur-alertmanager-adapter"
          '';
      ociImageFor =
        system:
        let
          pkgs = pkgsFor.${system};
        in
        pkgs.dockerTools.buildLayeredImage {
          name = "cluster-murmur-alertmanager-adapter";
          tag = version;
          created = "1970-01-01T00:00:01Z";
          contents = [ ];
          extraCommands = ''
            mkdir -p bin
            cp ${containerBinaryFor system}/bin/cluster-murmur-alertmanager-adapter \
              bin/cluster-murmur-alertmanager-adapter
            chmod 0555 bin/cluster-murmur-alertmanager-adapter
          '';
          config = {
            Entrypoint = [ "/bin/cluster-murmur-alertmanager-adapter" ];
            User = "65532:65532";
            Labels = {
              "org.opencontainers.image.title" = "Cluster Murmur Alertmanager Adapter";
              "org.opencontainers.image.description" =
                "Narrow Alertmanager adapter for Cluster Murmur external events";
              "org.opencontainers.image.source" =
                "https://github.com/neodymium6/cluster-murmur-alertmanager-adapter";
              "org.opencontainers.image.licenses" = "Apache-2.0";
              "org.opencontainers.image.version" = version;
            };
          };
        };
      ociImageCheckFor =
        system:
        let
          pkgs = pkgsFor.${system};
          image = ociImageFor system;
        in
        pkgs.runCommand "cluster-murmur-alertmanager-adapter-oci-check" { nativeBuildInputs = [ pkgs.jq ]; }
          ''
            image_root="$TMPDIR/image"
            rootfs="$TMPDIR/rootfs"
            mkdir -p "$image_root" "$rootfs"
            tar -xzf ${image} -C "$image_root"
            config_name=$(jq -r '.[0].Config' "$image_root/manifest.json")
            layer_name=$(jq -r '.[0].Layers[0]' "$image_root/manifest.json")
            test "$(jq '.[0].Layers | length' "$image_root/manifest.json")" -eq 1
            jq -e '
              .architecture == "${pkgs.go.GOARCH}" and
              .os == "linux" and
              .config.Entrypoint == ["/bin/cluster-murmur-alertmanager-adapter"] and
              .config.User == "65532:65532" and
              .config.Cmd == null and
              .config.ExposedPorts == null and
              .config.Labels["org.opencontainers.image.licenses"] == "Apache-2.0"
            ' "$image_root/$config_name"
            tar -xf "$image_root/$layer_name" -C "$rootfs"
            test "$(find "$rootfs" -type f | wc -l)" -eq 1
            test -x "$rootfs/bin/cluster-murmur-alertmanager-adapter"
            test ! -e "$rootfs/bin/sh"
            test "$($rootfs/bin/cluster-murmur-alertmanager-adapter --version)" = "${version}"
            touch "$out"
          '';
    in
    {
      devShells = forAllSystems (
        system:
        let
          pkgs = pkgsFor.${system};
        in
        {
          default = pkgs.mkShell {
            packages =
              with pkgs;
              [
                actionlint
                git
                gh
                gitleaks
                go
                jq
                just
                markdownlint-cli2
                nixfmt-tree
                pre-commit
              ]
              ++ lib.optionals stdenv.hostPlatform.isLinux [
                skopeo
                syft
              ];
          };
        }
      );

      packages = forAllSystems (
        system:
        let
          pkgs = pkgsFor.${system};
        in
        {
          default = goPackageFor system;
        }
        // pkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
          oci-image = ociImageFor system;
        }
      );

      checks = forAllSystems (
        system:
        let
          pkgs = pkgsFor.${system};
        in
        {
          go-build = goPackageFor system;
          repository-metadata =
            pkgs.runCommand "repository-metadata"
              {
                nativeBuildInputs = [
                  pkgs.actionlint
                  pkgs.markdownlint-cli2
                ];
              }
              ''
                cd ${source}
                actionlint .github/workflows/*.yml
                markdownlint-cli2 AGENTS.md DESIGN.md README.md SECURITY.md
                touch "$out"
              '';
        }
        // pkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
          oci-image = ociImageCheckFor system;
        }
      );

      formatter = forAllSystems (system: pkgsFor.${system}.nixfmt-tree);
    };
}
