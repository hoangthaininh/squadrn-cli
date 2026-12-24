#!/bin/sh
# Installs squadrn from a GitHub release of hoangthaininh/squadrn-cli.
#
#   curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
#   curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh -s latest
#
# The first installs the stable channel: the release the Homebrew cask squadrn has, about a
# week old and without a known regression. latest installs the newest release, as the cask
# squadrn@latest does (ADR 0052).
#
# It checks the signature of checksums.txt with cosign when cosign is installed, then the
# SHA-256 of the archive against checksums.txt, and installs nothing when either is wrong.
# The binary goes to ~/.local/bin/squadrn, with an sqd link next to it; no sudo. A channel
# never replaces a newer squadrn there; SQUADRN_VERSION does.
#
#   SQUADRN_CHANNEL      stable (the default) or latest, as the argument does
#   SQUADRN_VERSION      install this version instead of a channel's, such as 1.2.0
#   SQUADRN_INSTALL_DIR  install into this folder instead of ~/.local/bin

set -eu

repo="hoangthaininh/squadrn-cli"
releases="https://github.com/$repo/releases"
# The stable channel's version is the one in this cask; github.com redirects to the raw file.
stable_cask="https://github.com/hoangthaininh/homebrew-tap/raw/main/Casks/squadrn.rb"
# The identity cosign checks: the release workflow of this repository at the release's tag.
# The file name release.yml is part of that contract.
workflow="https://github.com/$repo/.github/workflows/release.yml@refs/tags/"
issuer="https://token.actions.githubusercontent.com"

say() { printf '%s\n' "$*"; }
warn() { printf 'warning: %s\n' "$*" >&2; }
die() {
	printf 'error: %s\n' "$*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || die "$1 is not installed; the installer needs it"
}

fetch() {
	curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o "$2" "$1" ||
		die "could not download $1; the releases are listed at $releases"
}

# latest prints the version of the newest release, read from the redirect of releases/latest.
# With only pre-releases published, GitHub redirects to the list of releases instead.
latest() {
	url=$(curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o /dev/null -w '%{url_effective}' "$releases/latest") ||
		die "could not find the latest release at $releases/latest"
	case "$url" in
	*/releases/tag/*) printf '%s\n' "${url##*/releases/tag/}" ;;
	*/releases | */releases/)
		printf '%s\n' "error: squadrn has no stable release yet, only pre-releases for testing." \
			"To install a pre-release, pick its version at $releases and run:" \
			"  curl -fsSL $releases/download/v<version>/install.sh | SQUADRN_VERSION=<version> sh" >&2
		exit 1
		;;
	*) die "could not find the latest release at $releases/latest" ;;
	esac
}

# stable prints the version of the stable channel, read from the version line of its cask.
stable() {
	cask=$(curl --proto '=https' --tlsv1.2 -fsSL --retry 3 "$stable_cask") ||
		die "could not read the stable version from $stable_cask; to install the newest release instead, run the installer with: sh -s latest"
	v=$(printf '%s\n' "$cask" | awk -F'"' '/^[ \t]*version "/ { print $2; exit }')
	[ -n "$v" ] || die "the stable cask at $stable_cask has no version line"
	printf '%s\n' "$v"
}

# is_squadrn says whether an sqd found before this install is a link to a squadrn binary, as
# Homebrew's cask and make install-local make. It reads the link only and does not run it.
is_squadrn() {
	[ -L "$1" ] || return 1
	case "$(readlink "$1")" in
	squadrn | */squadrn) return 0 ;;
	esac
	return 1
}

# installed_version prints the version of the squadrn at $1, the file this install replaces, or
# nothing when it is not a squadrn that names one. It is the only installed program the
# installer runs.
installed_version() {
	[ -f "$1" ] && [ -x "$1" ] || return 0
	{ "$1" version </dev/null || :; } 2>/dev/null |
		awk 'NR == 1 && $1 == "squadrn" && $2 ~ /^[0-9]+[.][0-9]+[.][0-9]+/ { print $2 }'
}

