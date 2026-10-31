import { useEffect, useState } from "react";

export function usePath(): { path: string; navigate: (to: string) => void } {
  const [path, setPath] = useState(() => window.location.pathname);

  useEffect(() => {
    const onPop = () => setPath(window.location.pathname);
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  function navigate(to: string) {
    const next = to.startsWith("/") ? to : `/${to}`;
    if (window.location.pathname !== next) window.history.pushState({}, "", next);
    setPath(next);
  }

  return { path, navigate };
}

export function go(navigate: (to: string) => void, href: string) {
  return (event: { preventDefault: () => void }) => {
    event.preventDefault();
    navigate(href);
  };
}
