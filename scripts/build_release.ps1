# 生成下载包 dist\proxy_dispatcher_<版本>_windows_amd64.zip 和它的校验文件。
# 版本号来自当前提交的 git 标签，没有标签时用 dev 加提交编号，只适合自己试用
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$root = Split-Path -Parent $PSScriptRoot
$output = Join-Path $root 'dist'
$package = Join-Path $output 'proxy_dispatcher'
$licenses = Join-Path $package 'licenses'

function Invoke-Tool {
    param([string]$Name, [string[]]$Arguments)
    $result = & $Name @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Name $Arguments failed with exit code $LASTEXITCODE" }
    return $result
}

function Save-File {
    param([string]$Uri, [string]$Path)
    Invoke-WebRequest -UseBasicParsing -Uri $Uri -OutFile $Path
}

Push-Location $root
try {
    # 上次留下的文件不能混进新的包里
    if (Test-Path $package) { Remove-Item -Recurse -Force -Path $package }
    foreach ($folder in $licenses, "$package\scripts", "$package\data") {
        New-Item -ItemType Directory -Force -Path $folder | Out-Null
    }

    $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
    Invoke-Tool go @('build', '-trimpath', '-ldflags=-s -w', '-o', "$package\proxy_dispatcher.exe", './cmd/proxy_dispatcher')
    $version = Invoke-Tool "$package\proxy_dispatcher.exe" @('version')

    $core_version = ((& "$PSScriptRoot\download_core.ps1" -Destination $package) -split ' ')[1]

    # 第一次启动时用户还没有代理，多半下载不到它们，所以随包附带
    foreach ($database in 'geoip.metadb', 'geosite.dat') {
        $address = "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/$database"
        Save-File $address "$package\data\$database"
        Save-File "$address.sha256sum" "$output\$database.sha256sum"
        $expected = ((Get-Content "$output\$database.sha256sum" -Raw).Trim() -split '\s+')[0]
        if ((Get-FileHash -Algorithm SHA256 -Path "$package\data\$database").Hash -ne $expected) { throw "The checksum of $database does not match" }
    }

    Copy-Item -Path README.md, LICENSE, config.example.yaml -Destination $package
    Copy-Item -Path scripts\restore_network.cmd, scripts\restore_network.ps1, scripts\ninja2.js -Destination "$package\scripts"

    Save-File "https://raw.githubusercontent.com/MetaCubeX/mihomo/$core_version/LICENSE" "$licenses\mihomo_license.txt"
    $go_root = Invoke-Tool go @('env', 'GOROOT')
    Copy-Item -Path "$go_root\LICENSE" -Destination "$licenses\go_license.txt"
    foreach ($module in 'golang.org/x/sys', 'go.yaml.in/yaml/v3', 'github.com/oschwald/maxminddb-golang/v2') {
        $folder = Invoke-Tool go @('list', '-m', '-f', '{{.Dir}}', $module)
        $prefix = $module -replace '[./]', '_'
        Copy-Item -Path "$folder\LICENSE" -Destination "$licenses\${prefix}_license.txt"
        if (Test-Path "$folder\NOTICE") { Copy-Item -Path "$folder\NOTICE" -Destination "$licenses\${prefix}_notice.txt" }
    }
    Copy-Item -Path internal\web\static\vendor\*_license.txt -Destination $licenses
    # GPL 要求在提供程序的地方说明怎么得到对应的源码
    @(
        "mihomo.exe is mihomo $core_version, an independent program under the GNU General Public License v3.0 (mihomo_license.txt)."
        "It is not modified. Its source code: https://github.com/MetaCubeX/mihomo/tree/$core_version"
        ''
        'data/geoip.metadb and data/geosite.dat come from https://github.com/MetaCubeX/meta-rules-dat (GPL-3.0).'
        ''
        'proxy_dispatcher.exe is under the MIT License. It contains the Go runtime, golang.org/x/sys, go.yaml.in/yaml/v3,'
        'github.com/oschwald/maxminddb-golang, Preact and htm,'
        'whose licenses are in this folder.'
    ) | Set-Content -Encoding ascii -Path "$licenses\README.txt"

    # 从模块缓存复制来的文件是只读的，用户更新时覆盖不了
    Get-ChildItem -Recurse -File -Path $package | ForEach-Object { $_.IsReadOnly = $false }
    $archive = "$output\proxy_dispatcher_${version}_windows_amd64.zip"
    Compress-Archive -Force -Path $package -DestinationPath $archive
    $hash = (Get-FileHash -Algorithm SHA256 -Path $archive).Hash.ToLower()
    # 用 LF 换行，否则 sha256sum -c 会把回车当成文件名的一部分
    [IO.File]::WriteAllText("$archive.sha256", "$hash  $(Split-Path -Leaf $archive)`n")
    Write-Output "$version $archive"
}
finally {
    Pop-Location
}
