# Ninja 的 TUN 开着时，网卡 DNS 为 198.18.0.2 属于正常状态，此时重置会导致断网
# 先取消 TUN 的开关再结束程序，否则它重新启动后又会打开
Remove-Item -Path (Join-Path $PSScriptRoot '..\data\tun.json') -ErrorAction SilentlyContinue
$core_host = Get-Process -Name 'proxy_dispatcher_core_host' -ErrorAction SilentlyContinue
if ($core_host) {
    Get-Process -Name 'proxy_dispatcher' -ErrorAction SilentlyContinue | Stop-Process -Force
    $core_host | Stop-Process -Force
    Write-Host '已关闭 proxy_dispatcher 的 TUN，需要时请重新启动 proxy_dispatcher'
    Start-Sleep -Seconds 2
}
$ninja_tun = Get-NetAdapter -Name 'ninja-tun' -ErrorAction SilentlyContinue | Where-Object Status -eq 'Up'
if (-not $ninja_tun) {
    Get-DnsClientServerAddress -AddressFamily IPv4 |
        Where-Object { $_.ServerAddresses -match '^198\.1[89]\.' } |
        ForEach-Object {
            Set-DnsClientServerAddress -InterfaceIndex $_.InterfaceIndex -ResetServerAddresses
            Write-Host "已重置 DNS：$($_.InterfaceAlias)"
        }
}
# 断电后系统代理可能仍指向没有运行的本机程序，浏览器会打不开任何网页
$settings_path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
$settings = Get-ItemProperty -Path $settings_path
if ($settings.ProxyEnable -eq 1 -and $settings.ProxyServer -match '^(127\.0\.0\.1|localhost):(\d+)$') {
    if (-not (Get-NetTCPConnection -State Listen -LocalPort $Matches[2] -ErrorAction SilentlyContinue)) {
        Set-ItemProperty -Path $settings_path -Name ProxyEnable -Value 0
        Write-Host "已关闭系统代理：$($settings.ProxyServer) 没有程序在使用"
    }
}
Clear-DnsClientCache
$answer = Resolve-DnsName -Name 'www.baidu.com' -Type A -DnsOnly -ErrorAction SilentlyContinue
if ($answer) { Write-Host '域名解析正常' } else { Write-Host '域名解析仍然失败，请断开并重新连接 Wi-Fi' }
