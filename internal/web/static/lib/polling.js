import { useCallback, useEffect, useRef, useState } from "../vendor/htm_preact.js";
import { read } from "./api.js";

// usePolling 定期执行一个读取操作，并把结果交给 accept。页面不可见时暂停，重新可见时立即读取。
export function usePolling(request, accept, interval, isActive = true) {
  const [isFailing, setIsFailing] = useState(false);
  const actions = useRef({});
  actions.current = { request, accept };
  const run = useRef(async () => {});
  useEffect(() => {
    if (!isActive) return undefined;
    let timer = 0;
    let latest = 0;
    let isStopped = false;
    run.current = async () => {
      clearTimeout(timer);
      if (isStopped || document.hidden) return;
      const ticket = ++latest;
      let result;
      let hasFailed = false;
      try {
        result = await actions.current.request();
      } catch {
        hasFailed = true;
      }
      // 操作之后会立即再读一次，较早的读取返回得更晚时不能覆盖新的结果
      if (isStopped || ticket !== latest) return;
      if (!hasFailed) actions.current.accept(result);
      setIsFailing(hasFailed);
      timer = setTimeout(run.current, interval);
    };
    const resume = () => run.current();
    document.addEventListener("visibilitychange", resume);
    run.current();
    return () => {
      isStopped = true;
      clearTimeout(timer);
      document.removeEventListener("visibilitychange", resume);
    };
  }, [interval, isActive]);
  const refresh = useCallback(() => run.current(), []);
  return { isFailing, refresh };
}

export function useData(path, interval, isActive = true) {
  const [data, setData] = useState(null);
  return { data, ...usePolling(() => read(path), setData, interval, isActive) };
}
