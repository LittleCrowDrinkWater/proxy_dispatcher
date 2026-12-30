# 下载测试过的 mihomo 版本，核对校验值之后放到指定的文件夹。
# 用 compatible 版本：其他版本需要较新的 CPU 指令，在旧电脑上打不开
param([Parameter(Mandatory)][string]$Destination)
$ErrorActionPreference = 'Stop'
# 不关掉进度条的话，Windows PowerShell 下载会慢很多
$ProgressPreference = 'SilentlyContinue'

$version = 'v1.19.35'
$archive_name = "mihomo-windows-amd64-compatible-$version.zip"
$checksum = 'ef7dd4dfd66a3c0f89325b6a69a946ca0962f5419c2e35df70d64647cde5dc6a'

$folder = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
New-Item -ItemType Directory -Path $folder | Out-Null
try {
    $archive = Join-Path $folder $archive_name
    Invoke-WebRequest -UseBasicParsing -Uri "https://github.com/MetaCubeX/mihomo/releases/download/$version/$archive_name" -OutFile $archive
    $actual = (Get-FileHash -Algorithm SHA256 -Path $archive).Hash
    if ($actual -ne $checksum) { throw "The checksum of $archive_name does not match: $actual" }
    Expand-Archive -Path $archive -DestinationPath $folder
    $program = @(Get-ChildItem -Path $folder -Filter '*.exe')
    if ($program.Count -ne 1) { throw "Expected one program in $archive_name, found $($program.Count)" }
    New-Item -ItemType Directory -Force -Path $Destination | Out-Null
    Copy-Item -Path $program[0].FullName -Destination (Join-Path $Destination 'mihomo.exe')
}
finally {
    Remove-Item -Recurse -Force -Path $folder
}
Write-Output "mihomo $version"