# newer says whether version $1 is newer than release $2, by their three numbers: a
# pre-release of the same version is not.
newer() {
	awk -v a="$1" -v b="$2" 'BEGIN {
		split(a, x, /[.+-]/); split(b, y, /[.+-]/)
		for (i = 1; i <= 3; i++) if (x[i] + 0 != y[i] + 0) exit !(x[i] + 0 > y[i] + 0)
		exit 1
	}'
}

# refuse_downgrade stops when the squadrn in $1 is newer than $2, the release of channel $3:
# stable is a week behind latest, so installing it over latest would go back (ADR 0059).
refuse_downgrade() {
	old=$(installed_version "$1/squadrn")
	if [ -z "$old" ] || ! newer "$old" "$2"; then
		return 0
	fi
	script="curl -fsSL $releases/latest/download/install.sh"
	{
		say "error: squadrn $old in $1 is newer than $2, the $3 release; nothing was installed"
		if [ "$3" = stable ]; then
			say "To install the newest release, run:"
			say "  $script | sh -s latest"
		fi
		say "To go back to $2, run:"
		say "  $script | SQUADRN_VERSION=$2 sh"
	} >&2
	exit 1
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print $1}'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{print $1}'
	else
		die "neither sha256sum nor shasum is installed; the installer needs one to check the download"
	fi
}

