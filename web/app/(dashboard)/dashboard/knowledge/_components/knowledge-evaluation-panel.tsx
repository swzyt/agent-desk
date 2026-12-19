"use client"

import { useCallback, useEffect, useState } from "react"
import { formatDateTime } from "@/lib/utils"
import { toast } from "sonner"
import { useI18n } from "@/i18n/provider"
import { Button } from "@/components/ui/button"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import { createKnowledgeEvaluationExport, downloadKnowledgeEvaluationExport, fetchKnowledgeEvaluationDetails, fetchKnowledgeEvaluationReports, runKnowledgeEvaluation, type KnowledgeEvaluationDetail, type KnowledgeEvaluationReport } from "@/lib/api/admin"
import { DownloadIcon, EyeIcon, PlayIcon, RefreshCwIcon } from "lucide-react"

export function KnowledgeEvaluationPanel({ knowledgeBaseId }: { knowledgeBaseId: number | null }) {
  const t = useI18n()
  const [reports, setReports] = useState<KnowledgeEvaluationReport[]>([])
  const [details, setDetails] = useState<KnowledgeEvaluationDetail[] | null>(null)
  const [loading, setLoading] = useState(false)
  const [running, setRunning] = useState(false)
  const [exporting, setExporting] = useState<number | null>(null)
  const load = useCallback(async () => {
    if (!knowledgeBaseId) return
    setLoading(true)
    try { setReports(await fetchKnowledgeEvaluationReports(knowledgeBaseId)) }
    catch (error) { toast.error(error instanceof Error ? error.message : t("knowledge.evaluationLoadFailed")) }
    finally { setLoading(false) }
  }, [knowledgeBaseId, t])
  useEffect(() => { void load() }, [load])
  async function start() {
    if (!knowledgeBaseId || running) return
    setRunning(true)
    try { await runKnowledgeEvaluation(knowledgeBaseId); toast.success(t("knowledge.evaluationRunSuccess")); setDetails(null); await load() }
    catch (error) { toast.error(error instanceof Error ? error.message : t("knowledge.evaluationRunFailed")) }
    finally { setRunning(false) }
  }
  async function view(id: number) {
    if (!knowledgeBaseId) return
    try { setDetails(await fetchKnowledgeEvaluationDetails(knowledgeBaseId, id)) }
    catch (error) { toast.error(error instanceof Error ? error.message : t("knowledge.evaluationLoadFailed")) }
  }
  async function exportRun(id: number) {
    if (!knowledgeBaseId || exporting !== null) return
    setExporting(id)
    try { const exportId = await createKnowledgeEvaluationExport(knowledgeBaseId, id); await downloadKnowledgeEvaluationExport(knowledgeBaseId, exportId) }
    catch (error) { toast.error(error instanceof Error ? error.message : t("knowledge.evaluationExportFailed")) }
    finally { setExporting(null) }
  }
  return <section className="space-y-4 p-4">
    <div className="flex flex-wrap items-center justify-between gap-2"><div><h2 className="text-sm font-semibold">{t("knowledge.evaluation")}</h2><p className="text-xs text-muted-foreground">{t("knowledge.evaluationCases")}</p></div><div className="flex gap-2"><Button variant="outline" size="sm" onClick={() => void load()} disabled={loading}><RefreshCwIcon className={`size-4 ${loading ? "animate-spin" : ""}`} />{t("knowledge.evaluationRefresh")}</Button><Button size="sm" onClick={() => void start()} disabled={running || loading}><PlayIcon className="size-4" />{running ? t("knowledge.evaluationRunning") : t("knowledge.evaluationRun")}</Button></div></div>
    {reports.length === 0 ? <p className="py-8 text-center text-sm text-muted-foreground">{t("knowledge.evaluationNoRuns")}</p> : <div className="overflow-x-auto"><Table><TableHeader><TableRow><TableHead>{t("knowledge.evaluationDate")}</TableHead><TableHead>{t("knowledge.evaluationStatus")}</TableHead><TableHead>{t("knowledge.evaluationCases")}</TableHead><TableHead>Hit@5</TableHead><TableHead>{t("knowledge.evaluationFailed")}</TableHead><TableHead className="text-right">{t("knowledge.columnActions")}</TableHead></TableRow></TableHeader><TableBody>{reports.map((r) => <TableRow key={r.id}><TableCell>{r.startedAt ? formatDateTime(r.startedAt) : "—"}</TableCell><TableCell>{r.status}</TableCell><TableCell>{r.metrics.recall5.total}</TableCell><TableCell>{r.metrics.recall5.passed}</TableCell><TableCell>{r.metrics.failures}</TableCell><TableCell className="text-right"><div className="flex justify-end gap-1"><Button size="sm" variant="ghost" onClick={() => void view(r.id)} aria-label={t("knowledge.evaluationDetails")}><EyeIcon className="size-4" />{t("knowledge.evaluationDetails")}</Button><Button size="sm" variant="ghost" disabled={exporting !== null} onClick={() => void exportRun(r.id)} aria-label={t("knowledge.evaluationExport")}><DownloadIcon className="size-4" />{exporting === r.id ? t("knowledge.evaluationExporting") : t("knowledge.evaluationExport")}</Button></div></TableCell></TableRow>)}</TableBody></Table></div>}
    {details ? <div className="space-y-3 border-t pt-4"><h3 className="text-sm font-medium">{t("knowledge.evaluationDetails")}</h3>{details.map((d) => <article key={d.caseId} className="space-y-1 border-b pb-3 text-sm"><p className="font-medium">{d.question}</p><p className="text-muted-foreground">{t("knowledge.evaluationExpected")}: {d.expectedAnswer || "—"}</p><p>{t("knowledge.evaluationAnswer")}: {d.answer.answer || "—"}</p><p className="text-xs text-muted-foreground">{t("knowledge.evaluationHit5")}: {String(d.observation.ranking.hitAt5)} · {d.context.length} hits</p></article>)}</div> : null}
  </section>
}
