// Names the screen on <body data-screen>, so its stylesheet (lib/styles/screens/*.css, scoped to it) applies
// only while it is open.
export function useScreen(name: string) {
  $effect(() => {
    document.body.dataset.screen = name;
    return () => {
      if (document.body.dataset.screen === name) delete document.body.dataset.screen;
    };
  });
}
