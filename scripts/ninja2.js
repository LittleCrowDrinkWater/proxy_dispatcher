// Ninja 2.0 → 覆写增强 → 脚本。端口顺序由同一个隐藏组传给调度器。
function main(config) {
  const names = config.proxies.map(node => node.name)
    .filter(name => !/实时负载|剩余|到期|官网|网址|套餐|防失联|超时|^-+$/.test(name))
    .sort();
  if (!names.length || names.length > 128 || new Set(names).size !== names.length) {
    throw new Error("Ninja 需要 1 至 128 个名称不同的节点");
  }
  const listeners = names.map((name, index) => ({
    name: "pd_ninja2_" + index,
    type: "socks",
    listen: "127.0.0.1",
    port: 28651 + index,
    udp: true,
    proxy: name,
    // 端口被另一个节点复用时，尚未刷新的调度器会认证失败，避免走错节点。
    users: [{ username: "dispatcher", password: name }],
  }));
  config.listeners = (config.listeners || []).concat(listeners);
  config["proxy-groups"].push({
    name: "PD_NINJA2", type: "select", hidden: true, proxies: names,
  });
  return config;
}
