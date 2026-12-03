"use client";

import { Pause, Play } from "lucide-react";

export const TIME_STEPS = [
  { offset: -168, label: "7 Days Ago", short: "T-7d" },
  { offset: -120, label: "5 Days Ago", short: "T-5d" },
  { offset: -72, label: "3 Days Ago", short: "T-72h" },
  { offset: -48, label: "2 Days Ago", short: "T-48h" },
  { offset: -24, label: "Yesterday", short: "T-24h" },
  { offset: 0, label: "Live Now", short: "Live" },
  { offset: 24, label: "+24h Forecast", short: "+24h" },
  { offset: 48, label: "+48h Forecast", short: "+48h" },
];

interface TimeTravelSliderProps {
  timeOffset: number;
  onTimeOffsetChange: (offset: number) => void;
  playing: boolean;
  onTogglePlay: () => void;
}

export function TimeTravelSlider({
  timeOffset,
  onTimeOffsetChange,
  playing,
  onTogglePlay,
}: TimeTravelSliderProps) {
  const activeIdx = Math.max(
    0,
    TIME_STEPS.findIndex((s) => s.offset === timeOffset)
  );
  const current = TIME_STEPS[activeIdx] ?? TIME_STEPS[5];

  return (
    <footer className="z-30 shrink-0 border-t border-neutral-200 bg-white px-5 py-2.5">
      <div className="flex flex-wrap items-center gap-4">
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={onTogglePlay}
            aria-label={playing ? "Pause time travel" : "Play time travel"}
            className="flex h-7 w-7 items-center justify-center rounded-md border border-neutral-200 bg-white text-neutral-700 transition hover:bg-neutral-50 hover:text-neutral-900"
          >
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
          </button>
          <div className="flex items-center gap-2 text-xs">
            <span className="font-medium text-neutral-500">Timeline</span>
            <span
              className={`rounded-md border px-2 py-0.5 text-[11px] font-medium tabular-nums ${
                current.offset === 0
                  ? "border-emerald-200 bg-emerald-50 text-emerald-700"
                  : current.offset > 0
                  ? "border-amber-200 bg-amber-50 text-amber-700"
                  : "border-neutral-200 bg-neutral-100 text-neutral-700"
              }`}
            >
              {current.label}
            </span>
          </div>
        </div>

        <div className="flex flex-1 flex-col gap-1 min-w-[260px]">
          <input
            type="range"
            min={0}
            max={TIME_STEPS.length - 1}
            step={1}
            value={activeIdx}
            onChange={(e) => {
              const next = TIME_STEPS[Number(e.target.value)];
              if (next) onTimeOffsetChange(next.offset);
            }}
            aria-label="Time travel risk slider"
            className="h-1.5 w-full cursor-pointer rounded-lg bg-neutral-200 accent-neutral-900"
          />
          <div className="flex justify-between text-[11px] font-mono text-neutral-400">
            {TIME_STEPS.map((step) => (
              <button
                key={step.offset}
                type="button"
                onClick={() => onTimeOffsetChange(step.offset)}
                className={`rounded px-1 transition ${
                  step.offset === timeOffset
                    ? "font-semibold text-neutral-900"
                    : "hover:text-neutral-700"
                }`}
              >
                {step.short}
              </button>
            ))}
          </div>
        </div>
      </div>
    </footer>
  );
}
