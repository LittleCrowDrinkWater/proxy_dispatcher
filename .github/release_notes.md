## 怎么使用

1. 下载 `proxy_dispatcher_…_windows_amd64.zip`，解压到一个固定的文件夹，不要放在 `C:\Program Files` 里。
2. 双击 `proxy_dispatcher.exe`，浏览器会打开本机的页面。Windows 提示“已保护你的电脑”时，点“更多信息”，再点“仍要运行”：程序没有购买代码签名证书。
3. 在页面上添加来源，再打开系统代理或 TUN。

**更新**：从 v0.4.0 开始，在「设置」里点「检查更新」就可以。v0.3.0 和更早的版本要手动更新：在「设置」里退出程序，解压后覆盖原来的文件，再双击启动。来源、规则和设置都在 `data` 文件夹里，会保留下来。

需要 64 位的 Windows 10 或 11。包里带有 [mihomo](https://github.com/MetaCubeX/mihomo)（GPL-3.0，没有修改），许可证和源码地址在 `licenses` 文件夹里。
