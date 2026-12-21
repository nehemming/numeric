#!/bin/sh
# Fuzz every target in every module, one after another.
#
#   scripts/fuzz.sh [minutes-per-target]     default 10
#
# Run it from the repository root. It prints one summary line per target and
# exits non-zero if any target fails; a failing input is saved by go test
# under testdata/fuzz, where the ordinary tests replay it from then on.
set -u
mins=${1:-10}
status=0

fuzz() { # directory target
	printf '%-24s ' "$2"
	if out=$(cd "$1" && go test -run '^$' -fuzz "^$2\$" -fuzztime "${mins}m" . 2>&1); then
		echo "$out" | grep 'elapsed' | tail -1 | sed 's/ ([0-9]*\/sec)//'
	else
		echo "FAILED"
		echo "$out" | tail -40
		status=1
	fi
}

for target in FuzzParse FuzzArithmetic FuzzRound FuzzBinary FuzzPow FuzzMarks FuzzJSON; do
	fuzz internal/dec36 "$target"
done
fuzz n128 FuzzParse
fuzz n128 FuzzBinary
for pkg in u128 i128 u256 i256; do
	fuzz "$pkg" FuzzParse
done
fuzz checks FuzzAgainstShopspring
fuzz encoding/nproto FuzzBinaryMessage
fuzz encoding/nproto FuzzDecimal
exit $status
