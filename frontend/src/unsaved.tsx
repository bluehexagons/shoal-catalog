import { useEffect, useRef, useState } from "react";

export function useUnsavedGuard(dirty: boolean, onDiscard: () => void) {
  const [pending, setPending] = useState<(() => void) | null>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (!dirty) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);
  useEffect(() => {
    if (pending) dialog.current?.showModal();
  }, [pending]);
  function request(action: () => void, force = false) {
    if (dirty || force) setPending(() => action);
    else action();
  }
  function keep() {
    dialog.current?.close();
    setPending(null);
  }
  function discard() {
    const action = pending;
    dialog.current?.close();
    setPending(null);
    onDiscard();
    action?.();
  }
  const prompt = pending ? (
    <dialog ref={dialog} className="discard-dialog" onCancel={keep}>
      <h2>Discard unsaved changes?</h2>
      <p>Unsaved form changes or an interrupted draft will be discarded.</p>
      <div className="actions">
        <button className="button primary" onClick={keep}>
          Continue editing
        </button>
        <button className="button danger" onClick={discard}>
          Discard changes
        </button>
      </div>
    </dialog>
  ) : null;
  return { request, prompt };
}