main() {
	need uname
	need curl
	need tar
	need awk
	need mktemp
	case "${HOME:-}" in
	/*) ;;
	*) die "HOME is not set to an absolute path" ;;
	esac

	os=$(uname -s)
	case "$os" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) die "squadrn runs on macOS and Linux, not on $os" ;;
	esac
	arch=$(uname -m)
	case "$arch" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) die "squadrn runs on amd64 and arm64, not on $arch" ;;
	esac
	# A shell under Rosetta reports x86_64 on an Apple silicon Mac; install the native build.
	# sysctl lives in /usr/sbin, which a minimal PATH may leave out.
	if [ "$os" = darwin ] && [ "$arch" = amd64 ] &&
		[ "$({ sysctl -n sysctl.proc_translated || /usr/sbin/sysctl -n sysctl.proc_translated; } 2>/dev/null)" = 1 ]; then
		say "This shell runs under Rosetta; installing the arm64 build."
		arch=arm64
	fi

	channel=${1:-${SQUADRN_CHANNEL:-stable}}
	case "$channel" in
	stable | latest) ;;
	*) die "\"$channel\" is not a channel; use stable or latest" ;;
	esac
	version=${SQUADRN_VERSION:-}
	if [ -z "$version" ] && [ "$channel" = latest ]; then
		version=$(latest)
	elif [ -z "$version" ]; then
		version=$(stable)
	fi
	version=${version#v}
	# The version goes into URLs and into the identity cosign checks: digits, dots, and a
	# pre-release or build suffix, nothing else.
	case "$version" in
	*[!0-9A-Za-z.+-]* | "") die "\"$version\" is not a squadrn version such as 1.2.0" ;;
	[0-9]*.[0-9]*.[0-9]*) ;;
	*) die "\"$version\" is not a squadrn version such as 1.2.0" ;;
	esac

	dir=${SQUADRN_INSTALL_DIR:-$HOME/.local/bin}
	while [ "$dir" != / ] && [ "${dir%/}" != "$dir" ]; do
		dir=${dir%/}
	done
	case "$dir" in
	/*) ;;
	*) die "SQUADRN_INSTALL_DIR must be an absolute path" ;;
	esac
	[ -n "${SQUADRN_VERSION:-}" ] || refuse_downgrade "$dir" "$version" "$channel"

	tmp=$(mktemp -d 2>/dev/null || mktemp -d -t squadrn)
	trap 'rm -rf "$tmp"' EXIT
	trap 'exit 1' HUP INT TERM

	archive="squadrn_${version}_${os}_${arch}.tar.gz"
	url="$releases/download/v$version"
	say "Downloading squadrn $version for $os/$arch..."
	fetch "$url/$archive" "$tmp/$archive"
	fetch "$url/checksums.txt" "$tmp/checksums.txt"
	fetch "$url/checksums.txt.sigstore.json" "$tmp/checksums.txt.sigstore.json"

	if command -v cosign >/dev/null 2>&1; then
		if ! cosign verify-blob \
			--certificate-identity "$workflow"v"$version" \
			--certificate-oidc-issuer "$issuer" \
			--bundle "$tmp/checksums.txt.sigstore.json" \
			"$tmp/checksums.txt" >"$tmp/cosign.log" 2>&1; then
			cat "$tmp/cosign.log" >&2
			die "the signature of checksums.txt is not from the release workflow of v$version; nothing was installed"
		fi
		say "Signature of checksums.txt: verified."
	else
		warn "cosign is not installed, so the signature of checksums.txt was not checked;" \
			"the checksum below catches a damaged download, not a forged release"
	fi

	want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1; n++ } END { if (n != 1) exit 1 }' "$tmp/checksums.txt") ||
		die "checksums.txt has no single entry for $archive; nothing was installed"
	case "$want" in
	*[!0-9a-f]* | "") die "checksums.txt has no valid SHA-256 for $archive; nothing was installed" ;;
	esac
	[ ${#want} -eq 64 ] || die "checksums.txt has no valid SHA-256 for $archive; nothing was installed"
	got=$(sha256 "$tmp/$archive")
	if [ "$got" != "$want" ]; then
		rm -f "$tmp/$archive"
		die "the checksum of $archive does not match checksums.txt; nothing was installed"
	fi
	say "Checksum of $archive: verified."

	mkdir "$tmp/x"
	tar -xzf "$tmp/$archive" -C "$tmp/x" squadrn || die "$archive has no squadrn binary; nothing was installed"
	if [ -L "$tmp/x/squadrn" ] || [ ! -f "$tmp/x/squadrn" ]; then
		die "squadrn in $archive is not a regular file; nothing was installed"
	fi

	mkdir -p "$dir"
	new="$dir/.squadrn.new.$$"
	trap 'rm -rf "$tmp"; rm -f "$new"' EXIT
	cp "$tmp/x/squadrn" "$new"
	chmod 755 "$new"
	mv -f "$new" "$dir/squadrn"
	say "Installed squadrn $version to $dir/squadrn."

	name=sqd
	link="$dir/sqd"
	if [ -L "$link" ] && [ "$(readlink "$link")" = squadrn ]; then
		: # this installer's link from before
	elif [ -e "$link" ] || [ -L "$link" ]; then
		if is_squadrn "$link"; then
			warn "$link links to another squadrn, $(readlink "$link"), which sqd keeps running;" \
				"this one is installed as squadrn only"
		else
			warn "$link is another program; squadrn is installed as squadrn only"
		fi
		name=squadrn
	elif other=$(command -v sqd 2>/dev/null) && [ -n "$other" ]; then
		if is_squadrn "$other"; then
			warn "$other is another squadrn install, such as Homebrew's, which sqd keeps running;" \
				"this one is installed as squadrn only"
		else
			warn "$other is another program named sqd; squadrn is installed as squadrn only"
		fi
		name=squadrn
	else
		ln -s squadrn "$link"
	fi

	# sqd init is the first step in the docs: it asks for a team profile or starts from a
	# template. Off PATH, the full path works now.
	case ":${PATH:-}:" in
	*":$dir:"*) say "Next: $name init" ;;
	*)
		# The line goes into a startup file: written with $HOME, like the docs show it.
		shown=$dir
		case "$dir" in
		"$HOME"/*) shown="\$HOME/${dir#"$HOME"/}" ;;
		esac
		say "$dir is not on your PATH. Add this line to your shell's startup file:"
		say "  export PATH=\"$shown:\$PATH\""
		say "Next: $dir/$name init"
		;;
	esac
}

main "$@"
