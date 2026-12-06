"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import QRCode from "qrcode";
import jsQR from "jsqr";
import { ArrowDown, ArrowUp, Eye, GripVertical, Plus } from "lucide-react";
import { Badge, Button, Switch, Textarea } from "@/components/ui/primitives";
import { Dialog } from "@/components/ui/overlay";
import { MultiSelect, Select } from "@/components/ui/select";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { Field, TextInput } from "@/components/ui/field";
import { PlatformIcon, ContactCard } from "@/components/site/contact-card";
import { useI18n } from "@/lib/i18n/provider";
import { LOCALE_LABELS, SUPPORTED_LOCALES, type Locale } from "@/lib/i18n/locale";
import { SHOW_ON, type ContactChannel as PublicChannel, type ShowOn } from "@/lib/site-info";
import {
  describeSiteError,
  createChannel,
  deleteChannel,
  detectChannel,
  fetchAdminChannels,
  fetchPlatformPresets,
  reorderChannels,
  updateChannel,
  uploadQRFile,
  type AdminChannel,
  type ChannelInput,
  type Detection,
  type PlatformPreset,
} from "@/lib/site-info-api";

/** 编辑器草稿：与后端 ChannelInput 同构，二维码另存本地预览。 */
type Draft = {
  id?: string;
  platform: string;
  value: string;
  canonical_url: string;
  qr_file_id: string | null;
  enabled: boolean;
  show_on: string[];
  locales: string[];
  title_i18n: Record<string, string>;
  description_i18n: Record<string, string>;
};

const EMPTY_DRAFT: Draft = {
  platform: "email",
  value: "",
  canonical_url: "",
  qr_file_id: null,
  enabled: true,
  show_on: [...SHOW_ON],
  locales: [],
  title_i18n: {},
  description_i18n: {},
};

function toPublicChannel(channel: AdminChannel): PublicChannel {
  return {
    id: channel.id,
    platform: channel.platform,
    value: channel.value,
    url: channel.canonical_url,
    qr_url: channel.qr_file_id ? `/api/v1/site-files/${channel.qr_file_id}` : "",
    show_on: (channel.show_on ?? ["contact_page"]) as ShowOn[],
    locales: channel.locales ?? [],
    title_i18n: channel.title_i18n ?? {},
    description_i18n: channel.description_i18n ?? {},
  };
}

/** 用浏览器解码上传图片，确认它确实是二维码并读出内容（不匹配时只提示，不拦截）。 */
async function decodeQR(blob: Blob): Promise<{ ok: boolean; text: string }> {
  const bitmap = await createImageBitmap(blob);
  const canvas = document.createElement("canvas");
  canvas.width = bitmap.width;
  canvas.height = bitmap.height;
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  if (!ctx) return { ok: false, text: "" };
  ctx.drawImage(bitmap, 0, 0);
  bitmap.close();
  const result = jsQR(ctx.getImageData(0, 0, canvas.width, canvas.height).data, canvas.width, canvas.height);
  return { ok: Boolean(result?.data), text: result?.data ?? "" };
}

/** 由规范化链接在本地生成二维码（不调用第三方服务），返回 PNG blob。 */
async function generateQR(text: string): Promise<Blob> {
  const canvas = document.createElement("canvas");
  await QRCode.toCanvas(canvas, text, { width: 512, margin: 2 });
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
  if (!blob) throw new Error("canvas export failed");
  return blob;
}

/**
 * 生成二维码用的链接：优先服务端规范化结果；手动输入时只接受 https，
 * 避免把 javascript:/data: 之类编码进二维码。
 */
function qrSource(draft: Draft | null): string {
  if (!draft) return "";
  if (draft.canonical_url) return draft.canonical_url;
  const typed = draft.value.trim();
  return /^https:\/\//i.test(typed) ? typed : "";
}

function missingLocales(draft: Draft): string[] {
  return SUPPORTED_LOCALES.filter((locale) => !(draft.title_i18n[locale] ?? "").trim());
}

