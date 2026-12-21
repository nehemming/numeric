#!/bin/sh
# Build the tests for other processors and run them under Docker's emulation.
#
#   scripts/platforms.sh [-full] [arch ...]    default: 386 arm s390x riscv64 amd64
#
# Run it from the repository root. It needs Go and Docker, and nothing is
# downloaded: the test binaries are built here and run in an empty image.
# 386 and arm are 32-bit, where Go multiplies and divides 64-bit numbers in
# software; s390x is big-endian. Without -full the tests run in -short mode.
#
# amd64 builds the 64-bit word storage, as arm64 does; every other processor
# here builds the limbs. To run the limbs on amd64 as well:
#
#   GOFLAGS=-tags=numeric_portable scripts/platforms.sh amd64
#
# Every platform Go supports is also vetted and built, including the ones
# Docker cannot run here (mips, ppc64, Windows, WebAssembly).
#
# It exits non-zero if any vet, build or test fails.
set -eu
mode=-test.short
if [ "${1:-}" = "-full" ]; then
	mode=-test.v=false
	shift
fi
[ $# -gt 0 ] || set -- 386 arm s390x riscv64 amd64
out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
status=0

for target in linux/386 linux/arm linux/mips linux/s390x linux/ppc64 linux/riscv64 linux/amd64 \
	windows/amd64 windows/386 freebsd/amd64 js/wasm wasip1/wasm; do
	printf '%-16s ' "$target"
	if GOOS=${target%/*} GOARCH=${target#*/} go vet ./... &&
		(cd encoding/nproto && GOOS=${target%/*} GOARCH=${target#*/} go vet ./...); then
		echo "vet ok"
	else
		echo "vet FAILED"
		status=1
	fi
done

for arch in "$@"; do
	GOOS=linux GOARCH=$arch go test -c -o "$out/dec36.$arch" ./internal/dec36
	GOOS=linux GOARCH=$arch go test -c -o "$out/numeric.$arch" .
	GOOS=linux GOARCH=$arch go test -c -o "$out/nsql.$arch" ./encoding/nsql
	for pkg in n128 u128 i128 u256 i256; do
		GOOS=linux GOARCH=$arch go test -c -o "$out/$pkg.$arch" "./$pkg"
	done
	(cd encoding/nproto && GOOS=linux GOARCH=$arch go test -c -o "$out/nproto.$arch" .)
	tar -cf - --files-from /dev/null | docker import --platform "linux/$arch" - "numeric-empty-$arch" >/dev/null
	for pkg in dec36 numeric n128 u128 i128 u256 i256 nsql nproto; do
		case $pkg in
		dec36) dir=internal/dec36 ;;
		numeric) dir=. ;;
		nsql | nproto) dir=encoding/$pkg ;;
		*) dir=$pkg ;;
		esac
		printf '%-16s %-8s ' "linux/$arch" "$pkg"
		if result=$(docker run --rm --platform "linux/$arch" -v "$PWD:/src:ro" -v "$out:/bin:ro" -w "/src/$dir" \
			"numeric-empty-$arch" "/bin/$pkg.$arch" $mode -test.count=1 -test.timeout=3h 2>&1); then
			echo "$result" | tail -1
		else
			echo "FAILED"
			echo "$result" | tail -40
			status=1
		fi
	done
done
exit $status
