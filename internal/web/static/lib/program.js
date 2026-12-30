// describeAutostart 说明登录时会发生什么，note 是开关下面的说明
export function describeAutostart({ state, program }) {
  if (state === "other") return `现在登记的是另一份程序或另一份配置：${program}。打开后改成这一份。`;
  return "登录 Windows 后在后台启动，不会打开页面。只对你的账号有效，在任务管理器的「启动应用」里也能关掉。";
}

export function describeVersion(version) {
  if (version.startsWith("v")) return version;
  const [, revision] = version.split("-");
  return revision ? `自行编译，提交 ${revision}` : "自行编译";
}
