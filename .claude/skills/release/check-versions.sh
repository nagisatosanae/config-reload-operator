#!/bin/sh
# Checks that every place that carries the version says the same.
#
#   sh check-versions.sh               compare all places with Chart.yaml
#   sh check-versions.sh 0.6.0         all places must say 0.6.0
#   sh check-versions.sh 0.6.0 0.5.0   and list lines that still say 0.5.0
#
# Run it from anywhere inside the repository. It exits with 1 when a
# place is missing or says another version.

root=$(git rev-parse --show-toplevel) || exit 1
cd "$root" || exit 1

chart=charts/config-reload-operator/Chart.yaml
image=ghcr.io/nagisatosanae/config-reload-operator

want=${1:-$(sed -n -E 's/^version:[[:space:]]*"?([^"[:space:]]+)"?.*/\1/p' "$chart")}
old=${2:-}

failed=0

# place NAME FILE EXPRESSION
#
# EXPRESSION is a sed expression that prints each version found in FILE.
place() {
    got=$(sed -n -E "$3" "$2" | sort -u | tr '\n' ' ' | sed 's/ $//')
    if [ "$got" = "$want" ]; then
        echo "ok    $1: $got"
    else
        echo "FAIL  $1: found \"$got\", want $want"
        failed=1
    fi
}

echo "version wanted: $want"
place "chart version" "$chart" \
    's/^version:[[:space:]]*"?([^"[:space:]]+)"?.*/\1/p'
place "chart appVersion" "$chart" \
    's/^appVersion:[[:space:]]*"?([^"[:space:]]+)"?.*/\1/p'
place "demo image" demo/fluentd/k8s.yaml \
    "s#.*image:[[:space:]]*$image/demo-fluentd:([^[:space:]\"]+).*#\1#p"
place "watcher image in README.md" README.md \
    "s#.*$image/watcher:([0-9][^[:space:]]*).*#\1#p"
place "watcher image in docs/images.md" docs/images.md \
    "s#.*$image/watcher:([0-9][^[:space:]]*).*#\1#p"
place "tag commands in docs/images.md" docs/images.md \
    's/^git (tag|push origin) v([0-9][^[:space:]]*).*/\2/p'
place "watcher image in cmd/watcher/Dockerfile" cmd/watcher/Dockerfile \
    "s#.*$image/watcher:([0-9][^[:space:]]*).*#\1#p"

if [ -n "$old" ] && [ "$old" != "$want" ]; then
    echo
    echo "tracked lines that still say $old:"
    git grep -n -F -e "$old" -- . ':!go.mod' ':!go.sum' || echo "  none"
fi

exit $failed
