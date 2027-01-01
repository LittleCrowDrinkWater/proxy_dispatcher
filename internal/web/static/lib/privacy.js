import { countryTitle } from "./regions.js";

// 每一项是 { tone, text, note }，note 说明影响和办法

export function describeExit({ address, region, outlet }) {
  if (!address) return { tone: "critical", text: "检测网站打不开", note: "先确认现在能不能上网，再检查一次。" };
  const place = [address, region && countryTitle(region)].filter(Boolean).join(" · ");
  if (outlet === "direct") return { tone: "warning", text: place, note: "现在是直连，网站看到的就是你真实的 IP。" };
  return { tone: "good", text: place, note: "这是节点的 IP。单独指定了服务的网站，看到的是那个服务所用的节点。" };
}

export function describeDNS({ dns_route: route, dns_region: dnsRegion, is_dns_failing: isFailing, region }) {
  if (route === "node") return { tone: "good", text: "由节点查询", note: "你没有打开「国内网站直连」，本机不需要查询国外网站的域名。" };
  if (isFailing) {
    const advice = route === "proxy" ? "换一个节点再检查一次。一直这样的话，在设置里关掉「国外域名经过代理查询」。" : "检查设置里「直连使用的 DNS」能不能用。";
    return { tone: "critical", text: route === "proxy" ? "经过代理查询，但是没有应答" : "在本机直接查询，但是没有应答", note: `不常见的网站会打不开，或者要多等几秒。${advice}` };
  }
  const place = dnsRegion && countryTitle(dnsRegion);
  if (route === "proxy") return { tone: "good", text: "经过代理查询", note: `国内的 DNS 服务商看不到你访问了哪些国外网站。${place ? `网站从 DNS 推断你在${place}。` : ""}` };
  const consequence = dnsRegion && dnsRegion !== region ? `网站也能从 DNS 推断你在${place}。` : "";
  return { tone: "warning", text: "在本机直接查询", note: `DNS 服务商知道你的 IP，也知道你访问了哪些国外网站。${consequence}` };
}

// describeWebRTC 判断网页通话功能露出了什么。addresses 是每个地址的 { is_private, region }，canUseMicrophone 表示已经允许本页面使用麦克风
export function describeWebRTC(addresses, exitRegion, canUseMicrophone) {
  if (!addresses) return { tone: "idle", text: "这个浏览器没有网页通话功能", note: "" };
  const regions = [...new Set(addresses.filter((address) => !address.is_private).map((address) => address.region))];
  const isExpected = (region) => region !== "" && region === exitRegion;
  const scope = canUseMicrophone ? "这是允许过麦克风的网页能看到的。" : "这是普通网页能看到的，允许过麦克风的网页可能看到更多。";
  const leaked = regions.filter((region) => !isExpected(region));
  if (leaked.length > 0) {
    const places = leaked.map((region) => (region ? countryTitle(region) : "地区不明")).join("、");
    return { tone: "critical", text: `露出了另一个公网 IP（${places}）`, note: `它和网站看到的 IP 不在同一个地区，很可能是你真实的 IP。${scope}` };
  }
  if (addresses.some((address) => address.is_private)) return { tone: "warning", text: "露出了局域网 IP", note: `从它看不出你在哪里，但能用来辨认同一台电脑。${scope}` };
  if (regions.length > 0) return { tone: "good", text: "只看到节点所在地区的 IP", note: scope };
  return { tone: "good", text: "没有露出任何 IP", note: scope };
}

// describeTimeZone 比较现在的时差，不比较名称：同一个时差可以有很多名称
export function describeTimeZone(zone, region, now) {
  const own = offsetOf(zone, now);
  if (!region || !zonesOf(region).length) return { tone: "idle", text: own, note: "不知道网站看到的地区，没有办法比较。" };
  if (zonesOf(region).some((candidate) => offsetOf(candidate, now) === own)) return { tone: "good", text: `${own}，和${countryTitle(region)}一致`, note: "" };
  return { tone: "warning", text: `${own}，和${countryTitle(region)}不一致`, note: "网站能看出你可能用了代理，但看不出你是谁。介意的话，换用时差相同地区的节点。" };
}

export function describeLocation(location) {
  if (location === "on") return { tone: "warning", text: "打开", note: "在网页上点过「允许」获取位置的话，网站能得到 Windows 按附近的 Wi-Fi 算出的位置，和代理无关。" };
  if (location === "off") return { tone: "good", text: "关闭", note: "" };
  return null;
}

export function describeProtection(state, isAsking) {
  if (isAsking) return { tone: "idle", text: "等待授权…", note: "请在 Windows 的提示里点「是」。没看到的话，点任务栏上闪烁的图标。" };
  const effect = "对 Chrome 和 Edge 有效，改动后重新打开浏览器。网页上的视频会议可能变慢或者连不上，需要时再关掉。";
  if (state === "on") return { tone: "good", text: "已经禁止", note: `${effect}浏览器会提示它由单位或组织管理，这是正常的。` };
  if (state === "managed") return { tone: "warning", text: "由其他软件或管理员设置", note: "这台电脑已经设置过同一项，内容和这里的不同，所以没有改动它。" };
  return { tone: "warning", text: "没有禁止", note: `网页通话功能（WebRTC）会绕过代理和 TUN，网站可能得到你真实的 IP。${effect}` };
}

function zonesOf(region) {
  try {
    const locale = new Intl.Locale(`und-${region}`);
    return locale.getTimeZones?.() ?? locale.timeZones ?? [];
  } catch {
    return [];
  }
}

function offsetOf(zone, now) {
  const parts = new Intl.DateTimeFormat("en-US", { timeZone: zone, timeZoneName: "longOffset" }).formatToParts(now);
  const offset = parts.find(({ type }) => type === "timeZoneName").value;
  return offset === "GMT" ? "UTC+00:00" : offset.replace("GMT", "UTC");
}
