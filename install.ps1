$ErrorActionPreference = "Stop"

$repo = if ($env:MZ_REPO) { $env:MZ_REPO } else { "matteodante/mz-cli" }
$version = if ($env:MZ_VERSION) { $env:MZ_VERSION } else { "latest" }
$installDir = if ($env:MZ_INSTALL_DIR) { $env:MZ_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Programs\mz" }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
	"ARM64" { "arm64" }
	default { "amd64" }
}
$asset = "mz_windows_${arch}.zip"
$baseUrl = if ($env:MZ_DOWNLOAD_BASE) {
	$env:MZ_DOWNLOAD_BASE
} elseif ($version -eq "latest") {
	"https://github.com/${repo}/releases/latest/download"
} else {
	"https://github.com/${repo}/releases/download/${version}"
}

$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("mz-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmpDir | Out-Null

try {
	$zipPath = Join-Path $tmpDir $asset
	$sumPath = Join-Path $tmpDir "checksums.txt"

	Invoke-WebRequest -UseBasicParsing -Uri "${baseUrl}/${asset}" -OutFile $zipPath
	Invoke-WebRequest -UseBasicParsing -Uri "${baseUrl}/checksums.txt" -OutFile $sumPath

	$expected = $null
	foreach ($line in Get-Content $sumPath) {
		$parts = ($line.Trim() -split "\s+")
		if ($parts.Length -ge 2 -and ($parts[1] -eq $asset -or $parts[1] -eq "*$asset")) {
			$expected = $parts[0].ToLowerInvariant()
			break
		}
	}
	if (-not $expected) {
		throw "No checksum entry found for $asset in checksums.txt"
	}

	$actual = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash.ToLowerInvariant()
	if ($actual -ne $expected) {
		throw "Checksum mismatch for $asset (expected $expected, got $actual)"
	}

	Expand-Archive -LiteralPath $zipPath -DestinationPath $tmpDir -Force
	$srcBin = Join-Path $tmpDir "mz.exe"
	if (-not (Test-Path $srcBin)) {
		throw "Archive $asset did not contain mz.exe"
	}

	New-Item -ItemType Directory -Path $installDir -Force | Out-Null
	$destBin = Join-Path $installDir "mz.exe"
	Copy-Item -Path $srcBin -Destination $destBin -Force
	Write-Host "Installed mz.exe to $destBin"

	if (-not $env:MZ_NO_MODIFY_PATH) {
		$userPath = [Environment]::GetEnvironmentVariable("Path", "User")
		$entries = @()
		if ($userPath) {
			$entries = $userPath -split ";" | Where-Object { $_ -ne "" }
		}
		if ($entries -notcontains $installDir) {
			$newUserPath = if ($entries.Count -gt 0) { "$installDir;" + ($entries -join ";") } else { $installDir }
			[Environment]::SetEnvironmentVariable("Path", $newUserPath, "User")
			Write-Host "Added $installDir to your User PATH."
		}
		$sessionEntries = $env:Path -split ";" | Where-Object { $_ -ne "" }
		if ($sessionEntries -notcontains $installDir) {
			$env:Path = "$installDir;$env:Path"
		}
	}

	Write-Host "Run 'mz top' to verify, or 'mz mcp' to start the MCP server."
} finally {
	Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