export function ChannelsTab() {
  const { t, locale } = useI18n();
  const { success, error: toastError } = useToast();
  const [channels, setChannels] = useState<AdminChannel[]>([]);
  const [presets, setPresets] = useState<PlatformPreset[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [paste, setPaste] = useState("");
  const [detection, setDetection] = useState<Detection | null>(null);
  const [detectPlatform, setDetectPlatform] = useState("");
  const [editor, setEditor] = useState<Draft | null>(null);
  const [qrNotice, setQrNotice] = useState<string | null>(null);
  const [previewNarrow, setPreviewNarrow] = useState(false);
  const [pendingDelete, setPendingDelete] = useState<AdminChannel | null>(null);
  const dragIndex = useRef<number | null>(null);

  const reload = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [list, presetList] = await Promise.all([fetchAdminChannels(), fetchPlatformPresets()]);
      setChannels([...list.items].sort((a, b) => a.sort_order - b.sort_order));
      setPresets(presetList.items);
    } catch (e) {
      setError(describeSiteError(t, e));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    queueMicrotask(() => void reload());
  }, [reload]);

  const presetMap = useMemo(() => new Map(presets.map((p) => [p.id, p])), [presets]);
  const platformOptions = useMemo(
    () => presets.map((p) => ({ value: p.id, label: p.title_i18n[locale] || p.title_i18n["zh-CN"] || p.id })),
    [presets, locale]
  );
  const showOnOptions = useMemo(
    () => [
      { value: "contact_page", label: t("admin:siteInfo.showOnContactPage") },
      { value: "footer", label: t("admin:siteInfo.showOnFooter") },
      { value: "error_pages", label: t("admin:siteInfo.showOnErrorPages") },
    ],
    [t]
  );
  const localeOptions = useMemo(
    () => SUPPORTED_LOCALES.map((l) => ({ value: l, label: LOCALE_LABELS[l] })),
    []
  );

  async function onDetect() {
    const input = paste.trim();
    if (!input) return;
    setBusy(true);
    setError(null);
    try {
      const res = await detectChannel(input);
      setDetection(res.detection);
      setDetectPlatform(res.detection.platform);
    } catch (e) {
      setError(describeSiteError(t, e));
    } finally {
      setBusy(false);
    }
  }

  /** 识别结果只是预填：管理员可改平台，改完后规范化交给服务端在保存时完成。 */
  function applyDetection() {
    if (!detection) return;
    const preset = presetMap.get(detectPlatform || detection.platform);
    const suggested = preset?.suggested_locales?.length ? preset.suggested_locales : [];
    setEditor({
      ...EMPTY_DRAFT,
      platform: detectPlatform || detection.platform,
      value: detection.value,
      canonical_url: detection.canonical_url,
      locales: [...suggested],
      show_on: [...SHOW_ON],
    });
  }

  function openEditor(channel: AdminChannel) {
    setEditor({
      id: channel.id,
      platform: channel.platform,
      value: channel.value,
      canonical_url: channel.canonical_url,
      qr_file_id: channel.qr_file_id,
      enabled: channel.enabled,
      show_on: channel.show_on?.length ? [...channel.show_on] : [...SHOW_ON],
      locales: channel.locales ? [...channel.locales] : [],
      title_i18n: channel.title_i18n ?? {},
      description_i18n: channel.description_i18n ?? {},
    });
  }

  async function onSave() {
    if (!editor) return;
    setBusy(true);
    setError(null);
    const input: ChannelInput = {
      platform: editor.platform,
      value: editor.value,
      canonical_url: editor.canonical_url || undefined,
      qr_file_id: editor.qr_file_id,
      enabled: editor.enabled,
      show_on: editor.show_on,
      locales: editor.locales,
      title_i18n: editor.title_i18n,
      description_i18n: editor.description_i18n,
    };
    try {
      const res = editor.id
        ? await updateChannel(editor.id, input)
        : await createChannel(input);
      setChannels((current) => {
        const next = editor.id
          ? current.map((c) => (c.id === editor.id ? res.channel : c))
          : [...current, res.channel];
        return [...next].sort((a, b) => a.sort_order - b.sort_order);
      });
      setEditor(null);
      setDetection(null);
      setPaste("");
      success(editor.id ? t("admin:siteInfo.chUpdated") : t("admin:siteInfo.chCreated"));
    } catch (e) {
      setError(describeSiteError(t, e));
      toastError(describeSiteError(t, e));
    } finally {
      setBusy(false);
    }
  }

  async function onToggle(channel: AdminChannel, enabled: boolean) {
    setBusy(true);
    try {
      const res = await updateChannel(channel.id, {
        platform: channel.platform,
        value: channel.value,
        canonical_url: channel.canonical_url,
        qr_file_id: channel.qr_file_id,
        enabled,
        show_on: channel.show_on ?? [],
        locales: channel.locales ?? [],
        title_i18n: channel.title_i18n ?? {},
        description_i18n: channel.description_i18n ?? {},
      });
      setChannels((current) => current.map((c) => (c.id === channel.id ? res.channel : c)));
    } catch (e) {
      toastError(describeSiteError(t, e));
    } finally {
      setBusy(false);
    }
  }

  async function move(index: number, delta: number) {
    const next = [...channels];
    const target = index + delta;
    if (target < 0 || target >= next.length) return;
    [next[index], next[target]] = [next[target], next[index]];
    setChannels(next);
    try {
      await reorderChannels(next.map((c) => c.id));
    } catch (e) {
      toastError(describeSiteError(t, e));
      void reload();
    }
  }

  async function onDrop(from: number, to: number) {
    if (from === to || to < 0 || to >= channels.length) return;
    const next = [...channels];
    const [moved] = next.splice(from, 1);
    next.splice(to, 0, moved);
    await reorderChannels(next.map((c) => c.id)).catch((e: Error) => toastError(describeSiteError(t, e)));
    setChannels(next);
  }

  async function onConfirmDelete() {
    if (!pendingDelete) return;
    setBusy(true);
    try {
      await deleteChannel(pendingDelete.id);
      setChannels((current) => current.filter((c) => c.id !== pendingDelete.id));
      setPendingDelete(null);
      success(t("admin:siteInfo.chDeleted"));
    } catch (e) {
      toastError(describeSiteError(t, e));
    } finally {
      setBusy(false);
    }
  }

  async function onQRUpload(file: File) {
    if (!editor) return;
    setBusy(true);
    setQrNotice(null);
    try {
      const decoded = await decodeQR(file);
      const res = await uploadQRFile(file, file.name || "qr.png");
      setEditor({ ...editor, qr_file_id: res.file.id });
      if (!decoded.ok) setQrNotice(t("admin:siteInfo.chQrNotDecodable"));
      else if (editor.canonical_url && !decoded.text.includes(editor.canonical_url)) {
        // 内容与所选平台不匹配：只提示，仍允许保存（管理员可能有其他用途）。
        setQrNotice(t("admin:siteInfo.chQrMismatch"));
      } else setQrNotice(t("admin:siteInfo.chQrReady"));
    } catch (e) {
      toastError(describeSiteError(t, e));
    } finally {
      setBusy(false);
    }
  }

  async function onQRGenerate() {
    if (!editor) return;
    const source = qrSource(editor);
    if (!source) return;
    setBusy(true);
    try {
      const blob = await generateQR(source);
      const res = await uploadQRFile(blob, "qr.png");
      setEditor({ ...editor, qr_file_id: res.file.id });
      setQrNotice(t("admin:siteInfo.chQrReady"));
    } catch (e) {
      toastError(describeSiteError(t, e));
    } finally {
      setBusy(false);
    }
  }

  if (loading) return <Skeleton className="h-64 w-full" />;

  const previewDraft: AdminChannel | null = editor
    ? {
        id: editor.id ?? "preview",
        platform: editor.platform,
        value: editor.value,
        canonical_url: editor.canonical_url,
        qr_file_id: editor.qr_file_id,
        enabled: editor.enabled,
        sort_order: 0,
        show_on: editor.show_on as ShowOn[],
        locales: editor.locales,
        title_i18n: editor.title_i18n,
        description_i18n: editor.description_i18n,
      }
    : null;

  return (
    <div className="space-y-6" data-testid="admin-site-channels">
      {error && <ErrorBar message={error} />}

      <section className="rounded-2xl border border-line bg-surface-raised p-6">
        <h2 className="font-semibold">{t("admin:siteInfo.chSmartTitle")}</h2>
        <p className="mt-1 text-[12px] text-muted">{t("admin:siteInfo.chSmartHint")}</p>
        <div className="mt-3 flex flex-wrap gap-2">
          <TextInput
            data-testid="ch-paste"
            className="min-w-64 flex-1"
            value={paste}
            placeholder={t("admin:siteInfo.chSmartPlaceholder")}
            onChange={(e) => setPaste(e.target.value)}
          />
          <Button data-testid="ch-detect" disabled={busy || !paste.trim()} onClick={() => void onDetect()}>
            {t("admin:siteInfo.chDetect")}
          </Button>
          <Button variant="secondary" data-testid="ch-manual" onClick={() => setEditor({ ...EMPTY_DRAFT })}>
            <Plus size={16} />
            {t("admin:siteInfo.chManual")}
          </Button>
        </div>

        {detection && (
          <div className="mt-4 rounded-xl border border-line bg-surface p-4" data-testid="ch-detection">
            <div className="flex items-center gap-2">
              <PlatformIcon platform={detectPlatform || detection.platform} />
              <span className="text-sm font-medium">
                {detectPlatform || detection.platform}
                {detection.ambiguous && (
                  <Badge tone="warning" className="ml-2">
                    {t("admin:siteInfo.chAmbiguous")}
                  </Badge>
                )}
              </span>
            </div>
            <p className="mt-2 break-all font-mono text-[12px] text-muted">{detection.canonical_url}</p>
            {detection.ambiguous && detection.alternatives?.length ? (
              <div className="mt-3 max-w-xs">
                <Field label={t("admin:siteInfo.chPickPlatform")}>
                  <Select
                    value={detectPlatform}
                    onChange={setDetectPlatform}
                    options={(detection.alternatives ?? []).map((id) => ({
                      value: id,
                      label: presetMap.get(id)?.title_i18n[locale] || id,
                    }))}
                    searchable={false}
                  />
                </Field>
              </div>
            ) : null}
            <div className="mt-3">
              <Button size="sm" data-testid="ch-apply" onClick={applyDetection}>
                {t("admin:siteInfo.chApply")}
              </Button>
            </div>
          </div>
        )}
      </section>

      <section>
        <div className="mb-3 flex items-center justify-between">
          <h2 className="font-semibold">{t("admin:siteInfo.chListTitle")}</h2>
          <span className="text-[12px] text-muted">{t("admin:siteInfo.chDragHint")}</span>
        </div>
        {channels.length === 0 ? (
          <EmptyState title={t("admin:siteInfo.chEmpty")} />
        ) : (
          <ul className="space-y-2">
            {channels.map((channel, index) => {
              const preset = presetMap.get(channel.platform);
              const missing = SUPPORTED_LOCALES.filter(
                (l) => !(channel.title_i18n?.[l] ?? "").trim()
              );
              return (
                <li
                  key={channel.id}
                  draggable
                  onDragStart={() => {
                    dragIndex.current = index;
                  }}
                  onDragOver={(e) => e.preventDefault()}
                  onDrop={() => {
                    if (dragIndex.current !== null) void onDrop(dragIndex.current, index);
                    dragIndex.current = null;
                  }}
                  className="flex flex-wrap items-center gap-3 rounded-2xl border border-line bg-surface-raised p-4"
                  data-testid={`ch-item-${channel.platform}-${index}`}
                >
                  <span className="text-muted" aria-hidden>
                    <GripVertical size={16} />
                  </span>
                  <PlatformIcon platform={channel.platform} />
                  <div className="min-w-0 flex-1">
                    <p className="truncate font-medium">
                      {preset?.title_i18n[locale] || preset?.title_i18n["zh-CN"] || channel.platform}
                    </p>
                    <p className="truncate text-[12px] text-muted">{channel.canonical_url || channel.value}</p>
                  </div>
                  {missing.length > 0 && (
                    <Badge tone="warning" data-testid="ch-incomplete">
                      {t("admin:siteInfo.chIncomplete", { missing: missing.length })}
                    </Badge>
                  )}
                  <div className="flex items-center gap-1">
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t("admin:siteInfo.moveUp")}
                      disabled={index === 0}
                      onClick={() => void move(index, -1)}
                      data-testid={`ch-up-${index}`}
                    >
                      <ArrowUp size={16} />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      aria-label={t("admin:siteInfo.moveDown")}
                      disabled={index === channels.length - 1}
                      onClick={() => void move(index, 1)}
                      data-testid={`ch-down-${index}`}
                    >
                      <ArrowDown size={16} />
                    </Button>
                  </div>
                  <Switch
                    checked={channel.enabled}
                    onChange={(v) => void onToggle(channel, v)}
                    label={t("admin:siteInfo.chEnabled")}
                  />
                  <Button variant="secondary" size="sm" data-testid={`ch-edit-${index}`} onClick={() => openEditor(channel)}>
                    {t("admin:siteInfo.edit")}
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => setPendingDelete(channel)}>
                    {t("admin:siteInfo.delete")}
                  </Button>
                </li>
              );
            })}
          </ul>
        )}
      </section>

      <Dialog
        open={Boolean(editor)}
        onClose={() => setEditor(null)}
        title={editor?.id ? t("admin:siteInfo.chEditTitle") : t("admin:siteInfo.chCreateTitle")}
        size="lg"
        footer={
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setEditor(null)}>
              {t("admin:siteInfo.cancel")}
            </Button>
            <Button data-testid="ch-save" disabled={busy || !editor?.value.trim()} onClick={() => void onSave()}>
              {t("admin:siteInfo.save")}
            </Button>
          </div>
        }
      >
        {editor && (
          <div className="space-y-4">
            <div className="grid gap-4 md:grid-cols-2">
              <Field label={t("admin:siteInfo.chPlatform")}>
                <Select
                  value={editor.platform}
                  onChange={(picked) => {
                    const suggested = presetMap.get(picked)?.suggested_locales ?? [];
                    setEditor({ ...editor, platform: picked, locales: [...suggested] });
                  }}
                  options={platformOptions}
                  searchable={false}
                  clearable={false}
                />
              </Field>
              <Field label={t("admin:siteInfo.chEnabled")}>
                <div className="pt-1">
                  <Switch
                    checked={editor.enabled}
                    onChange={(v) => setEditor({ ...editor, enabled: v })}
                    label={t("admin:siteInfo.chEnabled")}
                  />
                </div>
              </Field>
            </div>

            <Field label={t("admin:siteInfo.chValue")} hint={t("admin:siteInfo.chValueHint")}>
              <TextInput
                data-testid="ch-value"
                value={editor.value}
                onChange={(e) => setEditor({ ...editor, value: e.target.value })}
              />
            </Field>

            <div className="grid gap-4 md:grid-cols-2">
              <Field label={t("admin:siteInfo.chShowOn")}>
                <MultiSelect
                  value={editor.show_on}
                  onChange={(v) => setEditor({ ...editor, show_on: v })}
                  options={showOnOptions}
                  searchable={false}
                />
              </Field>
              <Field label={t("admin:siteInfo.chLocales")} hint={t("admin:siteInfo.chLocalesHint")}>
                <MultiSelect
                  value={editor.locales}
                  onChange={(v) => setEditor({ ...editor, locales: v })}
                  options={localeOptions}
                  searchable={false}
                  placeholder={t("admin:siteInfo.chLocalesAll")}
                />
              </Field>
            </div>

            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-medium">{t("admin:siteInfo.chContentTitle")}</h3>
                {missingLocales(editor).length > 0 && (
                  <Badge tone="warning" data-testid="ch-missing-locales">
                    {t("admin:siteInfo.chIncomplete", { missing: missingLocales(editor).length })}
                  </Badge>
                )}
              </div>
              <p className="text-[12px] text-muted">{t("admin:siteInfo.chFallbackHint")}</p>
              {SUPPORTED_LOCALES.map((entry: Locale) => (
                <div key={entry} className="rounded-xl border border-line bg-surface p-3">
                  <p className="mb-2 text-[12px] font-medium text-muted">{LOCALE_LABELS[entry]}</p>
                  <TextInput
                    data-testid={`ch-title-${entry}`}
                    placeholder={t("admin:siteInfo.chTitle")}
                    className="mb-2"
                    value={editor.title_i18n[entry] ?? ""}
                    onChange={(e) => setEditor({ ...editor, title_i18n: { ...editor.title_i18n, [entry]: e.target.value } })}
                  />
                  <Textarea
                    rows={2}
                    placeholder={t("admin:siteInfo.chDescription")}
                    value={editor.description_i18n[entry] ?? ""}
                    onChange={(e) =>
                      setEditor({ ...editor, description_i18n: { ...editor.description_i18n, [entry]: e.target.value } })
                    }
                  />
                </div>
              ))}
            </div>

            <div className="rounded-xl border border-line bg-surface p-3">
              <h3 className="text-sm font-medium">{t("admin:siteInfo.chQrTitle")}</h3>
              <p className="mt-1 text-[12px] text-muted">{t("admin:siteInfo.chQrHint")}</p>
              <div className="mt-3 flex flex-wrap items-center gap-2">
                <label className="inline-flex">
                  <input
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    data-testid="ch-qr-file"
                    className="text-sm"
                    onChange={(e) => {
                      const file = e.target.files?.[0];
                      if (file) void onQRUpload(file);
                      e.target.value = "";
                    }}
                  />
                </label>
                <Button
                  variant="secondary"
                  size="sm"
                  data-testid="ch-qr-generate"
                  disabled={!qrSource(editor) || busy}
                  onClick={() => void onQRGenerate()}
                >
                  {t("admin:siteInfo.chQrGenerate")}
                </Button>
                {editor.qr_file_id && (
                  <Button variant="ghost" size="sm" onClick={() => setEditor({ ...editor, qr_file_id: null })}>
                    {t("admin:siteInfo.chQrRemove")}
                  </Button>
                )}
              </div>
              {qrNotice && (
                <p className="mt-2 text-[12px] text-warning" role="status" data-testid="ch-qr-notice">
                  {qrNotice}
                </p>
              )}
            </div>

            <div className="rounded-xl border border-line bg-surface p-4">
              <div className="mb-2 flex items-center gap-2">
                <Eye size={16} />
                <span className="text-sm font-medium">{t("admin:siteInfo.chPreviewTitle")}</span>
                <span className="ml-auto flex items-center gap-1">
                  <button
                    type="button"
                    data-testid="ch-preview-desktop"
                    aria-pressed={!previewNarrow}
                    onClick={() => setPreviewNarrow(false)}
                    className={
                      previewNarrow
                        ? "rounded-pill border border-line px-3 py-1 text-xs text-muted transition-standard hover:text-foreground"
                        : "rounded-pill border border-accent px-3 py-1 text-xs text-accent"
                    }
                  >
                    {t("admin:siteInfo.chPreviewDesktop")}
                  </button>
                  <button
                    type="button"
                    data-testid="ch-preview-mobile"
                    aria-pressed={previewNarrow}
                    onClick={() => setPreviewNarrow(true)}
                    className={
                      previewNarrow
                        ? "rounded-pill border border-accent px-3 py-1 text-xs text-accent"
                        : "rounded-pill border border-line px-3 py-1 text-xs text-muted transition-standard hover:text-foreground"
                    }
                  >
                    {t("admin:siteInfo.chPreviewMobile")}
                  </button>
                </span>
              </div>
              <div
                data-testid="ch-preview"
                className={previewNarrow ? "mx-auto w-[390px] max-w-full rounded-2xl border border-line p-2" : "w-full"}
              >
                {previewDraft && (
                  <ContactCard channel={toPublicChannel(previewDraft)} locale={locale as Locale} />
                )}
              </div>
            </div>
          </div>
        )}
      </Dialog>

      <ConfirmDialog
        open={Boolean(pendingDelete)}
        title={t("admin:siteInfo.chDeleteTitle")}
        description={t("admin:siteInfo.chDeleteDescription")}
        confirmText={t("admin:siteInfo.delete")}
        danger
        busy={busy}
        onConfirm={() => void onConfirmDelete()}
        onCancel={() => setPendingDelete(null)}
      />
    </div>
  );
}
