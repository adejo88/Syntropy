"use client";

import {
  createContext,
  useCallback,
  useContext,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";

type EditState = { dirty: boolean; busy: boolean };
type Guard = {
  register: (id: string, state: EditState | null) => void;
  request: (action: () => void) => void;
};
const Context = createContext<Guard>({
  register: () => {},
  request: (action) => action(),
});
const INDEX = "syntropySettingsIndex";
const SESSION = "syntropySettingsSession";

/** One guard covers section links, the app sidebar, editor dismissal and history traversal. */
export function SettingsChangeGuard({ children }: { children: ReactNode }) {
  const router = useRouter();
  const edits = useRef(new Map<string, EditState>());
  const pending = useRef<(() => void) | null>(null);
  const [open, setOpen] = useState(false);
  const [busyNotice, setBusyNotice] = useState(false);
  const register = useCallback((id: string, state: EditState | null) => {
    if (state) edits.current.set(id, state);
    else edits.current.delete(id);
  }, []);
  const request = useCallback((action: () => void) => {
    const states = [...edits.current.values()];
    if (states.some((s) => s.busy)) {
      setBusyNotice(true);
      return;
    }
    if (states.some((s) => s.dirty)) {
      pending.current = action;
      setOpen(true);
    } else action();
  }, []);

  useLayoutEffect(() => {
    const blocked = () =>
      [...edits.current.values()].some((s) => s.dirty || s.busy);
    const beforeUnload = (event: BeforeUnloadEvent) => {
      if (!blocked()) return;
      event.preventDefault();
      event.returnValue = "";
    };
    const click = (event: MouseEvent) => {
      if (
        !blocked() ||
        event.defaultPrevented ||
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const anchor = (event.target as Element)?.closest<HTMLAnchorElement>(
        "a[href]",
      );
      if (
        !anchor ||
        anchor.target === "_blank" ||
        anchor.hasAttribute("download")
      )
        return;
      const url = new URL(anchor.href, location.href);
      if (
        !/^https?:$/.test(url.protocol) ||
        url.href === location.href ||
        (url.pathname === location.pathname &&
          url.search === location.search &&
          url.hash)
      )
        return;
      event.preventDefault();
      event.stopPropagation();
      request(() => {
        if (url.origin === location.origin)
          router.push(`${url.pathname}${url.search}${url.hash}`);
        else location.assign(url.href);
      });
    };

    // Keep Next's history payload intact. Indexing lets a cancelled Back/Forward
    // restore the original entry without inserting duplicate history entries.
    let index = 0;
    const session = crypto.randomUUID();
    let restoring = false;
    let bypass = false;
    let restoreHistory = () => {};
    // Install after Next's own effect, so cleanup restores its wrappers rather
    // than replacing them with native methods. The traversal listener itself
    // is installed in layout phase, before Next's popstate listener.
    const install = window.setTimeout(() => {
      const push = history.pushState;
      const replace = history.replaceState;
      replace.call(
        history,
        { ...history.state, [INDEX]: index, [SESSION]: session },
        "",
      );
      const guardedPush: History["pushState"] = function (
        this: History,
        data,
        unused,
        url,
      ) {
        index += 1;
        return push.call(
          this,
          { ...data, [INDEX]: index, [SESSION]: session },
          unused,
          url,
        );
      };
      const guardedReplace: History["replaceState"] = function (
        this: History,
        data,
        unused,
        url,
      ) {
        return replace.call(
          this,
          { ...data, [INDEX]: index, [SESSION]: session },
          unused,
          url,
        );
      };
      history.pushState = guardedPush;
      history.replaceState = guardedReplace;
      restoreHistory = () => {
        if (history.pushState === guardedPush) history.pushState = push;
        if (history.replaceState === guardedReplace)
          history.replaceState = replace;
      };
    }, 0);
    const pop = (event: PopStateEvent) => {
      const destination =
        event.state?.[SESSION] === session &&
        typeof event.state?.[INDEX] === "number"
          ? event.state[INDEX]
          : index - 1;
      if (restoring) {
        restoring = false;
        return;
      }
      if (bypass || !blocked()) {
        bypass = false;
        index = destination;
        return;
      }
      const delta = destination - index;
      if (!delta) return;
      event.stopImmediatePropagation();
      restoring = true;
      history.go(-delta);
      request(() => {
        bypass = true;
        history.go(delta);
      });
    };
    // The Navigation API fires before a traversal commits. Prefer it over
    // popstate, which some engines dispatch after React has restored a route.
    type TraverseEvent = Event & {
      navigationType: string;
      destination: { key: string };
    };
    type NavigationSurface = EventTarget & {
      traverseTo: (key: string) => unknown;
    };
    const navigation = (window as unknown as { navigation?: NavigationSurface })
      .navigation;
    let allowTraversal = false;
    const navigate = (event: Event) => {
      const traversal = event as TraverseEvent;
      if (allowTraversal) {
        allowTraversal = false;
        return;
      }
      if (
        traversal.navigationType !== "traverse" ||
        !event.cancelable ||
        !blocked()
      )
        return;
      event.preventDefault();
      request(() => {
        allowTraversal = true;
        bypass = true;
        navigation?.traverseTo(traversal.destination.key);
      });
    };
    navigation?.addEventListener("navigate", navigate);
    window.addEventListener("beforeunload", beforeUnload);
    document.addEventListener("click", click, true);
    window.addEventListener("popstate", pop, true);
    return () => {
      navigation?.removeEventListener("navigate", navigate);
      window.removeEventListener("beforeunload", beforeUnload);
      document.removeEventListener("click", click, true);
      window.removeEventListener("popstate", pop, true);
      window.clearTimeout(install);
      restoreHistory();
    };
  }, [request, router]);

  return (
    <Context.Provider value={{ register, request }}>
      {children}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="settings-editor">
          <DialogHeader>
            <DialogTitle>Discard unsaved changes?</DialogTitle>
            <DialogDescription>
              Your changes have not been saved. Keep editing or discard them to
              continue.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)}>
              Keep editing
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                const action = pending.current;
                pending.current = null;
                edits.current.clear();
                setOpen(false);
                action?.();
              }}
            >
              Discard changes
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog open={busyNotice} onOpenChange={setBusyNotice}>
        <DialogContent className="settings-editor">
          <DialogHeader>
            <DialogTitle>Saving your changes</DialogTitle>
            <DialogDescription>
              Wait for the current save or upload to finish before leaving this
              editor.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button onClick={() => setBusyNotice(false)}>Keep editing</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Context.Provider>
  );
}

export function useSettingsEdit(dirty: boolean, busy = false) {
  const id = useId();
  const { register, request } = useContext(Context);
  useLayoutEffect(() => {
    register(id, { dirty, busy });
    return () => register(id, null);
  }, [register, id, dirty, busy]);
  return request;
}
