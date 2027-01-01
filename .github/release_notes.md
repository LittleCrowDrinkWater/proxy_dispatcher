## v0.4.0 的变化

- 支持 Ninja 2.0 按节点切换，保留旧版 NinjaDesktop 支持。首次接入请按 README 配置本机控制器，并在 Ninja 中应用随包提供的 `scripts/ninja2.js`。
- 服务名称可以包含单词间的空格。README 提供了 ChatGPT、OpenAI API 和 Codex 共用出口的配置示例。
- 可以在页面删除服务，并恢复配置文件里删除过的服务。
- 在设置中检查和安装后续版本。

## 怎么使用

1. 下载 `proxy_dispatcher_…_windows_amd64.zip`，解压到一个固定的文件夹，不要放在 `C:\Program Files` 里。
2. 双击 `proxy_dispatcher.exe`，浏览器会打开本机的页面。Windows 提示“已保护你的电脑”时，点“更多信息”，再点“仍要运行”：程序没有购买代码签名证书。
3. 在页面上添加来源，再打开系统代理或 TUN。

**更新**：从 v0.4.0 开始，在「设置」里点「检查更新」就可以。v0.3.0 和更早的版本要手动更新：在「设置」里退出程序，解压后覆盖原来的文件，再双击启动。来源、规则和设置都在 `data` 文件夹里，会保留下来。

需要 64 位的 Windows 10 或 11。包里带有 [mihomo](https://github.com/MetaCubeX/mihomo)（GPL-3.0，没有修改），许可证和源码地址在 `licenses` 文件夹里。
