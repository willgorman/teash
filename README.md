# teash

`teash` is a TUI built with the [bubbletea](https://github.com/charmbracelet/bubbletea) framework that can interactively browse for and connect to a [Teleport](https://goteleport.com/) server.  Pronounced "tee-ess-aitch", not to be confused with `tsh` (pronounced "tee-ess-aitch")

![gif example of teash selecting and connecting to a server](example.gif)

## Installation

### brew

```sh
brew tap willgorman/teash https://github.com/willgorman/teash
brew install willgorman/teash/teash 
```

### go install

```
go install github.com/willgorman/teash@latest
```

When installing using this method you'll need to also [install the appropriate Teleport package containing `tsh`](https://goteleport.com/docs/installation/) for your system.

## Usage

`teash` uses Teleport's `tsh` command so you'll need to have that installed as well.  Log in with `tsh` as usual:

```sh
tsh login --proxy=your-proxy.example.com --auth=your-auth-provider
```

Then run `teash`.   Use `tsh` to manage sessions and `teash` will work with the active profile.

### Commands

In scroll mode
* `/` - start a fuzzy search using all columns
* `c` - activate column selection mode
* `s` - save the active filter (search or column filter) as a named, reusable filter set
* `f` - browse saved filter sets: `enter` to apply one, `x` to delete it
* `a` - add a user-defined `key:value` label to the highlighted server
* `d` - delete user-defined labels from the highlighted server: `enter` or `x` to delete one
* `q` - quit
* `enter` - close `teash` and connect to the selected server

In column selection mode
* Select a number corresponding to a column to enter search mode using just that column
* `esc` - return to scroll mode

### Saved Filter Sets

Press `s` while a search or column filter is active to save it under a name. Press `tab` while naming it
to toggle between saving it just for the current cluster or globally (available in every cluster). Press
`f` at any time to browse saved filter sets, apply one with `enter`, or remove one with `x`.

Filter sets are stored in `~/.local/share/teash/filter-sets.yaml` (or `$XDG_DATA_HOME/teash/filter-sets.yaml`),
a plain YAML file that's easy to share or check into a dotfiles repo. You can also manage them from the
command line:

```sh
teash export-filters > filter-sets.yaml
teash import-filters filter-sets.yaml
teash import-filters https://example.com/team-filter-sets.yaml
```

