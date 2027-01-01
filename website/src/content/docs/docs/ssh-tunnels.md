---
title: SSH tunnels
description: Reach a database that only an SSH server can reach.
---

A database behind a bastion is reached through an SSH tunnel.
Add an `ssh` table to the connection, and set `host` to the database's address as seen from the SSH server, not from your machine.

```toml
[connections.production]
host = "db.internal"
user = "app"
password = "secret"
database = "app"

[connections.production.ssh]
host = "bastion.example.com"
user = "me"
port = 22
key = "~/.ssh/id_ed25519"
```

If the host is all you need to specify, `ssh` can be a string:

```toml
[connections.production]
host = "db.internal"
ssh = "bastion"
```

## Keys of the `ssh` table

| Key | Meaning |
| --- | --- |
| `host` | The server, as you would pass it to the `ssh` command: a hostname, an address, or a `Host` alias from `~/.ssh/config` |
| `user` | The user to log in as |
| `port` | The port, if it is not the one `ssh` would use by default |
| `key` | The private key to log in with. Without it, `ssh` tries its default keys |
| `passphrase` | The passphrase that unlocks the key |
| `password` | The password for the server, if it asks for one |

## Before the first connection

The app runs your system's `ssh` without a terminal, so `ssh` cannot prompt you for anything.

- **The server's host key must already be known.** Connect to the server once with `ssh` in a terminal and accept its key.
- **A passphrase must come from the config file, your SSH agent, or your system's password store.**

The settings for the host in your `~/.ssh/config` apply, just as they do in a terminal.

## Connect through several bastions

The `ssh` table names one server.
To reach a database through more than one, describe the chain in `~/.ssh/config` with `ProxyJump`:

```ssh-config
Host bastion
    HostName bastion.example.com
    User me

Host inner
    HostName 10.0.1.5
    User deploy
    IdentityFile ~/.ssh/id_ed25519
    ProxyJump bastion
```

Here `ssh` goes through `bastion`, the jump host, to reach `inner`.
To go through more jump hosts, list them in order, separated by commas: `ProxyJump bastion,middle`.

Then set `ssh` to the alias of the last server:

```toml
[connections.production]
host = "db.internal"
ssh = "inner"
```

- Set the connection's `host` to the database's address as seen from the last server.
- The `ssh` table's `user`, `port`, and `key` apply only to the last server. Set a jump host's user, port, and key in `~/.ssh/config`.
- If you set `passphrase` or `password`, PixelRow gives the same value to every server in the chain that asks for one. You can't set a different one for a jump host.
- `ssh` can't ask you to accept a host key here. To accept every server's key, run `ssh inner` once in a terminal.

## If it does not connect

- `ssh` has 15 seconds to reach the server, and the tunnel has 30 seconds in total to open. If `ssh` fails, the app shows its error message.
- A `key` file that does not exist is reported before `ssh` runs.
- If `ssh` itself cannot be found, set its path under `[tools]` in the [config file](../config-file/#tools).

A SQLite database is a local file, so it cannot use a tunnel.
