/** One mandate event, as the core streams it. Topics are the OpenTelemetry GenAI operation names where one exists. */
export type MandateEvent = {
  seq: number;
  ts: string;
  topic: string;         // job.claimed, job.finished, run.started, run.finished, execute_tool, evidence.added, report.created, report.scored, gate.decided, scout.verdict, provider.cooldown, kill_switch, bundle.started, bundle.finished
  entity: string;        // job, run, report, candidate, subject, bundle, provider, settings
  entity_id: string;
  payload: Record<string, unknown>;
};
