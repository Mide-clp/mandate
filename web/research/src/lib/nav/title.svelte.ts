/**
 * The screen title the top bar and document.title show. List screens take it from the registry;
 * a detail screen sets it ("$PEPE", "Bundle #b142") and clears it on destroy.
 */
class ScreenTitle {
  value = $state<string | null>(null);
  set(v: string) { this.value = v; }
  clear() { this.value = null; }
}
export const screenTitle = new ScreenTitle();
