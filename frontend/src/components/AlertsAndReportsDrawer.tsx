"use client";

import { useEffect, useState, type FormEvent } from "react";
import { CheckCircle2, ExternalLink, Send, X } from "lucide-react";
import type {
  AlertItem,
  CreateFieldReportPayload,
  FieldReport,
  HighwayWatchlistItem,
  ModelMetricsResponse,
  ScoredZoneView,
} from "@/lib/types";

interface AlertsAndReportsDrawerProps {
  open: boolean;
  onClose: () => void;
  alerts: AlertItem[];
  reports: FieldReport[];
  watchlists: HighwayWatchlistItem[];
  modelMetrics: ModelMetricsResponse | null;
  capXmlUrl: string;
  selectedZone: ScoredZoneView | null;
  initialTab?: "alerts" | "reports" | "watchlists" | "models";
  onSelectAlert: (alert: AlertItem) => void;
  onSelectCorridor: (corridorId: string) => void;
  onSubmitReport: (payload: CreateFieldReportPayload) => Promise<void>;
}

export function AlertsAndReportsDrawer({
  open,
  onClose,
  alerts,
  reports,
  watchlists,
  modelMetrics,
  capXmlUrl,
  selectedZone,
  initialTab = "alerts",
  onSelectAlert,
  onSelectCorridor,
  onSubmitReport,
}: AlertsAndReportsDrawerProps) {
  const [tab, setTab] = useState<"alerts" | "reports" | "watchlists" | "models">(initialTab);
  const [hazardType, setHazardType] = useState<CreateFieldReportPayload["hazard_type"]>("landslide");
  const [severity, setSeverity] = useState<CreateFieldReportPayload["severity"]>("high");
  const [reporterName, setReporterName] = useState("");
  const [notes, setNotes] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [submitMessage, setSubmitMessage] = useState<string | null>(null);

  useEffect(() => {
    if (open) {
      setTab(initialTab);
    }
  }, [open, initialTab]);

  if (!open) return null;

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (!selectedZone) return;
    setSubmitting(true);
    setSubmitMessage(null);
    try {
      await onSubmitReport({
        h3_index: selectedZone.h3_index,
        corridor_id: selectedZone.corridor_id,
        hazard_type: hazardType,
        severity,
        reporter_name: reporterName.trim(),
        notes: notes.trim(),
        latitude: selectedZone.centroid_lat,
        longitude: selectedZone.centroid_lon,
      });
      setReporterName("");
      setNotes("");
      setSubmitMessage("Field report logged.");
    } catch (err) {
      setSubmitMessage(err instanceof Error ? err.message : "Failed to submit report");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="fixed inset-y-16 left-4 z-40 flex w-[390px] max-w-[calc(100vw-32px)] flex-col rounded-xl border border-neutral-200 bg-white shadow-xl">
      <div className="flex items-center justify-between border-b border-neutral-200 px-3 py-2.5">
        <div className="inline-flex rounded-lg bg-neutral-100 p-0.5 text-[11px]">
          {(
            [
              { id: "alerts", label: `Alerts (${alerts.length})` },
              { id: "watchlists", label: "Highways" },
              { id: "models", label: "ML Metrics" },
              { id: "reports", label: `Logs (${reports.length})` },
            ] as const
          ).map((item) => (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id)}
              className={`rounded-md px-2 py-1 font-medium transition ${
                tab === item.id
                  ? "bg-white text-neutral-900 shadow-xs"
                  : "text-neutral-500 hover:text-neutral-800"
              }`}
            >
              {item.label}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close drawer"
          className="rounded-md p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <div className="flex-1 overflow-y-auto p-3.5 space-y-2.5">
        {tab === "alerts" && (
          <>
            <div className="flex items-center justify-between pb-1">
              <span className="text-[11px] font-medium text-neutral-500">
                Active High-Risk &amp; Caution Zones
              </span>
              <a
                href={capXmlUrl}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 text-[11px] font-medium text-neutral-700 hover:text-neutral-950 underline underline-offset-2"
              >
                CAP v1.2 XML <ExternalLink className="h-3 w-3" />
              </a>
            </div>
            {alerts.length === 0 ? (
              <p className="py-10 text-center text-xs text-neutral-500">
                No active High-Risk or Caution alerts for this filter.
              </p>
            ) : (
              alerts.slice(0, 40).map((alert) => (
                <button
                  key={alert.id}
                  type="button"
                  onClick={() => onSelectAlert(alert)}
                  className="w-full rounded-lg border border-neutral-200 bg-white p-3 text-left transition hover:border-neutral-300 hover:bg-neutral-50"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-xs font-semibold text-neutral-900">
                      {alert.locality_name}
                    </span>
                    <span
                      className={`shrink-0 rounded-full border px-2 py-0.5 font-mono text-[10px] font-medium tabular-nums ${
                        alert.risk_tier === "HIGH_RISK"
                          ? "border-red-200 bg-red-50 text-red-700"
                          : "border-amber-200 bg-amber-50 text-amber-700"
                      }`}
                    >
                      {alert.risk_score.toFixed(0)} ·{" "}
                      {alert.risk_tier === "HIGH_RISK" ? "High" : "Caution"}
                    </span>
                  </div>
                  <p className="mt-1 text-xs text-neutral-600">{alert.primary_driver}</p>
                  <div className="mt-2 flex items-center justify-between text-[11px] text-neutral-400">
                    <span>{alert.highway_name}</span>
                    <span className="tabular-nums">
                      {alert.exposed_bridges} bridges · {alert.exposed_hwy_km.toFixed(1)} km
                    </span>
                  </div>
                </button>
              ))
            )}
          </>
        )}

        {tab === "watchlists" && (
          <div className="space-y-2.5">
            <p className="text-[11px] font-medium text-neutral-500">
              8-State NER Highway Corridor Watchlist
            </p>
            {watchlists.map((w) => (
              <button
                key={`${w.highway_name}-${w.corridor_id}`}
                type="button"
                onClick={() => onSelectCorridor(w.corridor_id)}
                className="w-full rounded-lg border border-neutral-200 bg-white p-3 text-left transition hover:border-neutral-300 hover:bg-neutral-50"
              >
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold text-neutral-900">{w.highway_name}</span>
                  <span className="font-mono text-[11px] font-medium text-neutral-700 tabular-nums">
                    Peak {w.max_risk_score.toFixed(0)}/100
                  </span>
                </div>
                <p className="mt-0.5 text-[11px] text-neutral-500">{w.corridor_id}</p>
                <div className="mt-2 flex items-center justify-between text-[11px] tabular-nums">
                  <span className="text-red-700 font-medium">
                    {w.high_risk_zones} High · {w.caution_zones} Caution
                  </span>
                  <span className="text-neutral-500">
                    {w.exposed_bridges} bridges · {w.exposed_hwy_km.toFixed(1)} km
                  </span>
                </div>
              </button>
            ))}
          </div>
        )}

        {tab === "models" && (
          <div className="space-y-3">
            {modelMetrics?.tabular ? (
              <div className="rounded-xl border border-neutral-200 bg-neutral-50/70 p-3.5 space-y-2.5">
                <div>
                  <p className="text-[11px] font-medium uppercase tracking-wider text-neutral-400">
                    Tabular Risk Models
                  </p>
                  <p className="text-xs font-semibold text-neutral-900">
                    {modelMetrics.tabular.validation_strategy}
                  </p>
                </div>
                <div className="grid grid-cols-2 gap-2 text-xs">
                  <div className="rounded-lg border border-neutral-200 bg-white p-2.5">
                    <p className="font-semibold text-neutral-900">Landslide (LightGBM)</p>
                    <p className="mt-1 font-mono text-[11px] text-neutral-600 tabular-nums">
                      ROC-AUC: {modelMetrics.tabular.landslide_lightgbm.roc_auc.toFixed(3)}
                    </p>
                    <p className="font-mono text-[11px] text-neutral-600 tabular-nums">
                      F1: {modelMetrics.tabular.landslide_lightgbm.f1_score.toFixed(3)}
                    </p>
                  </div>
                  <div className="rounded-lg border border-neutral-200 bg-white p-2.5">
                    <p className="font-semibold text-neutral-900">Flood (XGBoost)</p>
                    <p className="mt-1 font-mono text-[11px] text-neutral-600 tabular-nums">
                      ROC-AUC: {modelMetrics.tabular.flood_xgboost.roc_auc.toFixed(3)}
                    </p>
                    <p className="font-mono text-[11px] text-neutral-600 tabular-nums">
                      F1: {modelMetrics.tabular.flood_xgboost.f1_score.toFixed(3)}
                    </p>
                  </div>
                </div>
              </div>
            ) : (
              <p className="text-xs text-neutral-500">
                Tabular ML metrics not generated yet. Run <code>strata-ml train-all</code>.
              </p>
            )}

            {modelMetrics?.sar_vision && (
              <div className="rounded-xl border border-neutral-200 bg-neutral-50/70 p-3.5 space-y-2.5">
                <div>
                  <p className="text-[11px] font-medium uppercase tracking-wider text-neutral-400">
                    Sentinel-1 SAR Vision
                  </p>
                  <p className="text-xs font-semibold text-neutral-900">
                    {modelMetrics.sar_vision.architecture}
                  </p>
                </div>
                <div className="grid grid-cols-2 gap-2 text-xs">
                  <div className="rounded-lg border border-neutral-200 bg-white p-2.5">
                    <p className="font-semibold text-neutral-900">Floodwater Mask</p>
                    <p className="mt-1 font-mono text-[11px] text-neutral-600 tabular-nums">
                      IoU: {modelMetrics.sar_vision.held_out_flood.iou.toFixed(3)}
                    </p>
                    <p className="font-mono text-[11px] text-neutral-600 tabular-nums">
                      Dice: {modelMetrics.sar_vision.held_out_flood.dice.toFixed(3)}
                    </p>
                  </div>
                  <div className="rounded-lg border border-neutral-200 bg-white p-2.5">
                    <p className="font-semibold text-neutral-900">Landslide Scars</p>
                    <p className="mt-1 font-mono text-[11px] text-neutral-600 tabular-nums">
                      IoU: {modelMetrics.sar_vision.held_out_landslide_scar.iou.toFixed(3)}
                    </p>
                    <p className="font-mono text-[11px] text-neutral-600 tabular-nums">
                      Dice: {modelMetrics.sar_vision.held_out_landslide_scar.dice.toFixed(3)}
                    </p>
                  </div>
                </div>
              </div>
            )}

            {modelMetrics?.stac_passes?.passes && (
              <div className="space-y-1.5">
                <p className="text-[11px] font-medium uppercase tracking-wider text-neutral-400">
                  Latest Sentinel-1 STAC Passes
                </p>
                {modelMetrics.stac_passes.passes.map((p) => (
                  <div
                    key={p.id}
                    className="rounded-lg border border-neutral-200 bg-white px-3 py-2 text-[11px]"
                  >
                    <p className="truncate font-mono font-medium text-neutral-900">{p.id}</p>
                    <p className="text-neutral-500">
                      {p.platform} · {p.datetime.slice(0, 19).replace("T", " ")} UTC ({p.source})
                    </p>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {tab === "reports" && (
          <div className="space-y-4">
            <form
              onSubmit={handleSubmit}
              className="space-y-2.5 rounded-xl border border-neutral-200 bg-neutral-50 p-3.5"
            >
              <div className="flex items-center justify-between">
                <h4 className="text-xs font-semibold text-neutral-900">Log Field Verification</h4>
                <span className="font-mono text-[10px] text-neutral-500">
                  {selectedZone ? selectedZone.h3_index : "No zone"}
                </span>
              </div>

              <div className="grid grid-cols-2 gap-2">
                <select
                  value={hazardType}
                  onChange={(e) =>
                    setHazardType(e.target.value as CreateFieldReportPayload["hazard_type"])
                  }
                  className="rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-xs text-neutral-800 outline-none focus:border-neutral-900"
                >
                  <option value="landslide">Landslide</option>
                  <option value="flood">Flood</option>
                  <option value="road_blockage">Road Blockage</option>
                  <option value="false_positive">False Positive</option>
                </select>
                <select
                  value={severity}
                  onChange={(e) =>
                    setSeverity(e.target.value as CreateFieldReportPayload["severity"])
                  }
                  className="rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-xs text-neutral-800 outline-none focus:border-neutral-900"
                >
                  <option value="low">Low</option>
                  <option value="medium">Medium</option>
                  <option value="high">High</option>
                  <option value="critical">Critical</option>
                </select>
              </div>

              <input
                type="text"
                required
                minLength={2}
                placeholder="Officer / Unit name"
                value={reporterName}
                onChange={(e) => setReporterName(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-xs text-neutral-900 placeholder:text-neutral-400 outline-none focus:border-neutral-900"
              />

              <textarea
                required
                minLength={4}
                rows={2}
                placeholder="Field notes (slope cracks, water gauge, blockage)..."
                value={notes}
                onChange={(e) => setNotes(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-xs text-neutral-900 placeholder:text-neutral-400 outline-none focus:border-neutral-900"
              />

              <button
                type="submit"
                disabled={!selectedZone || submitting}
                className="flex w-full items-center justify-center gap-1.5 rounded-lg bg-neutral-900 px-3 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 disabled:opacity-50"
              >
                <Send className="h-3.5 w-3.5" />
                {submitting ? "Submitting..." : "Submit Report"}
              </button>
              {submitMessage && (
                <p className="text-[11px] font-medium text-emerald-700">{submitMessage}</p>
              )}
            </form>

            <div className="space-y-2">
              <h4 className="text-[11px] font-medium uppercase tracking-wider text-neutral-400">
                Recent Officer Logs
              </h4>
              {reports.map((r) => (
                <div
                  key={r.id}
                  className="rounded-lg border border-neutral-200 bg-white p-3 space-y-1"
                >
                  <div className="flex items-center justify-between text-xs">
                    <span className="font-semibold text-neutral-900">{r.reporter_name}</span>
                    <span className="inline-flex items-center gap-1 text-[11px] font-medium capitalize text-neutral-600">
                      {r.verified && <CheckCircle2 className="h-3 w-3 text-emerald-600" />}
                      {r.hazard_type.replace("_", " ")}
                    </span>
                  </div>
                  <p className="text-xs text-neutral-600">{r.notes}</p>
                  <p className="font-mono text-[10px] text-neutral-400">
                    {r.h3_index} · {r.severity.toUpperCase()}
                  </p>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
