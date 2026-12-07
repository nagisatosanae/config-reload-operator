#!/bin/sh
# Asks before kubectl or helm runs against a cluster that is not local.
#
# Claude Code runs this script before each shell command and gives it the
# tool call as JSON on stdin. The script prints a decision only when the
# user should be asked first. Otherwise it prints nothing, and the normal
# permission rules decide.
#
# A local cluster is one whose context is "docker-desktop" or starts with
# "kind-". These are the clusters this project is tried on.
#
# The guard asks in three cases:
#   - the command names a context that is not local
#   - the command uses the current context, and that one is not local
#   - the command brings its own kubeconfig, so the guard cannot tell
#
# It only looks for the words "kubectl" and "helm" in the command text. A
# command that just mentions them, as "grep helm README.md" does, is
# treated the same way. That costs nothing while the current context is
# local. A command that reaches a cluster from inside a script or make is
# not seen at all.
#
# The guard must not get in the way of other work. If it cannot read its
# input, it lets the command through.

set -f

LOCAL='docker-desktop or kind-*'

is_local() {
    case "$1" in
    docker-desktop | kind-?*) return 0 ;;
    esac
    return 1
}

ask() {
    # Keep only characters that are safe inside a JSON string.
    reason=$(printf '%s' "$1" | tr -c 'A-Za-z0-9 _.:@/,*-' '?')
    printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"%s"}}\n' "$reason"
    exit 0
}

input=$(cat)

# Most commands have nothing to do with a cluster. Leave before any other
# program is started, because this script runs before every command.
case "$input" in
*kubectl* | *helm*) ;;
*) exit 0 ;;
esac

# The command is one JSON string. Take the text between its quotes, then
# turn the escapes that matter into what they stand for.
command=$(printf '%s\n' "$input" |
    sed -n -E 's/.*"command"[[:space:]]*:[[:space:]]*"((\\.|[^"\\])*)".*/\1/p' |
    head -n 1 |
    sed -E 's/\\[nrt]/ /g; s/\\"/"/g')
[ -n "$command" ] || exit 0

# How many times does it run kubectl or helm?
tools=$(printf '%s\n' "$command" |
    grep -o -E '(^|[^[:alnum:]_.-])(kubectl|helm)(\.exe)?([^[:alnum:]_.-]|$)' |
    wc -l | tr -d ' ')
[ "$tools" -gt 0 ] || exit 0

# The contexts the command names. kubectl says --context and helm says
# --kube-context. Both take "--flag value" and "--flag=value".
named=$(printf '%s\n' "$command" |
    grep -o -E -e '--(kube-)?context[= ]+[^[:space:];|&)]+' |
    sed -E "s/^--(kube-)?context[= ]+//; s/^[\"']//; s/[\"']\$//")
flags=0
for context in $named; do
    flags=$((flags + 1))
    is_local "$context" ||
        ask "this command names the cluster context $context, which is not $LOCAL"
done

# Every use of kubectl or helm names its context. Nothing more to check.
[ "$flags" -lt "$tools" ] || exit 0

# The rest uses the current context of a kubeconfig.
case "$command" in
*KUBECONFIG=* | *--kubeconfig*)
    ask "this command brings its own kubeconfig, so the guard cannot tell which cluster it reaches"
    ;;
esac

# A command that goes through WSL uses the kubeconfig inside WSL.
case " $command " in
*[!A-Za-z0-9_.-]wsl[!A-Za-z0-9_.-]* | *[!A-Za-z0-9_.-]wsl.exe[!A-Za-z0-9_.-]*)
    current=$(wsl -e sh -lc 'kubectl config current-context' 2>/dev/null)
    ;;
*)
    current=$(kubectl config current-context 2>/dev/null)
    ;;
esac
current=$(printf '%s\n' "$current" | tr -d '\r' | head -n 1)

# Without a current context kubectl and helm fall back to localhost:8080.
# That is not somebody else's cluster.
[ -n "$current" ] || exit 0

is_local "$current" ||
    ask "the current cluster context is $current, which is not $LOCAL"
exit 0
