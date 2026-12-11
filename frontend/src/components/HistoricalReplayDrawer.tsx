"use client";

import { ExternalLink, History, LoaderCircle, X } from "lucide-react";
import type { HistoricalEvent, HistoryReplayResponse } from "@/lib/types";

interface HistoricalReplayDrawerProps {
  open: boolean;
  loading: boolean;
  error: string | null;
  events: HistoricalEvent[];
  selectedEvent: HistoricalEvent | null;
  replay: HistoryReplayResponse | null;
  onClose: () => void;
  onSelectEvent: (event: HistoricalEvent) => void;
}

function eventDate(value: string) {
  return new Intl.DateTimeFormat("en-IN", {
    day: "numeric",
    month: "short",
    year: "numeric",
  }).format(new Date(value));
}

export function HistoricalReplayDrawer({
  open,
  loading,
  error,
  events,
  selectedEvent,
  replay,
  onClose,
  onSelectEvent,
}: HistoricalReplayDrawerProps) {
  if (!open) return null;

  const eventStep = replay?.steps.find((step) => step.offset_hours === 0);
  const eventZone = eventStep?.event_zone;
  const firstWarning = replay?.steps
    .filter((step) => step.offset_hours < 0 && step.event_zone && step.event_zone.risk_tier !== "SAFE" && step.event_zone.risk_tier !== "UNKNOWN")
    .sort((a, b) => a.offset_hours - b.offset_hours)[0];
  const modelResult = eventZone
    ? eventZone.risk_tier === "SAFE"
      ? "Missed"
      : eventZone.risk_tier === "UNKNOWN"
        ? "Not scored"
        : "Flagged"
    : null;

  return (
    <section className="fixed inset-y-16 left-4 z-40 flex w-[360px] max-w-[calc(100vw-32px)] flex-col rounded-xl border border-neutral-200 bg-white shadow-xl">
      <header className="flex items-center justify-between border-b border-neutral-200 px-3.5 py-3">
        <div className="flex items-center gap-2">
          <History className="h-4 w-4 text-neutral-600" />
          <div>
            <h2 className="text-xs font-semibold text-neutral-900">Historical replay</h2>
            <p className="text-[10px] text-neutral-500">Recorded events · Northeast India</p>
          </div>
        </div>
        <button type="button" onClick={onClose} aria-label="Close replay" className="rounded-md p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700">
          <X className="h-4 w-4" />
        </button>
      </header>

      {selectedEvent && replay && (
        <div className="border-b border-neutral-200 bg-neutral-50 px-3.5 py-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-[10px] font-medium uppercase tracking-wide text-neutral-500">Event check</span>
            <span className="text-[10px] text-neutral-400">{replay.event_zone_covered ? `${replay.steps[0]?.event_zone_distance_km.toFixed(1)} km to cell` : "Outside pilot cells"}</span>
          </div>
          {replay.event_zone_covered && eventZone ? (
            <div className="mt-2 grid grid-cols-2 gap-2">
              <div className="rounded-md border border-red-200 bg-white px-2.5 py-2">
                <span className="block text-[9px] font-medium uppercase tracking-wide text-neutral-500">Recorded outcome</span>
                <span className="mt-0.5 block text-xs font-semibold text-red-700">{selectedEvent.hazard === "flood" ? "Flood" : "Landslide"} occurred</span>
              </div>
              <div className={`rounded-md border px-2.5 py-2 ${modelResult === "Missed" ? "border-red-200 bg-red-50" : "border-neutral-200 bg-white"}`}>
                <span className="block text-[9px] font-medium uppercase tracking-wide text-neutral-500">Model at event</span>
                <span className={`mt-0.5 block text-xs font-semibold ${modelResult === "Missed" ? "text-red-700" : "text-neutral-900"}`}>
                  {modelResult} · {eventZone.risk_tier.replace("_", " ")} · {eventZone.risk_score.toFixed(0)}/100
                </span>
              </div>
            </div>
          ) : (
            <p className="mt-1 text-xs font-medium text-neutral-700">No matching pilot cell for this event.</p>
          )}
          {replay.event_zone_covered && (
            <p className="mt-1 text-[10px] text-neutral-500">
              {firstWarning ? `First warning: ${Math.abs(firstWarning.offset_hours / 24)}d before event` : "No warning in the 7-day lead-up"}
              {" · "}Rain reanalysis at event location · SAR unavailable
            </p>
          )}
        </div>
      )}

      <div className="flex-1 space-y-2 overflow-y-auto p-3">
        {loading && events.length === 0 && (
          <div className="flex items-center justify-center gap-2 py-10 text-xs text-neutral-500">
            <LoaderCircle className="h-4 w-4 animate-spin" /> Fetching recorded events
          </div>
        )}
        {!loading && error && <p className="rounded-lg border border-red-200 bg-red-50 p-3 text-xs text-red-700">{error}</p>}
        {!loading && !error && events.length === 0 && <p className="py-10 text-center text-xs text-neutral-500">No recorded events in this corridor.</p>}
        {events.map((event) => {
          const active = event.id === selectedEvent?.id;
          return (
            <button
              key={event.id}
              type="button"
              onClick={() => onSelectEvent(event)}
              className={`w-full rounded-lg border p-3 text-left transition ${active ? "border-neutral-900 bg-neutral-50" : "border-neutral-200 bg-white hover:border-neutral-300 hover:bg-neutral-50"}`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className={`rounded px-1.5 py-0.5 text-[9px] font-semibold uppercase ${event.hazard === "flood" ? "bg-sky-50 text-sky-700" : "bg-red-50 text-red-700"}`}>
                  {event.hazard}
                </span>
                <span className="font-mono text-[10px] text-neutral-400">{eventDate(event.start_date)}</span>
              </div>
              <p className="mt-1.5 text-xs font-semibold text-neutral-900">{event.title}</p>
              <p className="mt-0.5 text-[11px] text-neutral-600">{event.location || event.corridor_id}</p>
              <div className="mt-2 flex items-center justify-between gap-2 text-[10px] text-neutral-400">
                <span className="truncate">{event.source}{event.severity ? ` · ${event.severity}` : ""}</span>
                {event.source_url && <a href={event.source_url} target="_blank" rel="noreferrer" aria-label="Open event source" onClick={(e) => e.stopPropagation()} className="shrink-0 hover:text-neutral-700"><ExternalLink className="h-3 w-3" /></a>}
              </div>
            </button>
          );
        })}
      </div>
    </section>
  );
}
