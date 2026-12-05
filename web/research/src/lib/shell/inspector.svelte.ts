/**
 * Frame state the shell reads from the Inspector: whether a docked panel is open, so the sidebar can collapse to the
 * rail while a docked inspector would leave the content column under 720 (layout skill). The Inspector component
 * writes it; nothing else does.
 */
class InspectorFrame {
  docked = $state(false);
}
export const inspectorFrame = new InspectorFrame();
