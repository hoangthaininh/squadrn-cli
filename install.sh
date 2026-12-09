#!/bin/sh
# Installs squadrn from a GitHub release of hoangthaininh/squadrn-cli.
#
#   curl -fsSL https://github.com/hoangthaininh/squadrn-cli/releases/latest/download/install.sh | sh
#
# It checks the signature of checksums.txt with cosign when cosign is installed, then the
# SHA-256 of the archive against checksums.txt, and installs nothing when either is wrong.
# The binary goes to ~/.local/bin/squadrn, with an sqd link next to it; no sudo.
#
#   SQUADRN_VERSION      install this version instead of the latest, such as 1.2.0
#   SQUADRN_INSTALL_DIR  install into this folder instead of ~/.local/bin

set -eu

repo="hoangthaininh/squadrn-cli"
releases="https://github.com/$repo/releases"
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

	version=${SQUADRN_VERSION:-}
	if [ -z "$version" ]; then
		version=$(latest)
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
		warn "$link is another program; squadrn is installed as squadrn only"
		name=squadrn
	elif other=$(command -v sqd 2>/dev/null) && [ -n "$other" ]; then
		warn "$other is another program named sqd; squadrn is installed as squadrn only"
		name=squadrn
	else
		ln -s squadrn "$link"
	fi

	# sqd init --template is the first step in the docs; off PATH, the full path works now.
	case ":${PATH:-}:" in
	*":$dir:"*) say "Next: $name init --template" ;;
	*)
		say "$dir is not on your PATH. Add this line to your shell's startup file:"
		say "  export PATH=\"$dir:\$PATH\""
		say "Next: $dir/$name init --template"
		;;
	esac
}

main "$@"
