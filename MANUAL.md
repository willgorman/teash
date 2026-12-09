# teash User Manual

`teash` is a terminal UI for browsing and connecting to servers in a
[Teleport](https://goteleport.com/) cluster. It's a wrapper around the `tsh`
CLI: it calls `tsh ls` to list servers, caches the result locally, lets you
attach your own labels to servers, and calls `tsh ssh` when you connect.

- Pronounced "tee-ess-aitch" — yes, the same as `tsh`.

## 1. Requirements

- `tsh` installed and on your `PATH`.
- A logged-in Teleport session (`tsh login ...`), or let `teash` prompt you
  to log in on first run.
- [tmux](https://github.com/tmux/tmux) or Rex installed, and `teash` running
  inside an active tmux session or Rex pane, if you want to connect to
  multiple hosts at once (see [Multi-host connect](#9-multi-host-connect-tmux--rex)).

## 2. Installation

### Homebrew

```sh
brew tap willgorman/teash https://github.com/willgorman/teash
brew install willgorman/teash/teash
```

### go install

```sh
go install github.com/willgorman/teash/cmd/teash@latest
```

You'll still need Teleport's `tsh` binary installed separately — see the
[Teleport installation docs](https://goteleport.com/docs/installation/).

## 3. Getting started

Log in with `tsh` as usual:

```sh
tsh login --proxy=your-proxy.example.com --auth=your-auth-provider
```

Then run:

```sh
teash
```

If you aren't logged in, `teash` runs `tsh login` for you and waits for you
to finish authenticating before loading the server list. `teash` always
follows whatever cluster is active in your `tsh` profile — use `tsh login`
or `tsh logout`/`tsh login` to switch clusters, or pass `--cluster <name>`
to override the cluster name teash uses for its cache and labels without
changing your `tsh` profile.

On first run, `teash` fetches the server list via `tsh ls` and caches it. On
later runs it loads instantly from the cache; press `r` any time to refresh.

## 4. The server table

The table has three fixed columns — **HOSTNAME**, **IP**, **OS** — followed
by one column per label found on any server (both labels reported by
Teleport and labels you've added yourself, see [User-defined
labels](#6-user-defined-labels)). Rows sort by hostname.

If the terminal isn't wide enough to show every label column, use
**shift+←** / **shift+→** to scroll horizontally; the hostname/IP/OS columns
stay frozen in place while you scroll.

The status bar at the bottom always shows the active cluster, server count,
how long ago the cache was last updated, and a shortened key reference. Any
error (e.g. a failed refresh) appears there too, and the old cached data
stays on screen until the next successful refresh.

## 5. Keys (normal mode)

| Key | Action |
|---|---|
| `j` / `k` | Move down / up the server list |
| `enter` | Connect to the highlighted server with `tsh ssh` (or, with multiple hosts checked, open a tmux/Rex window — see below) |
| `space` | Check/uncheck the highlighted server for a multi-host connect (only active inside tmux or a Rex pane) |
| `r` | Refresh the server list by re-running `tsh ls` |
| `a` | Add a user-defined label to the highlighted server |
| `d` | Delete a user-defined label from the highlighted server |
| `i` | Import labels from a file, URL, or git repo |
| `I` | Import an ansible inventory as labels |
| `e` | Export current labels to a file |
| `/` | Start a fuzzy search across all columns |
| `c` | Open column-filter mode |
| `s` | Save the currently active filter (search or column filter) as a named filter set |
| `f` | Browse/apply/delete saved filter sets |
| `shift+←` / `shift+→` | Scroll the table horizontally when columns overflow the terminal width |
| `q` | Quit |
| `ctrl+c` | Quit immediately, from any mode |

`esc` backs out of whichever mode you're in (search, column filter, label
input or delete picker, import/export, filter-set browser) without applying
anything, and dismisses the ansible import summary.

## 6. User-defined labels

### Adding one label at a time

Highlight a server and press `a`. Enter a label in `key:value` form (e.g.
`environment:production`) and press `enter`. The label is saved immediately
and shows up as a new column in the table (or a new value in an existing
column, if other servers already have that label key).

Labels are stored per-cluster, so labels you add while connected to one
cluster won't appear when you switch to another.

### Deleting labels

Highlight a server and press `d` to list its user-defined labels. Move with
`j`/`k` (or the arrow keys) and press `enter` or `x` to delete the
highlighted label; the list stays open so you can remove several in a row,
and closes once the server has none left. `esc` closes it without deleting
anything.

Only labels you've added (by hand or by import) are listed. Labels reported
by Teleport come from `tsh ls` and can't be deleted locally. If one of your
labels shares a key with a Teleport label, deleting yours makes the Teleport
value show through again.

### Importing labels in bulk

Press `i` in the TUI, or run `teash import <source>` from the shell. The
source can be:

- a local file path: `/path/to/labels.yaml`
- an `http(s)://` URL
- a git repository reference: `git+https://github.com/org/repo.git//labels.yaml#main`
  (path after `//`, optional `#ref` for a branch/tag — omit it to use the
  repo's default branch)

The file (YAML or TOML, auto-detected) maps cluster name → hostname → label
key/value pairs:

```yaml
my-cluster:
  server1.example.com:
    environment: production
    role: web
  server2.example.com:
    environment: staging
```

Imported labels are merged into whatever labels already exist — they don't
replace them.

### Importing an ansible inventory

If your servers are already grouped in an ansible inventory, `teash` can turn
those groups and a few host vars into labels. Press `I` in the TUI, or run:

```sh
teash import-ansible ~/src/infra/inventory/production
```

The source can be:

- a single inventory file: `/path/to/hosts.yaml`
- a directory: walked recursively, reading every `hosts.yaml`,
  `hosts.yml`, `inventory.yaml` and `inventory.yml` under it and merging
  the results (an inventory is often spread across several files, some of
  which repeat a subset of hosts). Override the file names with `-files`.
- a git repository: `git+https://github.com/org/repo.git//inventory/production#main`
  — the same `//path` + optional `#ref` form as `teash import`, except the
  path may name a directory. (The repository root is spelled `//.`.)

`http(s)://` URLs aren't supported here, since an inventory is normally a
directory rather than one file.

#### What gets imported

Every host gets one **`ansible_groups`** label holding the sorted,
space-separated union of its top-level group and every subgroup it appears
in, e.g. `app app_east prod prod_east`. One column, not one
per group — and because filters match substrings, filtering on `app` or
on `prod_east` both work:

- `/prod` (free-text search) narrows to every host in a prod group.
- `c` → `ansible_groups` lists the **individual** group names rather than
  each combination, so you can toggle `app_east` on its own.

These host vars are imported as their own label columns by default:
`environment`, `role`, `team`, `datacenter`, `zone`, `region`, `owner`.
These are common var names, so a host only gains the ones it sets. Vars
that only duplicate a fixed column (`ansible_host`, `os`) are skipped, as
are vars that are empty or set to `MISSING` (a placeholder some inventory
generators write for unknown values). Pick your own set with `-vars`:

```sh
teash import-ansible -vars environment,role /path/to/inventory
teash import-ansible -vars none /path/to/inventory          # groups only
teash import-ansible -groups-key none /path/to/inventory    # host vars only
```

#### Hostname matching

Ansible hostnames don't always match teleport's. Each inventory host is
matched case-insensitively against the **cached** tsh host list, first
exactly, then on the part before the first `.` (so `web1.example.com` finds
`web1`). An exact match always wins over a short-name one. The command
prints what it reconciled:

```
Files read: 3
Inventory hosts: 120
Matched: 112 (4 via short name)
Inventory hosts with no tsh match: 8
tsh hosts with no inventory entry: 15
Label keys written: ansible_groups, environment, owner, ...
```

Add `-v` to list every unmatched hostname instead of the first ten, and
`-dry-run` to see the report without writing anything. If nothing matched at
all, the command exits non-zero: compare the two unmatched lists to see
whether the inventory uses a different hostname shape than teleport does.

#### Label name collisions

Inventory label keys are bare (`region`, not `ansible_region`), so a var can
shadow a teleport label of the same name — most commonly `region`. The
import warns when that happens:

```
WARNING: 'region' already exists as a teleport label on 112 matched hosts; the
         inventory value now wins in the table and in filters. Re-run with
         -vars region:ansible_region (or -prefix ansible_) to keep both.
```

Use `-vars region:ansible_region` to rename one var, or `-prefix ansible_`
to move every var-derived label aside. (`-vars`, `-groups-key` and `-prefix`
are command-line only; the TUI's `I` always imports with the defaults.)

#### Notes and limitations

- Imported labels are **ordinary user labels**. `teash export` round-trips
  them, `teash import` re-applies them on another machine, and you can edit
  them with `a` — none of which involves ansible.
- **Labels are never deleted.** A host dropped from the inventory keeps
  whatever `ansible_groups` it was last given until you remove it with `d`.
- Matching uses the **cached** server list, so a stale cache produces
  misleading unmatched counts — press `r` first.
- The default var set adds up to 8 columns on top of your teleport labels.
  On a 120-column terminal that leaves each under 10 characters wide; use
  `shift+←`/`shift+→` to scroll, or trim the set with `-vars`.
- A custom `-groups-key` isn't split into individual values in the `c`
  panel; only the default `ansible_groups` is.

### Exporting labels

Press `e` in the TUI and enter a destination path, or run `teash export`
(prints YAML to stdout; add `-format toml` for TOML). In the TUI, the format
is chosen from the file extension you type (`.toml` → TOML, anything else →
YAML). This is the same file format the import command expects, so it's easy
to share label sets across machines or check them into a dotfiles repo.

## 7. Searching and filtering

### Free-text search (`/`)

Press `/`, type a query, and press `enter` to apply it. It fuzzy-matches
against every column (hostname, IP, OS, and all labels) and narrows the
table to matching rows. The status bar shows the active query and result
count. Press `esc` while typing to cancel without applying.

### Column filter (`c`)

Press `c` to open the column list. `j`/`k` (or arrow keys) move between
columns; `enter` on a column opens a checklist of that column's distinct
values — `space` toggles a value on/off (values are OR'd together), and you
can type to fuzzily narrow the list. `enter` or `esc` returns to the column
list. Filters on different columns are AND'd together. Press `x` on a column
in the list to clear its filter. `esc` closes the panel.

A free-text search and column filters are mutually exclusive — starting one
clears the other.

### Saved filter sets

Once a search or column filter is active, press `s` to save it under a
name. While naming it, press `tab` to toggle whether it's saved just for the
current cluster or **globally** (available from every cluster).

Press `f` at any time to browse saved filter sets: `j`/`k` to move,
`enter` to apply the highlighted one, `x` to delete it, `esc` to close.

Filter sets are stored in `~/.local/share/teash/filter-sets.yaml` (or
`$XDG_DATA_HOME/teash/filter-sets.yaml`) as plain YAML, so they're easy to
inspect, share, or version-control. They can also be managed from the shell:

```sh
teash export-filters > filter-sets.yaml
teash import-filters filter-sets.yaml
teash import-filters https://example.com/team-filter-sets.yaml
```

## 8. Connecting to servers

Highlight a server and press `enter` to run `tsh ssh` against it. `teash`
exits its TUI for the duration of the session and returns to the table when
you disconnect.

## 9. Multi-host connect (tmux / Rex)

If `teash` is running inside a terminal multiplexer, you can connect to up to
4 hosts at once. Supported multiplexers:

- **tmux** — tmux is installed and the `TMUX` environment variable is set.
- **Rex** — `rex` is installed and the `REX_BLOCK` environment variable is
  set (i.e. `teash` is running in a Rex terminal pane).

If both apply (tmux running inside a Rex pane), tmux is used. Then:

1. Press `space` on each server you want (up to 4). Selected rows are
   highlighted, and the status bar shows how many are selected.
2. Press `enter`. Instead of a single `tsh ssh`, `teash` opens a new window
   (tab) with one tiled pane per host, each running `tsh ssh` to that host.
   Under tmux the window is named `teash-connect`. Under Rex the tab is
   named after the active filter set — the one you last applied with `f` or
   saved with `s`, as long as you haven't changed the filters since — or,
   with no active filter set, after its hosts (short names such as
   `web1, web2, db1`, or full names if two would look alike). It opens in
   the same session as the pane `teash` is running in, with each pane
   labelled with its host,
   and `teash` itself stays running in its original tab. Rex only lets
   `teash` switch the app to the new tab when **Remote Control** is turned
   on in Rex's Settings (under General); otherwise the tab opens in the
   background and the status bar says so.
3. Under tmux, with more than one pane open, `synchronize-panes` is turned on
   for that window, so anything you type is broadcast to every pane at once —
   handy for running the same command across all selected hosts. Rex has no
   equivalent input broadcast, so under Rex each pane takes input separately.

If neither multiplexer is available, `space` does nothing and the status bar
explains why; `enter` on a single highlighted server always falls back to a normal
single-host `tsh ssh`.

## 10. Multiple clusters

`teash` supports any number of Teleport clusters, but only works with
whichever one your `tsh` profile is currently logged into (or whichever
you pass via `--cluster`). The server cache, user-defined labels, and
cluster-scoped filter sets are all stored per-cluster, so switching clusters
(via `tsh login`) doesn't lose data for the cluster you switched away from —
it'll be there again next time you switch back. Global filter sets are
shared across every cluster.

## 11. Where teash stores its data

| Data | Location |
|---|---|
| Server list cache | `~/.cache/teash/<cluster>.json` (or `$XDG_CACHE_HOME/teash/`) |
| User-defined labels | `~/.local/share/teash/<cluster>-labels.json` (or `$XDG_DATA_HOME/teash/`) |
| Saved filter sets | `~/.local/share/teash/filter-sets.yaml` (or `$XDG_DATA_HOME/teash/`) |

## 12. Command-line reference

```
teash [options] [command]

Commands:
  (none)                     Launch the TUI
  import <source>            Import labels from a YAML/TOML file, URL, or git repo
  import-ansible <source>    Import ansible inventory groups and host vars as labels
  export                     Export labels to stdout
  import-filters <path|url>  Import saved filter sets from a YAML/TOML file or URL
  export-filters             Export saved filter sets to stdout

Options:
  -cluster string   override cluster name
  -format string    export format: yaml or toml (default "yaml")
  -version          print the teash version and exit
```

`import-ansible` takes its own options after the subcommand
(`teash import-ansible -h` for the full list):

```
  -vars string        host vars to import, comma-separated, each optionally
                      <var>:<label-key>; "none" for no var labels
  -groups-key string  label key for the joined group list; "none" to skip
  -prefix string      prefix for var-derived label keys, e.g. ansible_
  -files string       file names to read when the source is a directory
  -dry-run            report without writing any labels
  -v                  list every unmatched hostname
```

## 13. Troubleshooting

- **"No servers found."** — press `r` to refresh, and confirm `tsh ls`
  works from your regular shell (you may need `tsh login` again if your
  session expired).
- **A refresh fails** — the error appears in the status bar and the
  previously cached server list stays visible; fix the underlying `tsh`
  issue (e.g. re-login) and press `r` again.
- **`space` does nothing** — multi-host connect needs `teash` launched from
  inside a tmux session (check `echo $TMUX` is non-empty) or a Rex pane
  (check `echo $REX_BLOCK` is non-empty), with that multiplexer's binary on
  your `PATH`.
- **An ansible import matched nothing** — the inventory's hostnames don't
  line up with teleport's. Re-run with `-dry-run -v` and compare the
  "inventory hosts with no tsh match" and "tsh hosts with no inventory
  entry" lists; if one side carries a region/AZ prefix the other doesn't,
  neither the exact nor the short-name pass can match them.
- **"this looks like an ansible inventory"** — `teash import` was given an
  inventory file; use `teash import-ansible <source>` instead.
