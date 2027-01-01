export const uses = { automatic: "自动", manual: "仅手动", never: "不用" };

export const directUses = { first: "优先使用", last: "其他都失效时才用", manual: "仅手动", never: "不用" };

export const serviceProblems = {
  settings_invalid: "设置的内容不对，请刷新页面后再试。",
  nothing_automatic: "至少要留一个可以自动选择的出口，否则这个服务会一直拒绝请求。",
  name_invalid: "名称只能用英文字母、数字和下划线，单词之间可以用一个空格。",
  name_taken: "已经有同名的服务了，大小写不同也算同名。",
  too_many_services: "最多 20 个服务，请先删除一些。",
  service_configured: "这个服务写在 config.yaml 里，不能在页面上改名。",
  service_default: "没有其他规则匹配的流量都使用这个服务，不能删除。",
  service_region_limited: "这个服务负责检查 Claude 支持的地区，不能删除。",
};

// 保存前先检查名称：设置和名称分两步提交，名称不对时不能只保存了一半
export function renameProblem(name, renamed, services) {
  if (renamed === name) return "";
  if (!/^[A-Za-z0-9_]+( [A-Za-z0-9_]+)*$/.test(renamed)) return serviceProblems.name_invalid;
  const isTaken = services.some((service) => service.name !== name && service.name.toLowerCase() === renamed.toLowerCase());
  return isTaken ? serviceProblems.name_taken : "";
}

// 单独设置过的节点优先，其次看地区，都没有时按「其他地区」
export function useOf(source, { label, region }) {
  return valueOf(source.nodes, label) ?? regionUse(source, region);
}

export function regionUse(source, region) {
  return valueOf(source.regions, region) ?? source.others;
}

export function nodeUse(source, label) {
  return valueOf(source.nodes, label) ?? "";
}

// 名称来自机场，可能和对象自带的属性重名
function valueOf(values, key) {
  return values && Object.hasOwn(values, key) ? values[key] : undefined;
}

// 地区改变后，里面单独设置过的节点也跟着改变，否则看起来没有生效
export function withRegion(scope, sourceName, region, use, outlets) {
  return withSource(scope, sourceName, (source) => {
    const labels = outlets.filter((outlet) => outlet.source === sourceName && outlet.region === region).map(({ label }) => label);
    const nodes = Object.fromEntries(Object.entries(source.nodes ?? {}).filter(([label]) => !labels.includes(label)));
    return region === "" ? { ...source, nodes, others: use } : { ...source, nodes, regions: { ...source.regions, [region]: use } };
  });
}

// use 为空时跟随地区
export function withNode(scope, sourceName, label, use) {
  return withSource(scope, sourceName, (source) => {
    const nodes = { ...source.nodes, [label]: use };
    if (!use) delete nodes[label];
    return { ...source, nodes };
  });
}

export function withWholeSource(scope, sourceName, use) {
  return withSource(scope, sourceName, () => ({ others: use, regions: {}, nodes: {} }));
}

function withSource(scope, name, change) {
  return { ...scope, sources: { ...scope.sources, [name]: change(scope.sources[name]) } };
}

// 节点多的地区在前，认不出地区的在最后
export function groupByRegion(outlets) {
  const groups = Map.groupBy(outlets, ({ region }) => region);
  if (!groups.has("")) groups.set("", []);
  return [...groups].sort(([left, leftOutlets], [right, rightOutlets]) => (left === "") - (right === "") || rightOutlets.length - leftOutlets.length || left.localeCompare(right));
}

export function countUses(scope, outlets, unsupportedRegions) {
  const counts = { automatic: 0, manual: 0, never: 0 };
  for (const outlet of outlets) {
    const source = scope.sources[outlet.source];
    if (source) counts[unsupportedRegions?.includes(outlet.region) ? "never" : useOf(source, outlet)]++;
  }
  return counts;
}

// 只提交用户改过的部分，其余继续跟随配置文件
export function changeOf(settings, draft) {
  return {
    policy: draft.policy ?? (settings.is_policy_custom ? settings.policy : ""),
    sensitivity: draft.sensitivity ?? settings.sensitivity,
    scope: draft.scope ?? (settings.is_scope_custom ? settings.scope : null),
  };
}

// 删除按钮第一次点击之后的文字。写在 config.yaml 里的可以恢复，在页面上添加的不行
export function deletionLabel({ is_added: isAdded }, ruleCount) {
  const effects = [];
  if (ruleCount > 0) effects.push(`指向它的 ${ruleCount} 条规则会失效`);
  if (!isAdded) effects.push("以后可以在「添加服务」里恢复");
  return ["再点一次删除", ...effects].join("，");
}
