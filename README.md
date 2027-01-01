# proxy_dispatcher

在一台 Windows 电脑上同时管理多个代理来源：持续检测每个节点，失效时自动换到可用的，不同的网站可以使用不同的节点。

> **English:** A local dispatcher for Windows that registers proxy subscriptions, share links and local proxy clients as "outlets", detects silent failures (including a proxy that has quietly become a direct connection) and switches per service. Traffic is forwarded by [mihomo](https://github.com/MetaCubeX/mihomo). The web page and the documents are in Chinese.

![概览页，图中的节点是示例数据](docs/images/overview.png)

## 解决什么问题

- **多个代理只能开一个，坏了要手动换。** 机场订阅、分享链接和其他代理客户端的本地端口在这里统一登记成「出口」，由程序挑选和切换。
- **代理失效后可能悄悄变成直连。** 这时端口正常，国内网站也能打开，普通的健康检查发现不了。本程序每次都和真正的直连对照，能识别这种情况。
- **节点时好时坏，或者延迟低但很慢。** 除了能不能连上，还会统计近期的故障次数，换之前先比较几个候选的下载快慢。
- **不同的网站需要不同的节点。** 看视频只求快，账号类网站则希望地址尽量不变。每个服务可以单独选节点和切换方式。

所有出口都失效时会拒绝请求，不会悄悄改成直连。

## 功能

- **自动切换**：节点失效后通常十几秒内换走。灵敏度分「灵敏、标准、稳定」三档，每个服务单独设置。
- **手动切换**：可以固定使用某个节点，它失效时仍会自动换走，随时可以恢复自动。
- **分流规则**：指定某个网站、程序或 IP 段走哪个服务、直连或屏蔽，马上生效，不用重启。
- **三种入口**：本机端口（HTTP 和 SOCKS5 共用）、系统代理、TUN。
- **本地网页**：查看节点状态、切换原因、实时速度、每条连接和运行日志，上面的设置都可以在页面上改。
- **处理端口冲突**：端口被占用时说明是哪个程序，可以当场换一个。
- **在页面上管理来源**：粘贴订阅地址就能添加，不用重启；机场提供剩余流量和到期时间时一起显示。
- **需要你处理时才通知**：服务一直没有可用的节点、TUN 打不开或代理端口被占用时，弹出 Windows 通知，平时的切换不打扰。
- **手动测网速**：在节点上点一下，下载约 5 MB 得出速度。
- **减少泄露**：国外网站的域名经过代理查询，不交给国内的 DNS 服务商；可以禁止 Chrome 和 Edge 的网页通话功能绕过代理；「隐私」页能看到网站现在知道你的哪些信息。
- **换电脑**：把来源、服务和规则导出成一个文件，在另一台电脑上导入，可以设置有效期。
- **在页面上更新**：在「设置」页检查并换上新版本，来源和设置都保留，新版本启动不了时自动换回原来的。
- **开机启动**：在「设置」页打开，登录 Windows 后在后台运行，不会打开页面。

## 快速开始

需要 64 位的 Windows 10 或 11。

1. 在 [Releases](https://github.com/LittleCrowDrinkWater/proxy_dispatcher/releases) 下载 `proxy_dispatcher_…_windows_amd64.zip`，解压到一个固定的文件夹。不要放在 `C:\Program Files` 里，那里不能保存设置。[mihomo](https://github.com/MetaCubeX/mihomo) 已经包含在里面。
2. 双击 `proxy_dispatcher.exe`。它在后台启动，然后用浏览器打开本机的页面 <http://127.0.0.1:17901>。
3. 点「添加第一个来源」，粘贴订阅地址、分享链接，或者填其他代理客户端的端口。
4. 选一种入口：

   | 入口 | 适合 | 怎么用 |
   |---|---|---|
   | 系统代理 | 浏览器等大多数程序 | 在概览页打开开关，退出时恢复原来的设置 |
   | TUN | 命令行程序、游戏等不看系统代理的程序 | 在概览页打开开关，第一次需要授权 |
   | 本机端口 | 只让个别程序使用代理 | 把程序的代理设为 `127.0.0.1:17900` |

以后要打开页面，点击任务栏右边的图标，或者再双击一次程序。开机启动和退出在「设置」页里。

> 第一次打开时，Windows 可能提示「已保护你的电脑」，因为程序没有购买代码签名证书。点「更多信息」，再点「仍要运行」。想先确认文件没有被改动，可以运行 `Get-FileHash <文件名>`，和下载页面上 `.sha256` 文件里的值对照。

## 更新和卸载

**更新**：在「设置」页点「检查更新」，有新版本时再点「更新…」。

- 先下载并检查，这期间代理照常使用。换上新版本时会中断十几秒，然后页面自动刷新。
- 来源、规则和设置都在 `data` 文件夹里，会保留下来。包里的 mihomo 换了版本时，下次打开 TUN 要重新授权一次。
- 新版本不能使用现在的设置时不会更新；换上之后启动不了时，自动换回原来的版本。
- v0.3.0 和更早的版本没有这个功能，自己编译的版本也不能这样更新：在「设置」页退出程序，解压新的下载包，覆盖原来的文件，再双击启动。

**换一台电脑使用**：在原来的电脑上打开「设置」页，选好有效期后点「导出」，再在新电脑的「设置」页导入这个文件。

- 包括来源、服务、规则和来源的顺序，订阅文件的内容也一起带过去。端口、网卡、DNS 和 TUN 取决于所在的电脑，不包括在内。
- 新电脑上原来的设置会另存在 `data\before_import`。
- 其他代理软件（包括 Ninja）要在新电脑上另外安装、登录并打开。
- 文件没有加密。有效期只限制导入，过期之后打开文件仍然能看到订阅地址，用完请删掉。

**卸载**：在「设置」页关掉开机启动，用过 TUN 的先关掉它，退出程序，再在解压的文件夹里运行 `.\proxy_dispatcher.exe uninstall_tun`，最后删除文件夹。

## 自己编译

需要 [Go](https://go.dev/dl/) 1.27 或更新的版本。

```powershell
git clone https://github.com/LittleCrowDrinkWater/proxy_dispatcher.git
cd proxy_dispatcher
go build -o bin/ ./cmd/proxy_dispatcher
powershell -ExecutionPolicy Bypass -File scripts\download_core.ps1 -Destination bin   # 下载测试过的 mihomo 并核对校验值
bin\proxy_dispatcher.exe
```

运行 `powershell -ExecutionPolicy Bypass -File scripts\build_release.ps1`，可以在 `dist` 里生成完整的下载包。其他系统能编译，但没有测试过，系统代理、TUN 和托盘图标都不支持。

## 配置文件

不写配置文件也能使用，大部分设置都可以在页面上改。以下情况才需要：

- 按节点使用 Ninja，或者让本程序在后台启动其他代理客户端；
- 想把配置集中写在一个文件里，方便备份。

把 [config.example.yaml](config.example.yaml) 复制成 `config.yaml`，放在 `proxy_dispatcher.exe` 旁边，改好之后重新启动。全部配置项和说明都在那个文件里。在页面上改过的优先于配置文件，可以恢复成配置文件里的。

| 命令 | 作用 |
|---|---|
| `proxy_dispatcher.exe` | 在后台启动并打开页面，已经在运行就只打开页面 |
| `proxy_dispatcher.exe check` | 检查当前文件夹里的 `config.yaml` |
| `proxy_dispatcher.exe run` | 在当前窗口里运行，适合交给其他工具管理，按 Ctrl+C 结束 |

`check` 和 `run` 可以用 `-config` 指定其他位置的配置文件。

### 来源

除了在概览页点「添加来源」，也可以写在配置文件里，两边的来源一起使用：

| 类型 | 写法 | 说明 |
|---|---|---|
| 订阅地址 | `type: subscription` 加 `url` | 每 24 小时更新一次，也可以在页面上点「更新」 |
| 本地的 Clash 配置 | `type: subscription` 加 `path` | 读取其中的节点，文件变化后自动更新 |
| 分享链接 | `type: subscription` 加 `links` | 支持的协议以 mihomo 为准 |
| 其他代理客户端 | `type: local_proxy` 加 `endpoint` | 填它的本地端口，整个客户端作为一个出口 |
| NinjaDesktop 兼容版 | 再加上 `client: ninja` | 通过 9190 后台读取每个节点，只能写在配置文件里 |
| Ninja 2.0 焕新版 | 再加上 `client: ninja2` | 使用下面的脚本和本机外部控制器，支持按服务同时选择不同节点 |

### 接入 Ninja 2.0（Windows）

Ninja 负责账号登录、订阅更新和连接节点。调度器每分钟读取一次已生效的节点列表，分别检测和切换。两个程序都需要运行。

1. 在 Ninja 登录，打开专业模式。开启前请阅读提示，退出专业模式需要重置设置。关闭 Ninja 的系统代理、虚拟网卡和允许局域网连接，由调度器负责接管流量。
2. 在设置里把混合、SOCKS、HTTP 端口分别设为 `28797`、`28798`、`28799`。开启外部控制器，地址填 `127.0.0.1:29799`。把第三方面板密钥单独保存为调度器的 `data/ninja2_29799.key`，纯文本 UTF-8，只写密钥。换控制端口时同步修改文件名和 `client_address`。密钥不要分享或提交，迁移到其他电脑后要重新配置。
3. 将 [scripts/ninja2.js](scripts/ninja2.js) 内容粘贴到 Ninja 的「覆写增强 → 脚本」，保存并应用，启动内核。已有脚本时先备份，再合并为一个 `main(config)`。脚本会使用本机端口 28651–28778，最多 128 个节点。订阅更新后如果节点没有变化，可在 Ninja 重启内核加载最新订阅。
4. 在 `config.yaml` 的 `sources` 中加入下面的来源，已有旧版来源时直接替换原条目，保留原来的名称。要随调度器启动 Ninja，可增加 `launch.command` 指向本机的 `Ninja.exe`，并在 Ninja 开启「启动后自动连接」。

```yaml
sources:
  - name: ninja
    type: local_proxy
    client: ninja2
    endpoint: socks5://127.0.0.1:28797
    client_address: http://127.0.0.1:29799
```

如果缺少节点，请检查控制器端口、密钥和脚本。首次读取失败时该来源不提供出口，避免误用 Ninja 自己的直连规则。运行中读取失败会保留上一份列表，端口和节点名不再匹配时连接会失败。

### 服务

一个服务是一组网站，加上它可以使用的出口：

```yaml
services:
  - name: claude
    match: [claude.ai, claude.com, anthropic.com]
    policy: sticky
    outlets: [direct, "airport:美国|日本"]   # direct 是直连，冒号后面是节点名称的正则

  - name: chat gpt
    match: [chatgpt.com, openai.com, oaistatic.com, oaiusercontent.com]
    policy: sticky
    outlets: ["ninja:日本|美国|新加坡", "airport:日本|美国|新加坡"]

  - name: global
    match: [default]                          # 接收其他服务没有匹配到的流量，必须有且只有一个
    policy: prefer_order
    outlets: [ninja, airport]
```

| 切换方式 | 行为 |
|---|---|
| `prefer_order` | 先用排在前面的来源，它失效后换走，恢复一段时间再换回来。默认 |
| `lowest_latency` | 不分来源，有明显更快的就换 |
| `sticky` | 不失效就不换，适合不想经常换地址的账号类网站 |

包含 Claude 域名的服务，会先确认直连所在的地区受支持，才使用直连。

不需要的服务可以在页面上删除，写在 `config.yaml` 里的也可以，文件不会被修改，以后能在「添加服务」里恢复。包含 Claude 域名的服务和 `default` 所在的服务不能删除。

## 使用 TUN

- 打开之前先关掉其他代理客户端的 TUN，同一时间只能有一个。
- 第一次打开时 Windows 会请求授权，之后不再询问。只有 mihomo 以管理员权限运行，本程序不提权。
- 授权后会在 `C:\Program Files\proxy_dispatcher` 放两个文件，并登记计划任务 `\ProxyDispatcher\core_host`。不再使用时先关闭 TUN，再运行 `proxy_dispatcher.exe uninstall_tun` 删除它们。

## 常见问题

**打不开网页了怎么办？**
先在页面上关掉 TUN 和系统代理。页面也打不开时，双击 `scripts\restore_network.cmd`，它会关掉本程序的 TUN 并恢复 DNS。断电后重新开机打不开网页，启动一次本程序也能恢复。

**怎么开机启动？**
在「设置」页打开「开机启动」。登录时可能会闪过一个黑色窗口，属于正常现象。移动或者删除程序的文件夹之前先关掉它，移动之后再重新打开。如果让本程序启动其他代理客户端，要关掉它们自己的开机启动。

**主程序退出后还能上网吗？**
正常退出会恢复系统代理并结束 mihomo。异常退出时 mihomo 继续使用最后选中的节点，只是不再自动切换，下次启动会接管它。

**检测会用多少流量？**
空闲时大约每分钟几十 KB。每次切换之前，最多 3 个候选各下载 400 KB 用来比较快慢。手动测一次网速约 5 MB。

**日志在哪里？**
在 `data\logs` 里：`dispatcher.log` 是程序日志，写满 2 MB 换新文件，保留上一份；`core_日期_时间.log` 是 mihomo 前几次运行的日志，保留最近 5 份，正在写的是 `data\core.log`；`crash.log` 只在程序崩溃时才有内容。

**手机等其他设备能用吗？**
不能。代理端口没有密码，所以只在本机开放。

## 安全与隐私

- 代理端口、网页和 mihomo 的控制接口都只监听 `127.0.0.1`。
- `config.yaml` 和 `data` 目录里有订阅地址和密钥，已被 git 忽略，不要分享给别人。
- 页面上看不到已经保存的订阅地址，页面上的日志会隐藏网址里的路径、参数和账号。`data\logs` 里的 mihomo 日志是原文，会有访问失败的域名，发给别人之前请先检查。
- 不收集任何使用数据。会主动访问的只有你的订阅地址、检测和测网速用的公开网站、查询域名用的 DNS 服务器，以及 GitHub 上的 IP 数据库和域名名单。点「检查更新」时才访问 GitHub 的发布页面，不会自己检查。
- 国外网站的域名经过代理交给 Google、Cloudflare 和 Quad9 的 DNS 查询，它们看到的是节点的 IP。国内网站和局域网里的域名仍由「设置」里的直连 DNS 查询。
- 浏览器的网页通话功能（WebRTC）会绕过代理和 TUN，直接从网卡发送数据。实测网页得到麦克风权限后，能看到真实的公网 IP。在「隐私」页可以禁止，它修改的是 Chrome 和 Edge 的组策略，需要授权，网页上的视频会议可能因此变慢或者连不上。以后不再使用本程序时，先在这里关掉。
- 代理只能隐藏 IP。登录的账号、Cookie 和浏览器特征，网站照样能看到。节点的服务商知道你的 IP 和访问了哪些网站。

## 已知的限制

项目还在早期开发阶段，配置格式可能会变。下载包只有 64 位 x86 的版本，没有在 ARM 电脑上试过。以下几项还没有充分验证：

- TUN 长时间运行、休眠唤醒和切换 Wi-Fi。
- TUN 打开时添加、删除服务和来源，保存设置，以及在页面上更新。
- 通过订阅地址在线更新节点。只用本机的测试服务器验证过，还没有用多家机场试过。

## 开发

```powershell
go test ./...
$env:MIHOMO_PATH = "$PWD\bin\mihomo.exe"; go test ./...   # 同时运行需要 mihomo 的集成测试，要用绝对路径
node --test "internal/web/script_test/*.mjs"              # 页面脚本的测试，需要 Node.js 22
```

推送到 GitHub 和提交合并请求时，会自动在 Windows 上运行以上全部测试。推送 `v1.2.3` 这样的标签，会在测试通过后生成下载包，并建好一份发布草稿，由维护者确认后发布。

页面使用 Preact，没有编译步骤，修改脚本后重新编译 Go 程序即可。检测和切换的规则、代码结构以及各项设计的原因见 [docs/design.md](docs/design.md)。

欢迎提交 issue。附上日志之前，请先确认里面没有订阅地址和节点信息。

## 许可证

[MIT](LICENSE)。mihomo 使用 GPL-3.0，本项目只把它作为独立的程序运行，不使用它的代码；下载包里附带的是它没有修改过的官方版本，许可证和源码地址在 `licenses` 文件夹里。页面里的 Preact 和 htm 分别使用 MIT 和 Apache-2.0，见 [internal/web/static/vendor](internal/web/static/vendor/README.md)。
