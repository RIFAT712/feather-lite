"use client";

// Contest statistics charts: plain SVG/HTML, colors from the validated
// --chart-accepted / --chart-pending / --chart-rejected and --heat-* tokens
// (globals.css). Every chart has a legend where it has 2+ series, a native
// tooltip on each mark and a table view, so no value is color- or hover-only.

import React from "react";
import { CheckCircle2, Clock, XCircle } from "lucide-react";
import { useI18n } from "@/i18n/I18nContext";
import type { ContestJuryPerformance, ContestWordBucket } from "@/lib/api";

const STATUS = [
  { key: "accepted", color: "var(--chart-accepted)", label: "feather-stats-col-accepted", Icon: CheckCircle2 },
  { key: "pending", color: "var(--chart-pending)", label: "feather-stats-col-pending", Icon: Clock },
  { key: "rejected", color: "var(--chart-rejected)", label: "feather-stats-col-rejected", Icon: XCircle },
] as const;

function ChartTable({ children }: { children: React.ReactNode }) {
  const { t } = useI18n();
  return (
    <details className="mt-3 text-xs">
      <summary className="cursor-pointer select-none text-muted-foreground hover:text-foreground w-fit">
        {t("feather-stats-chart-table")}
      </summary>
      <div className="mt-2 overflow-x-auto rounded-md border border-border/60">
        <table className="w-full text-xs [&_td]:px-2.5 [&_td]:py-1.5 [&_th]:px-2.5 [&_th]:py-1.5 [&_th]:text-start [&_th]:font-medium [&_th]:text-muted-foreground [&_tr]:border-b [&_tr]:border-border/50 whitespace-nowrap">
          {children}
        </table>
      </div>
    </details>
  );
}

function Legend({ items }: { items: { color: string; label: string; Icon?: React.ElementType }[] }) {
  return (
    <ul className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
      {items.map(({ color, label, Icon }) => (
        <li key={label} className="inline-flex items-center gap-1.5">
          <span className="h-2.5 w-2.5 rounded-sm shrink-0" style={{ background: color }} aria-hidden="true" />
          {Icon && <Icon className="h-3 w-3" aria-hidden="true" />}
          <span>{label}</span>
        </li>
      ))}
    </ul>
  );
}

