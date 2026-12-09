# Sourced (hidden) at the start of demo.tape. Builds teash and points it at
# the fake tsh in demo/bin, with a throwaway HOME so the recording never
# touches real servers, caches, labels, or multiplexer sessions.
demo_dir=$PWD/demo
demo_home=$(mktemp -d)
go build -o "$demo_home/bin/teash" ./cmd/teash || return 1

export HOME=$demo_home
export PATH=$demo_home/bin:$demo_dir/bin:$PATH
export XDG_DATA_HOME=$HOME/.local/share XDG_CACHE_HOME=$HOME/.cache
unset REX_BLOCK REX_SERVER REX_SESSION TMUX
export COLORTERM=truecolor BASH_SILENCE_DEPRECATION_WARNING=1
export PS1='\[\e[38;2;247;37;133m\]❯\[\e[0m\] '
