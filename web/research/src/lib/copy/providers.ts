/**
 * The one display name per AI service, matching the server's events.ProviderName (core/internal/events/verbs.go), so
 * a paused service has the same name in the hero, the desk, Activity, Money and a report. Google's models are called
 * Gemini everywhere the user reads.
 */
const NAMES: Record<string, string> = { anthropic: 'Anthropic', deepseek: 'DeepSeek', google: 'Gemini', gemini: 'Gemini', openai: 'OpenAI' };

export const serviceName = (id: string | null | undefined): string => {
  if (!id) return 'not known';
  return NAMES[id.toLowerCase()] ?? id.charAt(0).toUpperCase() + id.slice(1);
};