/** Part-to-whole of the review status, total in the middle. */
export function StatusDonut({ counts }: { counts: { accepted: number; pending: number; rejected: number } }) {
  const { t, n } = useI18n();
  const total = counts.accepted + counts.pending + counts.rejected;
  const r = 52;
  const c = 2 * Math.PI * r;
  const parts = STATUS.map((s) => ({ ...s, value: counts[s.key] })).filter((p) => p.value > 0);
  const gap = parts.length > 1 ? 2 : 0; // 2px surface gap between segments
  let offset = 0;
  const pct = (v: number) => (total ? Math.round((v / total) * 100) : 0);

  return (
    <div>
      <div className="flex flex-col sm:flex-row items-center gap-5">
        <svg viewBox="0 0 140 140" className="h-36 w-36 shrink-0" role="img" aria-label={t("feather-stats-chart-status-title")}>
          <circle cx="70" cy="70" r={r} fill="none" stroke="var(--border)" strokeWidth="16" />
          {parts.map((p) => {
            const len = (p.value / total) * c;
            const seg = (
              <circle
                key={p.key}
                cx="70"
                cy="70"
                r={r}
                fill="none"
                stroke={p.color}
                strokeWidth="16"
                strokeDasharray={`${Math.max(len - gap, 0)} ${c}`}
                strokeDashoffset={-offset}
                transform="rotate(-90 70 70)"
              >
                <title>{`${t(p.label)}: ${n(p.value)} (${n(pct(p.value))}%)`}</title>
              </circle>
            );
            offset += len;
            return seg;
          })}
          <text x="70" y="68" textAnchor="middle" className="fill-foreground text-[22px] font-bold">
            {n(total)}
          </text>
          <text x="70" y="86" textAnchor="middle" className="fill-muted-foreground text-[10px]">
            {t("feather-stats-chart-articles")}
          </text>
        </svg>
        <ul className="w-full space-y-2 text-sm">
          {STATUS.map(({ key, color, label, Icon }) => (
            <li key={key} className="flex items-center gap-2">
              <span className="h-2.5 w-2.5 rounded-sm shrink-0" style={{ background: color }} aria-hidden="true" />
              <Icon className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
              <span className="text-foreground">{t(label)}</span>
              <span className="ms-auto font-semibold text-foreground tabular-nums">{n(counts[key])}</span>
              <span className="w-10 text-end text-xs text-muted-foreground tabular-nums">{n(pct(counts[key]))}%</span>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

/** Accepted vs rejected decisions per jury member. */
export function JuryActivityBars({ jury }: { jury: ContestJuryPerformance[] }) {
  const { t, n } = useI18n();
  const rows = jury.filter((j) => j.accepted_count + j.rejected_count > 0);
  if (rows.length === 0) {
    return <p className="text-xs text-muted-foreground italic">{t("feather-stats-chart-jury-empty")}</p>;
  }
  const maxTotal = Math.max(...rows.map((j) => j.accepted_count + j.rejected_count));
  const legend = STATUS.filter((s) => s.key !== "pending").map((s) => ({ color: s.color, label: t(s.label), Icon: s.Icon }));

  return (
    <div className="space-y-3">
      <Legend items={legend} />
      <ul className="space-y-2.5">
        {rows.map((j) => {
          const total = j.accepted_count + j.rejected_count;
          const tip = `${j.username}: ${t("feather-stats-col-accepted")} ${n(j.accepted_count)}, ${t("feather-stats-col-rejected")} ${n(j.rejected_count)}`;
          return (
            <li key={j.username} className="grid grid-cols-[minmax(0,9rem)_1fr] items-center gap-3 text-xs">
              <span className="break-words text-foreground">{j.username}</span>
              <div className="flex items-center gap-2" title={tip}>
                <div className="flex h-3 gap-[2px]" style={{ width: `${(total / maxTotal) * 100}%`, minWidth: "4px" }}>
                  {j.accepted_count > 0 && (
                    <span
                      className="h-full rounded-s-[2px] last:rounded-e-[4px]"
                      style={{ flex: j.accepted_count, background: "var(--chart-accepted)" }}
                    />
                  )}
                  {j.rejected_count > 0 && (
                    <span
                      className="h-full rounded-e-[4px] first:rounded-s-[2px]"
                      style={{ flex: j.rejected_count, background: "var(--chart-rejected)" }}
                    />
                  )}
                </div>
                <span className="font-semibold text-foreground tabular-nums">{n(total)}</span>
              </div>
            </li>
          );
        })}
      </ul>
      <ChartTable>
        <thead>
          <tr>
            <th>{t("feather-stats-chart-jury")}</th>
            <th>{t("feather-stats-col-accepted")}</th>
            <th>{t("feather-stats-col-rejected")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((j) => (
            <tr key={j.username}>
              <td>{j.username}</td>
              <td className="tabular-nums">{n(j.accepted_count)}</td>
              <td className="tabular-nums">{n(j.rejected_count)}</td>
            </tr>
          ))}
        </tbody>
      </ChartTable>
    </div>
  );
}

/** Articles per word-count band, with the contest minimum marked. */
export function WordHistogram({ buckets, minWords }: { buckets: ContestWordBucket[]; minWords: number }) {
  const { t, n } = useI18n();
  if (!buckets.length) return null;
  const W = 600;
  const H = 180;
  const pad = { l: 36, r: 8, t: 12, b: 28 };
  const plotW = W - pad.l - pad.r;
  const plotH = H - pad.t - pad.b;
  const maxCount = Math.max(...buckets.map((b) => b.count), 1);
  const step = Math.pow(10, Math.floor(Math.log10(maxCount)));
  const top = Math.ceil(maxCount / step) * step;
  const slot = plotW / buckets.length;
  const barW = Math.min(24, slot * 0.7);
  const bandLabel = (b: ContestWordBucket) =>
    b.to ? t("feather-stats-chart-words-band", n(b.from), n(b.to - 1)) : t("feather-stats-chart-words-band-open", n(b.from));
  const y = (v: number) => pad.t + plotH - (v / top) * plotH;
  const width = buckets[0].to - buckets[0].from;
  const minX = minWords > 0 && width > 0 ? pad.l + Math.min(minWords / width, buckets.length) * slot : null;
  const labelEvery = Math.ceil(buckets.length / 6);

  return (
    <div>
      <svg viewBox={`0 0 ${W} ${H}`} className="w-full h-auto" role="img" aria-label={t("feather-stats-chart-words-title")}>
        {[0, top / 2, top].map((v) => (
          <g key={v}>
            <line x1={pad.l} x2={W - pad.r} y1={y(v)} y2={y(v)} stroke="var(--border)" strokeWidth="1" />
            <text x={pad.l - 6} y={y(v) + 3} textAnchor="end" className="fill-muted-foreground text-[10px] tabular-nums">
              {n(v)}
            </text>
          </g>
        ))}
        {buckets.map((b, i) => {
          const h = (b.count / top) * plotH;
          const x = pad.l + i * slot + (slot - barW) / 2;
          return (
            <g key={b.from}>
              {h > 0 && (
                <path
                  d={`M${x},${pad.t + plotH} V${pad.t + plotH - h + Math.min(4, h)} q0,-${Math.min(4, h)} ${Math.min(4, barW / 2)},-${Math.min(4, h)} H${x + barW - Math.min(4, barW / 2)} q${Math.min(4, barW / 2)},0 ${Math.min(4, barW / 2)},${Math.min(4, h)} V${pad.t + plotH} Z`}
                  fill="var(--chart-neutral)"
                />
              )}
              <rect x={pad.l + i * slot} y={pad.t} width={slot} height={plotH} fill="transparent">
                <title>{`${bandLabel(b)}: ${n(b.count)}`}</title>
              </rect>
              {(i % labelEvery === 0 || !b.to) && (
                <text x={pad.l + i * slot} y={H - 10} className="fill-muted-foreground text-[10px] tabular-nums">
                  {b.to ? n(b.from) : `${n(b.from)}+`}
                </text>
              )}
            </g>
          );
        })}
        {minX !== null && (
          <g>
            <line x1={minX} x2={minX} y1={pad.t} y2={pad.t + plotH} stroke="var(--foreground)" strokeWidth="1.5" />
            <text x={minX + 4} y={pad.t + 9} className="fill-foreground text-[10px] font-medium">
              {t("feather-stats-chart-words-min", n(minWords))}
            </text>
          </g>
        )}
      </svg>
      <ChartTable>
        <thead>
          <tr>
            <th>{t("feather-stats-chart-words-col")}</th>
            <th>{t("feather-stats-chart-articles")}</th>
          </tr>
        </thead>
        <tbody>
          {buckets.map((b) => (
            <tr key={b.from}>
              <td>{bandLabel(b)}</td>
              <td className="tabular-nums">{n(b.count)}</td>
            </tr>
          ))}
        </tbody>
      </ChartTable>
    </div>
  );
}

/** Submissions per weekday x hour in the contest's time zone. */
export function SubmissionHeatmap({ grid, timeZone }: { grid: number[][]; timeZone: string }) {
  const { t, n, locale } = useI18n();
  const max = Math.max(0, ...grid.flat());
  if (max === 0) return null;
  // 1 Jan 2023 was a Sunday, matching weekday 0.
  const dayName = (d: number, style: "short" | "long") =>
    new Intl.DateTimeFormat(locale, { weekday: style, timeZone: "UTC" }).format(new Date(Date.UTC(2023, 0, 1 + d)));
  const level = (v: number) => (v === 0 ? 0 : Math.min(4, Math.ceil((v / max) * 4)));
  const hours = Array.from({ length: 24 }, (_, h) => h);

  return (
    <div>
      <div className="overflow-x-auto">
        <div className="grid min-w-[440px] grid-cols-[2.5rem_repeat(24,minmax(0,1fr))] gap-[2px] text-[10px]">
          <span />
          {hours.map((h) => (
            <span key={h} className="text-center text-muted-foreground tabular-nums">
              {h % 3 === 0 ? n(h) : ""}
            </span>
          ))}
          {grid.map((row, d) => (
            <React.Fragment key={d}>
              <span className="pe-1 text-end text-muted-foreground self-center">{dayName(d, "short")}</span>
              {row.map((v, h) => (
                <span
                  key={h}
                  className={`aspect-square rounded-[3px] ${v === 0 ? "border border-border/70" : ""}`}
                  style={v ? { background: `var(--heat-${level(v)})` } : undefined}
                  title={t("feather-stats-chart-heatmap-cell", dayName(d, "long"), n(h), n(v))}
                />
              ))}
            </React.Fragment>
          ))}
        </div>
      </div>
      <div className="mt-3 flex flex-wrap items-center justify-between gap-2 text-[11px] text-muted-foreground">
        <span>{t("feather-stats-chart-heatmap-tz", timeZone)}</span>
        <span className="inline-flex items-center gap-1">
          {t("feather-stats-chart-heatmap-less")}
          <span className="h-2.5 w-2.5 rounded-[2px] border border-border/70" />
          {[1, 2, 3, 4].map((l) => (
            <span key={l} className="h-2.5 w-2.5 rounded-[2px]" style={{ background: `var(--heat-${l})` }} />
          ))}
          {t("feather-stats-chart-heatmap-more")}
        </span>
      </div>
      <ChartTable>
        <thead>
          <tr>
            <th>{t("feather-stats-chart-day")}</th>
            {hours.map((h) => (
              <th key={h} className="tabular-nums">{n(h)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {grid.map((row, d) => (
            <tr key={d}>
              <td>{dayName(d, "long")}</td>
              {row.map((v, h) => (
                <td key={h} className="tabular-nums">{n(v)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </ChartTable>
    </div>
  );
}
