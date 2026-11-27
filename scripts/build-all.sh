#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOST="$ROOT/host"
DIST="$ROOT/dist"
mkdir -p "$DIST"

build_go() {
	local src="$1"
	local pkg="$2"
	local goos="$3"
	local goarch="$4"
	local outdir="$5"
	local bin="$6"
	mkdir -p "$outdir"
	echo "build ${pkg} ${goos}/${goarch}"
	(
		cd "$src"
		CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" go build -o "$outdir/$bin" .
	)
}

HOST_TARGETS=(
	linux amd64
	linux arm64
	windows amd64
	windows arm64
)

i=0
while [[ $i -lt ${#HOST_TARGETS[@]} ]]; do
	goos="${HOST_TARGETS[$i]}"
	goarch="${HOST_TARGETS[$((i + 1))]}"
	name="ryadom"
	if [[ "$goos" == windows ]]; then
		name="ryadom.exe"
	fi
	build_go "$HOST/cmd/ryadom" "host" "$goos" "$goarch" "$DIST/host/${goos}-${goarch}" "$name"
	i=$((i + 2))
done

if [[ -f "$ROOT/desktop/go.mod" ]]; then
	src="$ROOT/desktop"
	if [[ -d "$ROOT/desktop/cmd" ]]; then
		for m in "$ROOT/desktop/cmd"/*/main.go; do
			if [[ -f "$m" ]]; then
				src="$(dirname "$m")"
				break
			fi
		done
	fi
	i=0
	while [[ $i -lt ${#HOST_TARGETS[@]} ]]; do
		goos="${HOST_TARGETS[$i]}"
		goarch="${HOST_TARGETS[$((i + 1))]}"
		name="ryadom-desktop"
		if [[ "$goos" == windows ]]; then
			name="ryadom-desktop.exe"
		fi
		build_go "$src" "desktop" "$goos" "$goarch" "$DIST/desktop/${goos}-${goarch}" "$name"
		i=$((i + 2))
	done
fi

if [[ -n "${ANDROID_HOME:-}" && -f "$ROOT/android/gradlew" ]]; then
	chmod +x "$ROOT/android/gradlew" || true
	apk_built=0
	if (cd "$ROOT/android" && ./gradlew assembleDebug --offline); then
		apk_built=1
	else
		echo "assembleDebug --offline не вышел, повтор без --offline"
		(cd "$ROOT/android" && ./gradlew assembleDebug)
		apk_built=1
	fi
	if [[ "$apk_built" -eq 1 ]]; then
		mkdir -p "$DIST/android"
		apk="$(find "$ROOT/android" -path '*/outputs/apk/debug/*.apk' -print -quit || true)"
		if [[ -n "$apk" ]]; then
			cp "$apk" "$DIST/android/Ryadom.apk"
		fi
	fi
fi

echo
echo "артефакты:"
if [[ -d "$DIST" ]]; then
	find "$DIST" -type f | sort
fi
