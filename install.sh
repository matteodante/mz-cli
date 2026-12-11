#!/bin/sh
set -eu

REPO="${MZ_REPO:-matteodante/mz-cli}"
INSTALL_DIR="${MZ_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${MZ_VERSION:-latest}"

need() {
	if ! command -v "$1" >/dev/null 2>&1; then
		echo "error: required command '$1' not found" >&2
		exit 1
	fi
}

detect_os() {
	case "$(uname -s)" in
		Linux*)               echo "linux" ;;
		Darwin*)              echo "darwin" ;;
		MINGW*|MSYS*|CYGWIN*) echo "windows" ;;
		*)
			echo "error: unsupported OS '$(uname -s)'. Use 'go install github.com/${REPO}/cmd/mz@${VERSION}'." >&2
			exit 1
			;;
	esac
}

detect_arch() {
	case "$(uname -m)" in
		x86_64|amd64)  echo "amd64" ;;
		arm64|aarch64) echo "arm64" ;;
		*)
			echo "error: unsupported architecture '$(uname -m)'. Use 'go install github.com/${REPO}/cmd/mz@${VERSION}'." >&2
			exit 1
			;;
	esac
}

verify_sha256() {
	file="$1"
	expected="$2"
	if command -v sha256sum >/dev/null 2>&1; then
		actual="$(sha256sum "$file" | awk '{print $1}')"
	elif command -v shasum >/dev/null 2>&1; then
		actual="$(shasum -a 256 "$file" | awk '{print $1}')"
	else
		echo "error: sha256sum or shasum is required to verify release checksums" >&2
		exit 1
	fi
	if [ "$actual" != "$expected" ]; then
		echo "error: checksum mismatch for $file (expected $expected, got $actual)" >&2
		exit 1
	fi
}

download_asset() {
	url="$1"
	dest="$2"
	case "$url" in
		file://*)
			if curl -fsSL "$url" -o "$dest" 2>/dev/null; then
				echo "200"
			else
				echo "404"
			fi
			;;
		*)
			curl -sSL -w "%{http_code}" -o "$dest" "$url" || echo "000"
			;;
	esac
}

extract_zip() {
	archive="$1"
	dest="$2"
	if command -v unzip >/dev/null 2>&1; then
		unzip -oq "$archive" -d "$dest"
	elif command -v powershell.exe >/dev/null 2>&1; then
		win_arch="$archive"
		win_dest="$dest"
		if command -v cygpath >/dev/null 2>&1; then
			win_arch="$(cygpath -w "$archive")"
			win_dest="$(cygpath -w "$dest")"
		fi
		powershell.exe -NoProfile -Command "Expand-Archive -LiteralPath '$win_arch' -DestinationPath '$win_dest' -Force"
	else
		echo "error: unzip or powershell.exe is required to extract ${archive}" >&2
		exit 1
	fi
}

main() {
	need curl
	need install

	os="$(detect_os)"
	arch="$(detect_arch)"
	if [ "$os" = "windows" ]; then
		asset="mz_windows_${arch}.zip"
		bin_name="mz.exe"
	else
		need tar
		asset="mz_${os}_${arch}.tar.gz"
		bin_name="mz"
	fi

	if [ "$VERSION" = "latest" ]; then
		base_url="${MZ_DOWNLOAD_BASE:-https://github.com/${REPO}/releases/latest/download}"
	else
		base_url="${MZ_DOWNLOAD_BASE:-https://github.com/${REPO}/releases/download/${VERSION}}"
	fi

	tmpdir="$(mktemp -d)"
	trap 'rm -rf "$tmpdir"' EXIT

	http_code="$(download_asset "${base_url}/${asset}" "${tmpdir}/${asset}")"

	if [ "$http_code" = "200" ]; then
		sum_code="$(download_asset "${base_url}/checksums.txt" "${tmpdir}/checksums.txt")"
		if [ "$sum_code" != "200" ]; then
			echo "error: failed to download checksums.txt (status ${sum_code})" >&2
			exit 1
		fi
		expected="$(awk -v name="$asset" '$2 == name || $2 == ("*" name) {print $1; exit}' "${tmpdir}/checksums.txt")"
		if [ -z "$expected" ]; then
			echo "error: no checksum entry found for ${asset} in checksums.txt" >&2
			exit 1
		fi
		verify_sha256 "${tmpdir}/${asset}" "$expected"
		if [ "$os" = "windows" ]; then
			extract_zip "${tmpdir}/${asset}" "$tmpdir"
		else
			tar -xzf "${tmpdir}/${asset}" -C "$tmpdir"
		fi
		if [ ! -f "${tmpdir}/${bin_name}" ]; then
			echo "error: archive ${asset} did not contain ${bin_name}" >&2
			exit 1
		fi
		mkdir -p "$INSTALL_DIR"
		install -m 755 "${tmpdir}/${bin_name}" "${INSTALL_DIR}/${bin_name}"
		echo "Installed ${bin_name} to ${INSTALL_DIR}/${bin_name}"
	elif [ "$http_code" = "404" ]; then
		if command -v go >/dev/null 2>&1; then
			echo "No prebuilt release found for ${os}/${arch} (${VERSION}); installing with go..."
			mkdir -p "$INSTALL_DIR"
			GOBIN="$INSTALL_DIR" go install "github.com/${REPO}/cmd/mz@${VERSION}"
			echo "Installed ${bin_name} to ${INSTALL_DIR}/${bin_name}"
		else
			echo "error: no prebuilt release found at ${base_url}/${asset} and 'go' is not installed." >&2
			exit 1
		fi
	else
		echo "error: failed to download ${base_url}/${asset} (status ${http_code})" >&2
		exit 1
	fi

	case ":${PATH}:" in
		*":${INSTALL_DIR}:"*) ;;
		*)
			echo "Add ${INSTALL_DIR} to your PATH:"
			echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
			;;
	esac
}

main "$@"
