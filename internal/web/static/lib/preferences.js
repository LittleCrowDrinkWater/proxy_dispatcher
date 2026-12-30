export const preferenceProblems = {
  port_invalid: "端口要填 1024 到 65535 之间的数字。",
  ports_equal: "代理端口和页面端口不能相同。",
  port_of_source: "这个端口是其他代理客户端用的，请换一个。",
  web_port_blocked: "浏览器不允许打开这个端口上的网页，页面端口请换一个。",
  listen_port_taken: "代理端口正被其他程序使用，或者被 Windows 保留了，请换一个。",
  web_port_taken: "页面端口正被其他程序使用，或者被 Windows 保留了，请换一个。",
  server_invalid: "DNS 要填 IP 地址，例如 223.5.5.5 或 https://223.5.5.5/dns-query，最多 8 个。",
  geo_database_missing: "IP 数据库没有下载成功，暂时不能让国内网站直连。请确认网络正常后再试。",
};

// 输入框里的内容，端口和 DNS 都是文字
export function formOf(values) {
  return { ...values, listen_port: String(values.listen_port), web_port: String(values.web_port), direct_dns: values.direct_dns.join(" ") };
}

export function readForm(form) {
  return { ...form, listen_port: readPort(form.listen_port), web_port: readPort(form.web_port), direct_dns: form.direct_dns.split(/[\s,，、;；]+/).filter(Boolean) };
}

// 内容不是数字时返回零，由后端说明原因
function readPort(text) {
  return /^\d{1,5}$/.test(text.trim()) ? Number(text) : 0;
}

export function changedFields(values, original) {
  return Object.keys(original).filter((name) => JSON.stringify(values[name]) !== JSON.stringify(original[name]));
}

export function explainFailure(failure) {
  const known = Object.entries(preferenceProblems).find(([problem]) => failure.endsWith(problem));
  return known ? known[1] : `原因：${failure}`;
}
