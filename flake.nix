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
      # Go alone, which is all the README asks for. On Linux the app also loads GTK when it runs, and runs secret-tool for the keyring, which this does not give yet.
      devShells = forEachSystem (pkgs: {
        default = pkgs.mkShell {
          packages = [ pkgs.go ];
        };
      });

      # The app as a release has it, built by mygo build: nix build, or nix run to open it.
      packages = forEachSystem (
        pkgs:
        let
          inherit (pkgs) lib stdenv;
          # The folder mygo build names for the system it builds on.
          target = "${stdenv.hostPlatform.go.GOOS}-${stdenv.hostPlatform.go.GOARCH}";
          # What the app loads by name when it runs on Linux, as it is not linked against any of it.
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

            # Only what the app is built from, so that a change to the website or to a document builds nothing again.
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

            # The hash of the modules of go.sum: set it to lib.fakeHash after a change to them, and nix build says the new one.
            vendorHash = "sha256-nNt3XW0w5IEhrxJ6o6cJNty0vb5rG04HAlJsBX+UGhM=";
            # The modules as a proxy has them and not as a vendor folder, which would leave out what go tool mygo is built from.
            proxyVendor = true;

            env.CGO_ENABLED = 0;

            # GTK reads its settings, such as those of the dialog that chooses a file, from schemas the hook names to the app.
            nativeBuildInputs = lib.optionals stdenv.hostPlatform.isLinux [ pkgs.wrapGAppsHook3 ];
            buildInputs = lib.optionals stdenv.hostPlatform.isLinux [
              pkgs.gtk3
              pkgs.gsettings-desktop-schemas
            ];
            # The hook wraps what is in bin, and the app is beside its resources, so postFixup wraps it with what the hook found.
            dontWrapGApps = true;

            buildPhase = ''
              runHook preBuild
            ''
            # mygo build signs the app ad hoc, as a release is, which seals the bundle.
            # Only the codesign of macOS does that, as the one of nixpkgs signs a single file, so this takes it from the system.
            # A Mac whose nix.conf turns the sandbox on, which is off there by default, cannot build this.
            + lib.optionalString stdenv.hostPlatform.isDarwin ''
              mkdir system
              ln -s /usr/bin/codesign system/codesign
              export PATH=$PWD/system:$PATH
            ''
            + ''
              go tool mygo build -skip-dmg -o out
              runHook postBuild
            '';

            # Stripping the executable after it is signed would break the signature, and mygo build links it without symbols already.
            dontStrip = true;

            # The tests are those of the repository, which read files that are not in src. CI runs them.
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
              # The app reads its resources from beside itself, so they stay in one folder.
              mkdir -p $out/opt/pixelrow $out/share/applications
              cp out/${target}/pixelrow out/${target}/icon.png out/${target}/icon.svg $out/opt/pixelrow/
              for size in 256x256 512x512; do
                install -Dm644 out/${target}/pixelrow-$size.png $out/share/icons/hicolor/$size/apps/pixelrow.png
              done
              # The entry mygo build writes runs the app from where a package puts it.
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
