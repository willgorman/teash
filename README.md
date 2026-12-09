# teash

`teash` is a TUI built with the [bubbletea](https://github.com/charmbracelet/bubbletea) framework that can interactively browse for and connect to a [Teleport](https://goteleport.com/) server.  Pronounced "tee-ess-aitch", not to be confused with `tsh` (pronounced "tee-ess-aitch")

![gif example of teash filtering servers, adding a label, and connecting to four hosts at once in tmux](example.gif)

- **Fast startup** — the `tsh ls` output is cached per cluster; press `r` to refresh it.
- **Search and filter** — fuzzy search across every column, or pick values for one or more columns, and save either as a reusable [filter set](MANUAL.md#saved-filter-sets).
- **Your own labels** — tag servers with `key:value` labels that show up as columns, and [import/export them](MANUAL.md#6-user-defined-labels) as YAML/TOML, from a URL or git repo, or from an [ansible inventory](MANUAL.md#importing-an-ansible-inventory).
- **Multi-host connect** — check up to four servers and open them side by side in a [tmux or Rex window](MANUAL.md#9-multi-host-connect-tmux--rex), with input broadcast to every pane under tmux.
- **Multiple clusters** — the cache and labels are kept separately for each Teleport cluster.

See the [user manual](MANUAL.md) for every key, command, and file teash uses.

## Installation

### brew

```sh
brew tap willgorman/teash https://github.com/willgorman/teash
brew install willgorman/teash/teash
```

### go install

```sh
go install github.com/willgorman/teash/cmd/teash@latest
```

When installing using this method you'll need to also [install the appropriate Teleport package containing `tsh`](https://goteleport.com/docs/installation/) for your system.

## Usage

`teash` uses Teleport's `tsh` command so you'll need to have that installed as well.  Log in with `tsh` as usual:

```sh
tsh login --proxy=your-proxy.example.com --auth=your-auth-provider
```

Then run `teash`.  Use `tsh` to manage sessions and `teash` will work with the active profile.

Move with `j`/`k`, press `enter` to connect to the highlighted server, `/` to search, `c` to filter by column, and `q` to quit.  The status bar lists the rest of the keys, and the [manual](MANUAL.md#5-keys-normal-mode) explains them all.

## Development

Dependencies are managed with [Flox](https://flox.dev) and tasks run with [mise](https://mise.jdx.dev):

```sh
flox activate
mise run test    # also: build, lint, test:verbose
```

`example.gif` is recorded with [VHS](https://github.com/charmbracelet/vhs) against made-up servers served by a fake `tsh` in `demo/`, so no real cluster is involved:

```sh
flox activate -- vhs demo/demo.tape
```
