"use client";

import { Pause, Play } from "lucide-react";
import type { HistoryReplayStep } from "@/lib/types";

interface ReplayTimelineProps {
  steps: HistoryReplayStep[];
  offset: number;
  playing: boolean;
  onOffsetChange: (offset: number) => void;
  onTogglePlay: () => void;
}

function stepLabel(offset: number) {
  if (offset === 0) return "Event";
  const days = Math.abs(offset / 24);
  return offset < 0 ? `${days}d before` : `${days}d after`;
}

export function ReplayTimeline({ steps, offset, playing, onOffsetChange, onTogglePlay }: ReplayTimelineProps) {
  const activeIndex = Math.max(0, steps.findIndex((step) => step.offset_hours === offset));
  const current = steps[activeIndex];
  return (
    <footer className="z-30 shrink-0 border-t border-neutral-200 bg-white px-5 py-2.5">
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex items-center gap-2.5">
          <button type="button" onClick={onTogglePlay} aria-label={playing ? "Pause replay" : "Play replay"} className="flex h-7 w-7 items-center justify-center rounded-md border border-neutral-200 bg-white text-neutral-700 hover:bg-neutral-50">
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
          </button>
          <div className="text-xs">
            <span className="font-medium text-neutral-500">Replay</span>
            <span className="ml-2 rounded-md border border-neutral-200 bg-neutral-100 px-2 py-0.5 font-medium text-neutral-800">{current ? stepLabel(current.offset_hours) : "Choose an event"}</span>
          </div>
        </div>
        <span className="text-[10px] text-neutral-500">Hex colors show model risk · outlined cell marks the recorded event</span>
        <div className="flex min-w-[260px] flex-1 flex-col gap-1">
          <input type="range" min={0} max={Math.max(0, steps.length - 1)} step={1} value={activeIndex} disabled={steps.length === 0} onChange={(e) => {
            const next = steps[Number(e.target.value)];
            if (next) onOffsetChange(next.offset_hours);
          }} aria-label="Historical event replay timeline" className="h-1.5 w-full cursor-pointer rounded-lg bg-neutral-200 accent-neutral-900 disabled:cursor-not-allowed" />
          <div className="flex justify-between text-[10px] font-mono text-neutral-400">
            {steps.map((step) => <button key={step.offset_hours} type="button" onClick={() => onOffsetChange(step.offset_hours)} className={step.offset_hours === offset ? "font-semibold text-neutral-900" : "hover:text-neutral-700"}>{stepLabel(step.offset_hours)}</button>)}
          </div>
        </div>
        {current && <span className="font-mono text-[10px] text-neutral-500">{new Date(current.observed_at).toLocaleString("en-IN", { dateStyle: "medium", timeStyle: "short" })}</span>}
      </div>
    </footer>
  );
}
