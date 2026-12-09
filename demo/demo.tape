# Records example.gif against made-up servers (demo/fixtures) via a fake tsh
# (demo/bin/tsh); nothing here talks to a real Teleport cluster.
#
#   flox activate -- vhs demo/demo.tape     (run from the repo root)

Output example.gif

Require bash
Require go
Require tmux

Set Shell "bash"
Set FontSize 14
Set Width 1440
Set Height 720
Set Padding 16
Set Theme "Catppuccin Mocha"
Set TypingSpeed 70ms
Set Framerate 30
Set WindowBar Colorful
Set BorderRadius 8

# Off camera: build teash, start a private tmux server, and warm the cache so
# the recording opens straight onto the server table.
Hide
Type "source demo/setup.sh && tmux -L teash-demo -f demo/tmux.conf new-session" Enter
Wait+Screen@60s /❯/
Type "teash" Enter
Wait+Screen /No servers found/
Type "r"
Wait+Screen /22 servers/
Type "q"
Wait+Screen /❯/
Type "clear" Enter
Sleep 500ms
Show

Type "teash" Enter
Sleep 2s

# Fuzzy search across every column, then tag a host with a user-defined label.
Type "/"
Sleep 300ms
Type "postgres"
Sleep 500ms
Enter
Sleep 1.2s
Type "a"
Sleep 400ms
Type "backup:nightly"
Sleep 500ms
Enter
Sleep 2s

# Filter by column values: role=web, then env=prod.
Type "c"
Sleep 600ms
Down 6
Sleep 300ms
Enter
Sleep 400ms
Type "web"
Sleep 300ms
Space
Sleep 400ms
Enter
Sleep 500ms
Up 2
Sleep 300ms
Enter
Sleep 400ms
Type "prod"
Sleep 300ms
Space
Sleep 400ms
Enter
Sleep 600ms
Escape
Sleep 1.5s

# Check four hosts and open them together in a synchronized tmux window.
Space
Sleep 250ms
Type "j"
Space
Sleep 250ms
Type "j"
Space
Sleep 250ms
Type "j"
Space
Sleep 1s
Enter
Sleep 1.5s
Type "uptime"
Sleep 300ms
Enter
Sleep 3s
Type "exit"
Sleep 300ms
Enter
Sleep 2.5s

Hide
Type "q"
Sleep 300ms
Type "tmux kill-server" Enter
