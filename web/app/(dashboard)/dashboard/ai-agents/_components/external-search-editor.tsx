"use client"

import { useEffect, useState, type FormEvent } from "react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { OptionCombobox } from "@/components/option-combobox"
import { useI18n } from "@/i18n/provider"
import { fetchAIAgentExternalSearch, saveAIAgentExternalSearch, type AIAgentExternalSearchSettings } from "@/lib/api/admin"

const lists = ["allowed_domains", "blocked_domains", "allowed_users", "allowed_scenes", "public_keywords"] as const

export function ExternalSearchEditor({ agentId }: { agentId: number }) {
  const t = useI18n()
  const [settings, setSettings] = useState<AIAgentExternalSearchSettings>()
  const [revision, reload] = useState(0)
  const [enabled, setEnabled] = useState("inherit")
  const [error, setError] = useState("")
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    let active = true
    fetchAIAgentExternalSearch(agentId).then(value => {
      if (!active) return
      setSettings(value)
      setEnabled(String(value.external_search.enabled ?? "inherit"))
      setError("")
    }).catch((e: Error) => { if (active) setError(e.message) })
    return () => { active = false }
  }, [agentId, revision])
  if (!settings) return <section>{error || t("searchEditor.loading")}{error && <Button onClick={() => reload(n => n + 1)}>{t("searchEditor.retry")}</Button>}</section>
  const policy = settings.external_search
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!settings || busy) return
    const data = new FormData(event.currentTarget)
    const value = (name: string) => String(data.get(name) ?? "").trim()
    const optionalNumber = (name: string) => value(name) === "" ? undefined : Number(value(name))
    const next = { ...policy, enabled: enabled === "inherit" ? undefined : enabled === "true", force_disabled: data.has("force_disabled"),
      max_queries_per_response: optionalNumber("max_queries_per_response"), budget: {daily: optionalNumber("daily"), monthly: optionalNumber("monthly")} }
    setBusy(true)
    try {
      for (const key of lists) {
        const raw = value(key)
        const items = raw === "" ? null : raw === "[]" ? [] : raw.split(",").map(v => v.trim()).filter(Boolean)
        if (key === "allowed_users") {
          next[key] = items?.map(Number) ?? null
          if (next[key]?.some(id => !Number.isSafeInteger(id) || id <= 0)) throw new Error(t("searchEditor.invalidUsers"))
        } else next[key] = items
      }
      const providers = ["brave", "google"].filter(name => data.has(name)).map(name => ({name, weight: Number(value(name+"Weight")), price_per_query: Number(value(name+"Price"))}))
      next.providers = providers.length || data.has("emptyProviders") ? providers : null
      await saveAIAgentExternalSearch({ scope: "agent", scope_id: agentId, owner_id: settings.owner_id, team_id: settings.team_id, tenant_id: Number(value("tenant")), version: settings.version, external_search: next })
      setSettings(undefined)
      reload(n => n + 1)
      toast.success(t("searchEditor.saved"))
    } catch (e) { setError((e as Error).message) }
    finally { setBusy(false) }
  }
  return <form onSubmit={save} className="space-y-3 rounded-md border p-4">
    <h3 className="font-medium">{t("searchEditor.title")}</h3>
    {!settings.configured && <p>{t("searchEditor.unconfigured")}</p>}
    <fieldset disabled={busy || !settings.can_edit} className="grid gap-3 sm:grid-cols-2">
      <label>{t("searchEditor.tenant")}<Input name="tenant" type="number" min="1" required readOnly={settings.configured} defaultValue={settings.tenant_id || ""}/></label>
      <label>{t("searchEditor.enabled")}<OptionCombobox value={enabled} placeholder={t("searchEditor.inherit")} disabled={busy || !settings.can_edit} onChange={setEnabled} options={["inherit","true","false"].map(value => ({value,label:t("searchEditor."+value)}))}/></label>
      <label><input type="checkbox" name="force_disabled" defaultChecked={policy.force_disabled}/> {t("searchEditor.force_disabled")}</label>
      {(["max_queries_per_response","daily","monthly"] as const).map(key => <label key={key}>{t("searchEditor."+key)}<Input type="number" min="0" name={key} defaultValue={key === "max_queries_per_response" ? policy[key] : policy.budget[key]}/></label>)}
      <p className="sm:col-span-2">{t("searchEditor.listHelp")}</p>
      {lists.map(key => <label key={key}>{t("searchEditor."+key)}<Input name={key} defaultValue={policy[key]?.join(", ") || (policy[key] ? "[]" : "")}/></label>)}
      {["brave","google"].map(name => {
        const provider = policy.providers?.find(p => p.name === name)
        return <div key={name} className="space-y-1"><label><input name={name} type="checkbox" defaultChecked={!!provider}/> {name}</label>
          <label>{t("searchEditor.weight")}<Input type="number" min="1" max="1000" name={name+"Weight"} defaultValue={provider?.weight ?? 1}/></label>
          <label>{t("searchEditor.price")}<Input type="number" min="1" name={name+"Price"} defaultValue={provider?.price_per_query ?? 1}/></label></div>
      })}
      <label><input type="checkbox" name="emptyProviders" defaultChecked={policy.providers?.length === 0}/> {t("searchEditor.emptyProviders")}</label>
      {settings.can_edit && <Button type="submit">{t(busy ? "searchEditor.saving" : "searchEditor.save")}</Button>}
    </fieldset>
    {error && <p role="alert">{error}</p>}
  </form>
}
