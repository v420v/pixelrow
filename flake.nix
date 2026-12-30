{
  description = "PixelRow, a desktop database client";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      systems = [
        "aarch64-darwin"
        "aarch64-linux"
        "x86_64-linux"
      ];
      forEachSystem = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
      app = builtins.fromJSON (builtins.readFile ./mygo.json);
    in
    {
      # The shell to work on the app in: nix develop, then the commands of the README.
      # Go is all the README asks for. On Linux the app also runs secret-tool of libsecret for the keyring, and loads GTK, which this does not give yet.
      devShells = forEachSystem (pkgs: {
        default = pkgs.mkShell {
          packages = [ pkgs.go ] ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [ pkgs.libsecret ];
        };
      });

      packages = forEachSystem (
        pkgs:
        let
          inherit (pkgs) lib stdenv;
          target = "${stdenv.hostPlatform.go.GOOS}-${stdenv.hostPlatform.go.GOARCH}";
          libraries = lib.makeLibraryPath (
            with pkgs;
            [
              gtk3
              glib
              pango
              cairo
              atk
              libepoxy
              libGL
              libx11
              wayland
            ]
          );
        in
        {
          default = pkgs.buildGoModule {
            pname = "pixelrow";
            version = app.version;

            src = lib.fileset.toSource {
              root = ./.;
              fileset = lib.fileset.unions [
                ./go.mod
                ./go.sum
                ./mygo.json
                ./cmd
                ./internal
                ./locales
                ./resources
              ];
            };

            # After a change to go.sum, set this to lib.fakeHash and nix build prints the new hash.
            vendorHash = "sha256-nNt3XW0w5IEhrxJ6o6cJNty0vb5rG04HAlJsBX+UGhM=";
            proxyVendor = true;

            env = {
              CGO_ENABLED = 0;
            }
            // lib.optionalAttrs stdenv.hostPlatform.isLinux {
              # Go ignores -X for a name that is not there, so rename the variable here too.
              MYGO_LDFLAGS = "-X github.com/v420v/pixelrow/internal/tools.bundledSecretToolDir=${lib.makeBinPath [ pkgs.libsecret ]}";
            };

            nativeBuildInputs = lib.optionals stdenv.hostPlatform.isLinux [ pkgs.wrapGAppsHook3 ];
            buildInputs = lib.optionals stdenv.hostPlatform.isLinux [
              pkgs.gtk3
              pkgs.gsettings-desktop-schemas
            ];
            dontWrapGApps = true;

            buildPhase = ''
              runHook preBuild
            ''
            # The codesign of macOS seals the bundle, so a Mac with the nix sandbox turned on cannot build this.
            + lib.optionalString stdenv.hostPlatform.isDarwin ''
              mkdir system
              ln -s /usr/bin/codesign system/codesign
              export PATH=$PWD/system:$PATH
            ''
            + ''
              go tool mygo build -skip-dmg -o out
              runHook postBuild
            '';

            # Stripping would break the signature.
            dontStrip = true;

            doCheck = false;

            installPhase = ''
              runHook preInstall
            ''
            + lib.optionalString stdenv.hostPlatform.isDarwin ''
              mkdir -p $out/Applications $out/bin
              cp -R out/${target}/${app.name}.app $out/Applications/
              ln -s $out/Applications/PixelRow.app/Contents/MacOS/${app.name} $out/bin/pixelrow
            ''
            + lib.optionalString stdenv.hostPlatform.isLinux ''
              mkdir -p $out/opt/pixelrow $out/share/applications
              cp out/${target}/pixelrow out/${target}/icon.png out/${target}/icon.svg $out/opt/pixelrow/
              for size in 256x256 512x512; do
                install -Dm644 out/${target}/pixelrow-$size.png $out/share/icons/hicolor/$size/apps/pixelrow.png
              done
              sed "s|^Exec=.*|Exec=$out/bin/pixelrow|" out/${target}/pixelrow.desktop > $out/share/applications/pixelrow.desktop
            ''
            + ''
              runHook postInstall
            '';

            postFixup = lib.optionalString stdenv.hostPlatform.isLinux ''
              makeWrapper $out/opt/pixelrow/pixelrow $out/bin/pixelrow "''${gappsWrapperArgs[@]}" --prefix LD_LIBRARY_PATH : ${libraries}
            '';

            meta = {
              description = "Desktop database client that groups connections and tabs by project";
              homepage = "https://github.com/v420v/pixelrow";
              license = lib.licenses.mit;
              mainProgram = "pixelrow";
              platforms = systems;
            };
          };
        }
      );
    };
}
