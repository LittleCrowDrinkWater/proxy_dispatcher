const servers = ["stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"];
const timeLimit = 6000;

// collectAddresses 返回网页通话功能能得到的全部 IP，浏览器没有这个功能时返回 null
export async function collectAddresses() {
  if (typeof RTCPeerConnection === "undefined") return null;
  const connection = new RTCPeerConnection({ iceServers: [{ urls: servers }] });
  const found = new Set();
  try {
    const finished = new Promise((resolve) => {
      setTimeout(resolve, timeLimit);
      connection.onicecandidate = ({ candidate }) => {
        if (!candidate) resolve();
        else for (const address of [candidate.address, candidate.relatedAddress]) if (isRevealing(address)) found.add(address);
      };
    });
    connection.createDataChannel("check");
    await connection.setLocalDescription();
    await finished;
  } finally {
    connection.close();
  }
  return [...found];
}

// 浏览器隐藏本机地址时，给出的是随机的 .local 名称，或者全是零
function isRevealing(address) {
  return Boolean(address) && !address.endsWith(".local") && address !== "0.0.0.0" && address !== "::";
}

// hasMicrophone 表示用户已经允许本页面使用麦克风，这时浏览器不再隐藏地址
export async function hasMicrophone() {
  try {
    return (await navigator.permissions.query({ name: "microphone" })).state === "granted";
  } catch {
    return false;
  }
}

// withMicrophone 请用户允许麦克风，在占用它的同时执行 action，结束后马上关闭，不录音。返回失败的原因。
// 有的浏览器只在占用麦克风时才给出真实的地址，所以不能提前关闭
export async function withMicrophone(action) {
  let stream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: true });
  } catch (error) {
    return error.name === "NotFoundError" ? "没有找到麦克风，测不了这种情况。" : "没有得到允许，测不了这种情况。";
  }
  try {
    await action();
  } finally {
    for (const track of stream.getTracks()) track.stop();
  }
  return "";
}
