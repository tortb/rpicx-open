"use client";

import { useEffect, useState } from "react";
import { fieldInputCls as inputCls } from "@/components/ui/field";
import { Select } from "@/components/ui/select";
import { LoaderCircle, Save } from "lucide-react";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { useToast } from "@/components/admin/Toast";
import { fetchProject, updateProject, deleteProject, fetchMembers, addMember, removeMember, type ProjectMember } from "@/lib/console-api";
import { ROUTES } from "@/lib/routes";
import { ConfirmDialog } from "@/components/ui/overlay";
import { useI18n } from "@/lib/i18n/provider";


const ROLE_LABELS: Record<string, string> = {
  owner: "owner", admin: "admin", projects: "developer", viewer: "viewer",
};

export default function ProjectSettingsPage({ params }: { params: Promise<{ id: string }> }) {
  const { success, error: toastError } = useToast();
  const { t } = useI18n();
  const [id, setId] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [description, setDescription] = useState("");
  const [role, setRole] = useState("viewer");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [members, setMembers] = useState<ProjectMember[]>([]);
  const [memberEmail, setMemberEmail] = useState("");
  const [memberRole, setMemberRole] = useState("developer");
  const [addingMember, setAddingMember] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  useEffect(() => { params.then((p) => setId(p.id)); }, [params]);

  useEffect(() => {
    if (!id) return;
    (async () => {
      setLoading(true);
      setError(null);
      try {
        const detail = await fetchProject(id);
        setName(detail.project.name);
        setSlug(detail.project.slug);
        setDescription(detail.project.description);
        setRole(detail.role);
        setMembers((await fetchMembers(id)).items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, [id]);

  const save = async () => {
    if (!id) return;
    setSaving(true);
    try {
      await updateProject(id, { name: name.trim(), slug: slug.trim(), description });
      success(t("projects:projectSettings.saved"));
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const addUser = async () => {
    if (!id) return;
    setAddingMember(true);
    try {
      await addMember(id, { user_id: memberEmail.trim(), role: memberRole });
      success(t("projects:projectSettings.memberAdded"));
      setMemberEmail("");
      setMembers((await fetchMembers(id)).items);
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setAddingMember(false);
    }
  };

  const removeUser = async (userId: string) => {
    if (!id) return;
    try {
      await removeMember(id, userId);
      success(t("projects:projectSettings.memberRemoved"));
      setMembers((await fetchMembers(id)).items);
    } catch (e) {
      toastError((e as Error).message);
    }
  };

  if (loading) return <Skeleton className="h-40 w-full rounded-2xl" />;

  return (
    <div className="space-y-8">
      {error && <ErrorBar message={error} onRetry={() => window.location.reload()} />}

      <section className="rounded-2xl border border-line bg-surface-raised p-5">
        <h2 className="mb-3 text-sm font-semibold">{t("projects:projectSettings.infoTitle")}</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label className="mb-1 block text-xs text-muted">{t("projects:projectSettings.nameLabel")}</label>
            <input value={name} onChange={(e) => setName(e.target.value)} className={`${inputCls} w-full`} />
          </div>
          <div>
            <label className="mb-1 block text-xs text-muted">{t("projects:projectSettings.slugLabel")}</label>
            <input value={slug} onChange={(e) => setSlug(e.target.value.toLowerCase())} className={`${inputCls} w-full`} />
          </div>
        </div>
        <div className="mt-3">
          <label className="mb-1 block text-xs text-muted">{t("projects:projectSettings.descLabel")}</label>
          <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={2}
            className={`${inputCls} w-full resize-none`} />
        </div>
        <button onClick={() => void save()} disabled={saving}
          className="mt-4 inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50">
          {saving ? <LoaderCircle size={16} className="animate-spin" /> : <Save size={16} />}
          {t("common:common.save")}
        </button>
      </section>

      <section className="rounded-2xl border border-line bg-surface-raised p-5">
        <h2 className="mb-1 text-sm font-semibold">{t("projects:projectSettings.membersTitle")}</h2>
        <p className="mb-4 text-xs text-muted">{t("projects:projectSettings.roleLine", { role: ROLE_LABELS[role] ?? role })}</p>
        {(role === "owner" || role === "admin") && (
          <div className="mb-4 flex flex-wrap gap-3">
            <input value={memberEmail} onChange={(e) => setMemberEmail(e.target.value)}
              placeholder={t("projects:projectSettings.memberIdPlaceholder")} className={`${inputCls} flex-1`} />
            <Select
              value={memberRole}
              onChange={setMemberRole}
              aria-label={t("projects:projectSettings.memberRoleAria")}
              options={[
                { value: "admin", label: "admin" },
                { value: "developer", label: "developer" },
                { value: "viewer", label: "viewer" },
              ]}
              className="w-40"
            />
            <button onClick={() => void addUser()} disabled={addingMember || !memberEmail.trim()}
              className="inline-flex items-center gap-2 rounded-full bg-accent px-4 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50">
              {addingMember ? <LoaderCircle size={15} className="animate-spin" /> : null}
              {t("projects:projectSettings.addMemberBtn")}
            </button>
          </div>
        )}
        <div className="space-y-2">
          {members.map((m) => (
            <div key={m.user_id} className="flex items-center justify-between rounded-xl bg-surface px-4 py-2.5">
              <div className="flex items-center gap-3">
                <span className="font-mono text-xs">{m.user_id}</span>
                <span className="rounded-full bg-line px-2 py-0.5 text-[11px] text-muted">{ROLE_LABELS[m.role] ?? m.role}</span>
              </div>
              {(role === "owner" || role === "admin") && m.role !== "owner" && m.user_id !== "" && (
                <button onClick={() => void removeUser(m.user_id)} className="text-xs text-red-500 hover:underline">{t("projects:projectSettings.removeBtn")}</button>
              )}
            </div>
          ))}
        </div>
      </section>

      <section className="rounded-2xl border border-red-500/20 bg-red-500/5 p-5">
        <h2 className="mb-1 text-sm font-semibold text-red-600">{t("projects:projectSettings.dangerTitle")}</h2>
        <p className="mb-3 text-xs text-muted">{t("projects:projectSettings.dangerDesc")}</p>
        {role === "owner" && (
          <button onClick={() => setConfirmDelete(true)}
            className="rounded-full border border-red-500/40 px-4 py-2 text-sm font-medium text-red-600 transition hover:bg-red-500/10">
            {t("projects:projectSettings.deleteProjectBtn")}
          </button>
        )}
      </section>
      <ConfirmDialog
        open={confirmDelete}
        onClose={() => setConfirmDelete(false)}
        variant="danger"
        title={t("projects:projectSettings.deleteDialogTitle")}
        message={t("projects:projectSettings.deleteDialogMessage")}
        confirmLabel={t("projects:projectSettings.deleteProjectBtn")}
        onConfirm={async () => {
          if (!id) return;
          try {
            await deleteProject(id);
            window.location.assign(ROUTES.projects.list);
          } catch (e) {
            toastError((e as Error).message);
          }
        }}
      />
    </div>
  );
}
