---
title: Getting started
description: Install PixelRow, add a connection, and open it.
---

PixelRow runs on macOS and Windows. It is developed and tested on macOS.

## Install the app

Download PixelRow from the [latest release](https://github.com/v420v/pixelrow/releases/latest).

| System | File |
| --- | --- |
| macOS 13 or later, Apple silicon and Intel | `pixelrow-<version>-macos.dmg` |
| Windows, x64 | `pixelrow-<version>-windows-amd64.zip` |
| Windows, Arm | `pixelrow-<version>-windows-arm64.zip` |

PixelRow isn't signed with a developer certificate, so your system asks before it opens the app the first time.

To open it on macOS:

1. Open the disk image.
2. Drag PixelRow to Applications.
3. Open PixelRow.
4. Click **Done** in the warning.
5. Open **System Settings > Privacy & Security**.
6. Click **Open Anyway**.
7. Confirm that you want to open PixelRow.

To open it on Windows:

1. Unpack the archive.
2. Open `PixelRow.exe` in its folder.
3. If Windows shows **Windows protected your PC**, click **More info**.
4. Click **Run anyway**.

## Build from source

You can also build PixelRow yourself. You need [Go](https://go.dev/dl/) 1.27 or later.

```sh
git clone https://github.com/v420v/pixelrow.git
cd pixelrow
go tool mygo dev      # run it, reloading as the code changes
go tool mygo build    # build the app into build/
```

## Add a connection

Click **+** (**New Connection**) above the sidebar, fill in the form, and click **Save**. The connection appears in the sidebar. See [Connections](../connections/) for every field.

You can instead write the connection in the config file.
On first launch, PixelRow creates `~/.config/pixelrow/config.toml` with a commented-out example of every setting.
Click **Open Config File** above the sidebar to open it in your editor, and add a connection:

```toml
[connections.local]
kind = "postgres"       # or "mysql", "mariadb", "tidb", "cockroach", "sqlite" or "redis"
host = "127.0.0.1"
port = 5432
user = "postgres"
password = "postgres"
database = "postgres"
```

Save the file, then click **Reload** above the sidebar. The connection appears in the sidebar.

:::caution
A password written in the file is in plain text.
PixelRow creates it with permissions `0600` (readable and writable only by you) and, when it holds a password or passphrase, refuses to load it with any other permissions.
If the sidebar reports a permissions error, run `chmod 600 ~/.config/pixelrow/config.toml`.
:::

## Open the connection

1. Click the connection in the sidebar. Its schemas and tables appear beneath it.
2. Click a table to open its rows in a tab.
3. Right-click the connection and choose **New Query**, or press <kbd>⌘</kbd><kbd>T</kbd>, to write SQL.

## Next steps

- Give each project its own space: [Spaces](../spaces/).
- See every key in the file: [Config file](../config-file/).
- Mark production so that the app cannot write to it: [Read-only connections](../read-only/).
