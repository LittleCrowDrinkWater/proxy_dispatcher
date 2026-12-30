import { html, useEffect, useRef } from "../vendor/htm_preact.js";
import { Icon } from "./icons.js";

// 弹框。标题和底部的按钮始终可见，内容太长时只滚动中间。
// 按 Esc、点右上角和点弹框外面都只调用 onClose，由使用它的组件决定要不要关
export function Dialog({ title, isWide, actions, onSubmit, onClose, children }) {
  const dialog = useRef(null);
  useEffect(() => {
    const element = dialog.current;
    element.showModal();
    // 先关闭再移除，焦点才会回到打开它的按钮上
    return () => element.close();
  }, []);
  const cancel = (event) => {
    event.preventDefault();
    onClose();
  };
  // 移除之后才收到的关闭事件不处理，否则会关掉随后打开的另一个弹框
  const close = () => dialog.current && onClose();
  // 用按下的位置判断：在输入框里按住拖到外面选中文字时，不能关闭
  const press = (event) => event.target === dialog.current && onClose();
  return html`
    <dialog ref=${dialog} class=${`card ${isWide ? "dialog_wide" : ""}`} aria-labelledby="dialog_title" onCancel=${cancel} onClose=${close} onPointerDown=${press}>
      <${onSubmit ? "form" : "div"} class="dialog_frame" onSubmit=${onSubmit}>
        <div class="dialog_head">
          <h2 id="dialog_title">${title}</h2>
          <button type="button" class="button button_quiet button_icon" title="关闭" aria-label="关闭弹框" onClick=${onClose}><${Icon} name="close" /></button>
        </div>
        <div class="dialog_body">${children}</div>
        <div class="dialog_foot">${actions}</div>
      <//>
    </dialog>`;
}
