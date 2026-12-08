export const EMBEDDED_DIRTY_STATE_EVENT = 'platform-admin:dirty-state';
export const FORM_DIRTY_EVENT = 'form-dirty';

const dirtyForms = new Set<HTMLFormElement>();
let lastReportedDirty = false;
let observer: MutationObserver | null = null;

function isIgnoredElement(el: HTMLElement): boolean {
  return Boolean(el.closest('[data-dirty-ignore="true"]'));
}

export function isTrackableControl(target: EventTarget | null): target is HTMLElement {
  if (!(target instanceof HTMLElement)) return false;
  if (
    !(
      target instanceof HTMLInputElement ||
      target instanceof HTMLTextAreaElement ||
      target instanceof HTMLSelectElement
    )
  ) {
    return false;
  }
  if (isIgnoredElement(target)) return false;
  return Boolean(target.closest('form'));
}

function pruneDisconnectedForms() {
  for (const form of dirtyForms) {
    if (!form.isConnected) {
      dirtyForms.delete(form);
    }
  }
}

function syncDirtyState() {
  pruneDisconnectedForms();
  const nextDirty = dirtyForms.size > 0;

  if (typeof document !== 'undefined' && document.body) {
    if (nextDirty && !observer) {
      observer = new MutationObserver(() => {
        if (dirtyForms.size > 0) {
          syncDirtyState();
        }
      });
      observer.observe(document.body, { childList: true, subtree: true });
    } else if (!nextDirty && observer) {
      observer.disconnect();
      observer = null;
    }
  }

  if (nextDirty !== lastReportedDirty) {
    lastReportedDirty = nextDirty;
    if (typeof window !== 'undefined' && window.parent !== window) {
      try {
        window.parent.postMessage(
          { type: EMBEDDED_DIRTY_STATE_EVENT, dirty: nextDirty },
          window.location.origin,
        );
      } catch {
        // 忽略跨域或宿主窗口不可达等异常
      }
    }
  }
}

export function markElementFormDirty(el: HTMLElement | null) {
  if (!el) return;
  el.dispatchEvent(new CustomEvent(FORM_DIRTY_EVENT, { bubbles: true }));
}

export function hasUnsavedChanges(): boolean {
  syncDirtyState();
  return dirtyForms.size > 0;
}

export function clearAllUnsavedChanges(): void {
  dirtyForms.clear();
  syncDirtyState();
}

export function installGlobalUnsavedGuard(): () => void {
  if (typeof document === 'undefined' || typeof window === 'undefined') {
    return () => {};
  }

  const handleControlInput = (event: Event) => {
    if (!isTrackableControl(event.target)) return;
    const form = event.target.closest('form');
    if (!form) return;
    dirtyForms.add(form);
    syncDirtyState();
  };

  const handleCustomDirty = (event: Event) => {
    const target = event.target;
    if (!(target instanceof HTMLElement) || isIgnoredElement(target)) return;
    const form = target.closest('form');
    if (!form) return;
    dirtyForms.add(form);
    syncDirtyState();
  };

  const handleFormClear = (event: Event) => {
    const target = event.target;
    if (target instanceof HTMLFormElement) {
      dirtyForms.delete(target);
      syncDirtyState();
    }
  };

  const handleBeforeUnload = (event: BeforeUnloadEvent) => {
    if (!hasUnsavedChanges()) return;
    event.preventDefault();
    event.returnValue = '';
  };

  document.addEventListener('input', handleControlInput, true);
  document.addEventListener('change', handleControlInput, true);
  document.addEventListener(FORM_DIRTY_EVENT, handleCustomDirty, true);
  document.addEventListener('submit', handleFormClear, true);
  document.addEventListener('reset', handleFormClear, true);
  window.addEventListener('beforeunload', handleBeforeUnload);

  return () => {
    document.removeEventListener('input', handleControlInput, true);
    document.removeEventListener('change', handleControlInput, true);
    document.removeEventListener(FORM_DIRTY_EVENT, handleCustomDirty, true);
    document.removeEventListener('submit', handleFormClear, true);
    document.removeEventListener('reset', handleFormClear, true);
    window.removeEventListener('beforeunload', handleBeforeUnload);
    if (observer) {
      observer.disconnect();
      observer = null;
    }
    clearAllUnsavedChanges();
  };
}
