#!/bin/sh
# Tries the cluster guard on made-up tool calls.
#
#   sh .claude/hooks/cluster-guard_test.sh
#
# kubectl and wsl are replaced by small scripts that print the context in
# FAKE_CONTEXT and FAKE_WSL_CONTEXT, so the test needs no cluster.

here=$(cd "$(dirname "$0")" && pwd)
guard="$here/cluster-guard.sh"

bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
cat >"$bin/kubectl" <<'STUB'
#!/bin/sh
[ -n "$FAKE_CONTEXT" ] || exit 1
echo "$FAKE_CONTEXT"
STUB
cat >"$bin/wsl" <<'STUB'
#!/bin/sh
[ -n "$FAKE_WSL_CONTEXT" ] || exit 1
echo "$FAKE_WSL_CONTEXT"
STUB
chmod +x "$bin/kubectl" "$bin/wsl"
PATH="$bin:$PATH"
export PATH

failed=0

# check NAME WANT CONTEXT WSL_CONTEXT COMMAND
#
# WANT is "ask" or "pass". CONTEXT is the current context on this machine
# and WSL_CONTEXT the one inside WSL. COMMAND is written the way it stands
# in the JSON, so a quote is \" and a new line is \n.
check() {
    name=$1 want=$2 context=$3 wsl_context=$4 command=$5
    out=$(printf '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"%s","description":"kubectl and helm in the description do not count"}}' "$command" |
        FAKE_CONTEXT=$context FAKE_WSL_CONTEXT=$wsl_context sh "$guard")
    case "$out" in
    *'"permissionDecision":"ask"'*) got=ask ;;
    '') got=pass ;;
    *) got="unexpected output: $out" ;;
    esac
    if [ "$got" = "$want" ]; then
        echo "ok    $name"
    else
        echo "FAIL  $name: want $want, got $got"
        failed=1
    fi
}

check "a command without kubectl or helm" pass prod-east "" \
    'git status'
check "kubectl on docker-desktop" pass docker-desktop "" \
    'kubectl get pods -n demo'
check "helm on a kind cluster" pass kind-crp-e2e "" \
    'helm install config-reload-operator charts/config-reload-operator'
check "kubectl on another current context" ask prod-east "" \
    'kubectl get pods -n demo'
check "a local context named, another one current" pass prod-east "" \
    'kubectl --context kind-crp-e2e get pods'
check "another context named, a local one current" ask docker-desktop "" \
    'kubectl --context prod-east get pods'
check "helm names another context with =" ask docker-desktop "" \
    'helm --kube-context=prod-east upgrade x y'
check "a context in quotes" pass prod-east "" \
    'kubectl --context \"docker-desktop\" get pods'
check "one of two uses has no context" ask prod-east "" \
    'kubectl --context docker-desktop get pods && helm list'
check "no current context" pass "" "" \
    'kubectl get pods'
check "its own kubeconfig" ask docker-desktop "" \
    'KUBECONFIG=/tmp/other kubectl get pods'
check "through WSL, local there" pass prod-east docker-desktop \
    'wsl -e bash -lc \"kubectl apply -f demo/fluentd/k8s.yaml\"'
check "through WSL, not local there" ask docker-desktop prod-east \
    'wsl -e bash -lc \"kubectl apply -f demo/fluentd/k8s.yaml\"'
check "kubectl on the second line" ask prod-east "" \
    'cd demo\nkubectl apply -f fluentd/k8s.yaml'
check "the words in a search, local context" pass docker-desktop "" \
    'grep -n \"helm install\" README.md'
check "a file name that holds the word" pass prod-east "" \
    'cat .helmignore charts/x/helm-values.yaml'
# The guard reads words, not shell grammar. A command that only mentions
# another context is asked about as well.
check "another context in a search, not in a call" ask docker-desktop "" \
    'grep -n \"kubectl --context prod-east\" README.md'

out=$(printf 'not json' | FAKE_CONTEXT=prod-east sh "$guard")
if [ -z "$out" ]; then
    echo "ok    input that is not JSON"
else
    echo "FAIL  input that is not JSON: got $out"
    failed=1
fi

exit $failed
