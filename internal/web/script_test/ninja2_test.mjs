import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const script = readFileSync(new URL("../../../scripts/ninja2.js", import.meta.url), "utf8");
const { main } = vm.runInNewContext(script + "\n({ main })");

test("Ninja 2 keeps existing listeners and binds every advertised node to its port", () => {
  const config = main({
    proxies: ["美国", "到期日期", "日本", "剩余流量"].map(name => ({ name })),
    listeners: [{ name: "other" }],
    "proxy-groups": [{ name: "existing" }],
  });
  const group = config["proxy-groups"][1];
  assert.equal(group.name, "PD_NINJA2");
  assert.deepEqual([...group.proxies], ["日本", "美国"]);
  assert.equal(config.listeners[0].name, "other");
  group.proxies.forEach((name, index) => {
    const listener = config.listeners[index + 1];
    assert.equal(listener.port, 28651 + index);
    assert.equal(listener.listen, "127.0.0.1");
    assert.equal(listener.proxy, name);
    assert.equal(listener.users[0].username, "dispatcher");
    assert.equal(listener.users[0].password, name);
    assert.equal(listener.udp, true);
  });
});

test("Ninja 2 rejects missing, duplicate or excessive nodes", () => {
  for (const names of [[], ["a", "a"], Array.from({ length: 129 }, (_, i) => String(i))]) {
    assert.throws(() => main({ proxies: names.map(name => ({ name })), "proxy-groups": [] }), /128/);
  }
});
