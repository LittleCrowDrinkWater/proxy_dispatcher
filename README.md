# proxy_dispatcher

把机场订阅、分享链接和其他代理客户端的本地端口统一登记成「出口」，按服务选择使用哪一个。流量转发由 [mihomo](https://github.com/MetaCubeX/mihomo) 完成。

当前处于早期开发阶段：可以登记出口、持续检测并按服务自动切换，包括识别端口正常但流量已经变成直连的情况。所有出口都失效时拒绝请求，不会改为直连。TUN 刚刚完成，还没有长时间使用过。

## 使用

需要 Go 1.27 和 mihomo 可执行文件。

```powershell
Copy-Item config.example.yaml config.yaml   # 然后填写 mihomo 位置和代理来源
go build -o bin/ ./cmd/proxy_dispatcher
bin\proxy_dispatcher.exe check              # 只校验配置
bin\proxy_dispatcher.exe run                # 启动，按 Ctrl+C 结束
```

启动后点击通知区域的图标，或者用浏览器打开 <http://127.0.0.1:17901>。打开「系统代理」开关，浏览器等程序就会自动经过这里，退出时恢复原来的设置。命令行程序不看系统代理，可以打开「TUN」开关接管全机流量，或者把代理设为 `127.0.0.1:17900`。页面只能在本机打开，还可以：

- 查看每个服务正在使用的出口、实时速度和切换原因，测试常用网站能否连上、走了哪个出口。
- 节点失效后通常十几秒内换走；换之前比较几个候选的下载快慢，不会换到延迟低但很慢的节点。
- 调整来源的优先顺序，例如自动选择时先用 Ninja、再用机场；展开来源可以看到它的全部节点。
- 手动切换出口：选定后固定使用，失效时自动换到可用的出口，随时可以恢复自动。
- 指定某个网站、程序或 IP 段走哪个服务，或者直连、屏蔽，马上生效，不用重启；也可以从一条连接直接设置。
- 在首页添加和编辑服务，例如给视频网站单独选一批节点：指定哪些网站和程序使用它，选择切换方式、灵敏度和可以使用的地区、节点。
- 查看每条连接的程序、规则和流量并断开它，查看规则命中情况和运行日志。
- 在「设置」里改代理端口、页面端口、国内直连、直连使用的网卡和 DNS 等，不用编辑配置文件。端口被其他程序占用时，页面会说明是哪个程序，也可以直接换一个。

第一次打开 TUN 时 Windows 会请你授权，之后不再询问。打开之前要先关掉其他客户端的 TUN。授权后会在 `C:\Program Files\proxy_dispatcher` 放两个文件，并登记计划任务 `\ProxyDispatcher\core_host`，不再使用时先关闭 TUN，再运行 `bin\proxy_dispatcher.exe uninstall_tun` 删除。

如果断电后重新开机打不开网页，启动本程序，或者双击 `scripts\restore_network.cmd`。

在配置里填写 `launch`，本程序会在后台启动 Ninja 等客户端，不显示它们的窗口和图标。需要开机启动时，用任务计划程序等工具在登录后运行 `proxy_dispatcher.exe run`，并关掉这些客户端自己的开机启动。

`config.yaml` 和 `data` 目录包含订阅地址等敏感信息，已被 git 忽略。

## 开发

```powershell
go test ./...
$env:MIHOMO_PATH = "C:\path\to\mihomo.exe"; go test ./...   # 同时运行需要 mihomo 的集成测试
node --test "internal/web/script_test/*.mjs"                 # 页面脚本的测试，需要 Node.js 22
```

设计说明见 [docs/design.md](docs/design.md)。
