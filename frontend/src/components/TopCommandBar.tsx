"use client";

import { Bell, ChevronDown, History, Layers, Mountain, Waves } from "lucide-react";
import type { CorridorSummary, HazardMode } from "@/lib/types";

interface TopCommandBarProps {
  hazard: HazardMode;
  onHazardChange: (h: HazardMode) => void;
  corridors: CorridorSummary[];
  selectedCorridor: string;
  onCorridorChange: (id: string) => void;
  highRiskCount: number;
  drawerOpen: boolean;
  onToggleDrawer: () => void;
  replayMode: boolean;
  onToggleReplay: () => void;
}

const HAZARD_OPTIONS: { value: HazardMode; label: string; icon: typeof Layers }[] = [
  { value: "landslide", label: "Landslides", icon: Mountain },
  { value: "flood", label: "Floods", icon: Waves },
  { value: "both", label: "Both", icon: Layers },
];

export function TopCommandBar({
  hazard,
  onHazardChange,
  corridors,
  selectedCorridor,
  onCorridorChange,
  highRiskCount,
  drawerOpen,
  onToggleDrawer,
  replayMode,
  onToggleReplay,
}: TopCommandBarProps) {
  return (
    <header className="z-30 flex h-13 shrink-0 items-center justify-between gap-4 border-b border-neutral-200 bg-white px-5">
      <div className="flex items-center gap-2.5">
        <svg
          viewBox="0 0 32 32"
          fill="none"
          aria-hidden="true"
          className="h-7 w-7 shrink-0"
        >
          <rect width="32" height="32" rx="7" fill="#111827" />
          <path d="M6.5 9.5L13.5 23.5H15.2L11.2 12.2L6.5 9.5Z" fill="#FFFFFF" />
          <path d="M25.5 9.5L18.5 23.5H16.8L20.8 12.2L25.5 9.5Z" fill="#FFFFFF" />
          <path d="M16 7.5L18.2 12.8L16 18.2L13.8 12.8L16 7.5Z" fill="#38BDF8" />
        </svg>
        <span className="text-sm font-semibold tracking-tight text-neutral-900">
          VALKRYE
        </span>
        <span className="hidden sm:inline-block text-xs text-neutral-400">
          NE India
        </span>
      </div>

      <div className="flex items-center gap-2">
        <div className="relative hidden md:block">
          <select
            aria-label="Corridor selector"
            value={selectedCorridor}
            onChange={(e) => onCorridorChange(e.target.value)}
            className="appearance-none rounded-md border border-neutral-200 bg-white py-1.5 pl-3 pr-7 text-xs font-medium text-neutral-800 outline-none transition hover:border-neutral-300 focus:border-neutral-900"
          >
            <option value="all">All 8 NER Corridors</option>
            {corridors.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
          <ChevronDown className="pointer-events-none absolute right-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-neutral-400" />
        </div>

        <div className="inline-flex rounded-md border border-neutral-200 bg-neutral-100 p-0.5">
          {HAZARD_OPTIONS.map((opt) => {
            const Icon = opt.icon;
            const active = hazard === opt.value;
            return (
              <button
                key={opt.value}
                type="button"
                onClick={() => onHazardChange(opt.value)}
                className={`inline-flex items-center gap-1.5 rounded px-2.5 py-1 text-xs font-medium transition ${
                  active
                    ? "bg-white text-neutral-900 shadow-xs"
                    : "text-neutral-500 hover:text-neutral-800"
                }`}
              >
                <Icon className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">{opt.label}</span>
              </button>
            );
          })}
        </div>

        <button
          type="button"
          onClick={onToggleReplay}
          className={`inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-xs font-medium transition ${
            replayMode
              ? "border-neutral-900 bg-neutral-900 text-white"
              : "border-neutral-200 bg-white text-neutral-800 hover:bg-neutral-50"
          }`}
        >
          <History className="h-3.5 w-3.5" />
          <span>Replay</span>
        </button>

        <button
          type="button"
          onClick={onToggleDrawer}
          className={`inline-flex items-center gap-1.5 rounded-md border px-3 py-1.5 text-xs font-medium transition ${
            drawerOpen
              ? "border-neutral-900 bg-neutral-900 text-white"
              : "border-neutral-200 bg-white text-neutral-800 hover:bg-neutral-50"
          }`}
        >
          <Bell className="h-3.5 w-3.5" />
          <span className="tabular-nums">
            {highRiskCount > 0 ? `${highRiskCount} Alerts` : "Alerts"}
          </span>
        </button>
      </div>
    </header>
  );
}
