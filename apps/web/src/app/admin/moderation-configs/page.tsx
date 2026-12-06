"use client";

import { useEffect, useState } from "react";
import { Plus, Trash2, Zap, Pencil, X, ChevronDown, Info } from "lucide-react";
import { PageHeader } from "@/components/page-header";
import { Select } from "@/components/ui/select";
import { ErrorBar } from "@/components/admin/ErrorBar";
import { ConfirmDialog } from "@/components/admin/ConfirmDialog";
import { useToast } from "@/components/admin/Toast";
import { Skeleton } from "@/components/admin/Skeleton";
import { EmptyState } from "@/components/admin/EmptyState";
import { Tooltip } from "@/components/admin/Tooltip";
import {
  fetchModerationConfigs,
  saveModerationConfig,
  deleteModerationConfig,
  testModerationConfig,
  type ModerationConfigItem,
} from "@/lib/admin-api";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

type Translate = ReturnType<typeof useI18n>["t"];

const inputCls =
  "rounded-xl border border-line bg-surface px-4 py-2.5 text-sm outline-none focus:border-accent w-full";
const labelCls = "block text-xs font-medium text-muted mb-1.5";

// 内容安全增强版支持的地域（文档 2638108/2505810/467829）：
// 图片审核与视频审核各地域支持的服务不同（服务名与地域强绑定），
// 下表 regions 字段标注了该服务可用的地域，前端按所选 region 过滤提示。
const REGIONS = (t: Translate) => [
  { value: "cn-shanghai", label: t("admin:moderationConfigs.region.cnShanghai") },
  { value: "cn-beijing", label: t("admin:moderationConfigs.region.cnBeijing") },
  { value: "cn-hangzhou", label: t("admin:moderationConfigs.region.cnHangzhou") },
  { value: "cn-shenzhen", label: t("admin:moderationConfigs.region.cnShenzhen") },
  { value: "cn-chengdu", label: t("admin:moderationConfigs.region.cnChengdu") },
  { value: "cn-hongkong", label: t("admin:moderationConfigs.region.cnHongkong") },
  { value: "ap-southeast-1", label: t("admin:moderationConfigs.region.apSoutheast1") },
  { value: "us-east-1", label: t("admin:moderationConfigs.region.usEast1") },
  { value: "us-west-1", label: t("admin:moderationConfigs.region.usWest1") },
  { value: "eu-central-1", label: t("admin:moderationConfigs.region.euCentral1") },
];

const CN_MAINLAND = ["cn-shanghai", "cn-beijing", "cn-hangzhou", "cn-shenzhen", "cn-chengdu"];
const OVERSEAS = ["ap-southeast-1", "us-east-1", "us-west-1", "eu-central-1"];

// 预设图片检测服务（阿里云控制台也允许创建自定义 service，可直接输入自定义名）
const IMAGE_SERVICES = (t: Translate): { value: string; label: string; desc: string; regions?: string[] }[] => [
  { value: "baselineCheck", label: t("admin:moderationConfigs.imageService.baselineCheck"), desc: t("admin:moderationConfigs.imageServiceDesc.baselineCheck"), regions: CN_MAINLAND },
  { value: "baselineCheck_pro", label: t("admin:moderationConfigs.imageService.baselineCheckPro"), desc: t("admin:moderationConfigs.imageServiceDesc.baselineCheckPro"), regions: CN_MAINLAND },
  { value: "tonalityImprove", label: t("admin:moderationConfigs.imageService.tonalityImprove"), desc: t("admin:moderationConfigs.imageServiceDesc.tonalityImprove"), regions: CN_MAINLAND },
  { value: "aigcCheck", label: t("admin:moderationConfigs.imageService.aigcCheck"), desc: t("admin:moderationConfigs.imageServiceDesc.aigcCheck"), regions: CN_MAINLAND },
  { value: "profilePhotoCheck", label: t("admin:moderationConfigs.imageService.profilePhotoCheck"), desc: t("admin:moderationConfigs.imageServiceDesc.profilePhotoCheck"), regions: CN_MAINLAND },
  { value: "postImageCheck", label: t("admin:moderationConfigs.imageService.postImageCheck"), desc: t("admin:moderationConfigs.imageServiceDesc.postImageCheck"), regions: CN_MAINLAND },
  { value: "advertisingCheck", label: t("admin:moderationConfigs.imageService.advertisingCheck"), desc: t("admin:moderationConfigs.imageServiceDesc.advertisingCheck"), regions: CN_MAINLAND },
  { value: "liveStreamCheck", label: t("admin:moderationConfigs.imageService.liveStreamCheck"), desc: t("admin:moderationConfigs.imageServiceDesc.liveStreamCheck"), regions: CN_MAINLAND },
  { value: "baselineCheck_global", label: t("admin:moderationConfigs.imageService.baselineCheckGlobal"), desc: t("admin:moderationConfigs.imageServiceDesc.baselineCheckGlobal"), regions: OVERSEAS },
  { value: "postImageCheckByVL_cb", label: t("admin:moderationConfigs.imageService.postImageCheckByVLCb"), desc: t("admin:moderationConfigs.imageServiceDesc.postImageCheckByVLCb"), regions: ["cn-hongkong"] },
  { value: "postImageCheckByVL_global", label: t("admin:moderationConfigs.imageService.postImageCheckByVLGlobal"), desc: t("admin:moderationConfigs.imageServiceDesc.postImageCheckByVLGlobal"), regions: ["cn-hongkong", "ap-southeast-1"] },
];

// 预设视频检测服务
const VIDEO_SERVICES = (t: Translate): { value: string; label: string; desc: string; regions?: string[] }[] => [
  { value: "videoDetection", label: t("admin:moderationConfigs.videoService.videoDetection"), desc: t("admin:moderationConfigs.videoServiceDesc.videoDetection"), regions: CN_MAINLAND },
  { value: "videoDetection_cb", label: t("admin:moderationConfigs.videoService.videoDetectionCb"), desc: t("admin:moderationConfigs.videoServiceDesc.videoDetectionCb"), regions: OVERSEAS },
  { value: "videoDetectionByVL", label: t("admin:moderationConfigs.videoService.videoDetectionByVL"), desc: t("admin:moderationConfigs.videoServiceDesc.videoDetectionByVL"), regions: ["cn-shanghai", "cn-beijing"] },
  { value: "videoDetectionByVL_cb", label: t("admin:moderationConfigs.videoService.videoDetectionByVLCb"), desc: t("admin:moderationConfigs.videoServiceDesc.videoDetectionByVLCb"), regions: ["ap-southeast-1"] },
  { value: "videoAigcDetector", label: t("admin:moderationConfigs.videoService.videoAigcDetector"), desc: t("admin:moderationConfigs.videoServiceDesc.videoAigcDetector"), regions: ["cn-shanghai", "cn-beijing"] },
];

const labelOf = (list: { value: string; label: string }[], v: string) =>
  list.find((x) => x.value === v)?.label ?? v;

// 当前地域下可用的服务（未标注 regions 的服务不参与地域过滤）
const availableImageServices = (t: Translate, region: string) => IMAGE_SERVICES(t).filter((s) => !s.regions || s.regions.includes(region));
const availableVideoServices = (t: Translate, region: string) => VIDEO_SERVICES(t).filter((s) => !s.regions || s.regions.includes(region));

interface FormState {
  id: string;
  provider: string;
  region: string;
  endpoint_type: string;
  endpoint: string;
  image_service: string;
  video_service: string;
  access_key_id: string;
  access_key_secret: string;
  max_frames: number;
  frame_interval: number;
  offline_mode: boolean;
  poll_interval: number;
  poll_timeout: number;
  callback_url: string;
  seed: string;
  aliyun_uid: string;
  review_image: boolean;
  review_video: boolean;
  enabled: boolean;
}

const emptyForm: FormState = {
  id: "",
  provider: "aliyun",
  region: "cn-shanghai",
  endpoint_type: "external",
  endpoint: "",
  image_service: "baselineCheck",
  video_service: "videoDetection",
  access_key_id: "",
  access_key_secret: "",
  max_frames: 10,
  frame_interval: 1,
  offline_mode: false,
  poll_interval: 30,
  poll_timeout: 600,
  callback_url: "",
  seed: "",
  aliyun_uid: "",
  review_image: true,
  review_video: true,
  enabled: true,
};

function Toggle({
  checked,
  onChange,
  disabled,
  label,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  label: string;
}) {
  return (
    <label className="flex cursor-pointer select-none items-center gap-2.5 text-sm text-muted">
      <button
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className={`relative inline-flex h-6 w-11 cursor-pointer items-center rounded-full transition-colors focus:outline-none disabled:opacity-40 ${checked ? "bg-accent" : "bg-line"}`}
      >
        <span
          className={`inline-block h-4 w-4 rounded-full bg-white shadow-sm transition-transform ${checked ? "translate-x-6" : "translate-x-1"}`}
        />
      </button>
      <span>{label}</span>
    </label>
  );
}

export default function AdminModerationConfigPage() {
  const { t } = useI18n();
  const { success, error: toastError } = useToast();
  const [configs, setConfigs] = useState<ModerationConfigItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [pendingDelete, setPendingDelete] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [testingId, setTestingId] = useState<string | null>(null);

  useEffect(() => {
    (async () => {
      setLoading(true);
      setError(null);
      try {
        setConfigs((await fetchModerationConfigs()).items);
      } catch (e) {
        setError((e as Error).message);
      } finally {
        setLoading(false);
      }
    })();
  }, []);

  async function reload() {
    setLoading(true);
    setError(null);
    try {
      setConfigs((await fetchModerationConfigs()).items);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }

  const startEdit = (c: ModerationConfigItem) => {
    setForm({
      id: c.id,
      provider: c.provider,
      region: c.region || "cn-shanghai",
      endpoint_type: c.endpoint_type || "external",
      endpoint: c.endpoint || "",
      image_service: c.image_service || "baselineCheck",
      video_service: c.video_service || "videoDetection",
      access_key_id: "",
      access_key_secret: "",
      max_frames: c.max_frames ?? 10,
      frame_interval: c.frame_interval ?? 1,
      offline_mode: c.offline_mode ?? false,
      poll_interval: c.poll_interval ?? 30,
      poll_timeout: c.poll_timeout ?? 600,
      callback_url: c.callback_url || "",
      seed: "",
      aliyun_uid: "",
      review_image: c.review_image,
      review_video: c.review_video,
      enabled: c.enabled,
    });
    setShowAdvanced(false);
  };

  const resetForm = () => setForm(emptyForm);

  const save = async () => {
    if (!form.provider.trim()) {
      toastError(t("admin:moderationConfigs.errProviderRequired"));
      return;
    }
    setBusy(true);
    try {
      await saveModerationConfig({
        id: form.id || undefined,
        provider: form.provider,
        region: form.region,
        endpoint_type: form.endpoint_type,
        endpoint: form.endpoint || undefined,
        image_service: form.image_service,
        video_service: form.video_service,
        review_image: form.review_image,
        review_video: form.review_video,
        max_frames: form.max_frames,
        frame_interval: form.frame_interval,
        offline_mode: form.offline_mode,
        poll_interval: form.poll_interval,
        poll_timeout: form.poll_timeout,
        callback_url: form.callback_url || undefined,
        seed: form.seed || undefined,
        aliyun_uid: form.aliyun_uid || undefined,
        enabled: form.enabled,
        credentials:
          form.access_key_id || form.access_key_secret
            ? { access_key_id: form.access_key_id, access_key_secret: form.access_key_secret }
            : undefined,
      });
      success(t(form.id ? "admin:moderationConfigs.doneUpdated" : "admin:moderationConfigs.doneSaved"));
      resetForm();
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const testConn = async (id: string) => {
    setTestingId(id);
    try {
      await testModerationConfig(id);
      success(t("admin:moderationConfigs.testOk"));
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setTestingId(null);
    }
  };

  const confirmDelete = async () => {
    if (!pendingDelete) return;
    setBusy(true);
    try {
      await deleteModerationConfig(pendingDelete);
      success(t("admin:moderationConfigs.doneDeleted"));
      if (form.id === pendingDelete) resetForm();
      setPendingDelete(null);
      await reload();
    } catch (e) {
      toastError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const pendingName = configs.find((c) => c.id === pendingDelete)?.provider;
  const imgServices = availableImageServices(t, form.region);
  const vidServices = availableVideoServices(t, form.region);
  const imageDesc = IMAGE_SERVICES(t).find((s) => s.value === form.image_service)?.desc;
  const videoDesc = VIDEO_SERVICES(t).find((s) => s.value === form.video_service)?.desc;
  const numField = (key: keyof FormState) => (e: React.ChangeEvent<HTMLInputElement>) =>
    setForm({ ...form, [key]: e.target.value === "" ? 0 : Number(e.target.value) });

  return (
    <div>
      <PageHeader
        title={t("admin:moderationConfigs.title")}
        description={t("admin:moderationConfigs.desc")}
        breadcrumbs={[{ label: t("admin:dash.title"), href: ROUTES.admin.dashboard }, { label: t("admin:nav.items.moderationConfigs") }]}
      />
      {error && (
        <div className="mb-4">
          <ErrorBar message={error} onRetry={reload} />
        </div>
      )}

      {/* 表单 */}
      <div className="rounded-2xl border border-line bg-surface-raised p-5">
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-sm font-semibold">{t(form.id ? "admin:moderationConfigs.editTitle" : "admin:moderationConfigs.createTitle")}</h2>
          {form.id && (
            <button onClick={resetForm} className="rounded-lg p-1 text-muted hover:text-foreground" title={t("admin:moderationConfigs.cancelEditTitle")} aria-label={t("admin:moderationConfigs.cancelEditAria")}>
              <X size={16} />
            </button>
          )}
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          <div>
            <label className={labelCls}>{t("admin:moderationConfigs.labelProvider")}</label>
            <input
              value={form.provider}
              onChange={(e) => setForm({ ...form, provider: e.target.value })}
              placeholder={t("admin:moderationConfigs.providerPlaceholder")}
              className={inputCls}
            />
          </div>

          <div>
            <label className={labelCls}>{t("admin:moderationConfigs.labelRegion")}</label>
            <Select
              value={form.region}
              onChange={(v) => setForm({ ...form, region: v })}
              searchable
              options={REGIONS(t).map((r) => ({ value: r.value, label: `${r.label}（${r.value}）` }))}
            />
            <p className="mt-1 text-[11px] text-muted">
              {t("admin:moderationConfigs.hintRegion")}
            </p>
          </div>

          <div>
            <div className="mb-1.5 flex items-center gap-1.5">
              <span className="text-xs font-medium text-muted">{t("admin:moderationConfigs.labelEndpoint")}</span>
              <Tooltip label={t("admin:moderationConfigs.hintEndpoint")}>
                <Info size={13} className="cursor-help text-muted" />
              </Tooltip>
            </div>
            <div className="flex overflow-hidden rounded-xl border border-line">
              <button
                type="button"
                onClick={() => setForm({ ...form, endpoint_type: "external" })}
                className={`flex-1 px-4 py-2.5 text-sm transition-colors ${form.endpoint_type === "external" ? "bg-accent text-white" : "bg-surface text-muted hover:bg-surface"}`}
              >
                {t("admin:moderationConfigs.endpointExternal")}
              </button>
              <button
                type="button"
                onClick={() => setForm({ ...form, endpoint_type: "vpc" })}
                className={`flex-1 px-4 py-2.5 text-sm transition-colors ${form.endpoint_type === "vpc" ? "bg-accent text-white" : "bg-surface text-muted hover:bg-surface"}`}
              >
                {t("admin:moderationConfigs.endpointVpc")}
              </button>
            </div>
          </div>

          <div>
            <label className={labelCls}>{t("admin:moderationConfigs.labelImageService")}</label>
            <input
              list="image-service-list"
              value={form.image_service}
              onChange={(e) => setForm({ ...form, image_service: e.target.value })}
              placeholder={t("admin:moderationConfigs.imageServicePlaceholder")}
              className={inputCls}
            />
            <datalist id="image-service-list">
              {imgServices.map((s) => (
                <option key={s.value} value={s.value}>
                  {s.label}
                </option>
              ))}
            </datalist>
            <p className="mt-1 text-[11px] text-muted">
              {imageDesc ??
                (imgServices.length === 0
                  ? t("admin:moderationConfigs.noImageServiceInRegion", { region: form.region })
                  : t("admin:moderationConfigs.customServiceHint"))}
            </p>
          </div>

          <div>
            <label className={labelCls}>{t("admin:moderationConfigs.labelVideoService")}</label>
            <input
              list="video-service-list"
              value={form.video_service}
              onChange={(e) => setForm({ ...form, video_service: e.target.value })}
              placeholder={t("admin:moderationConfigs.videoServicePlaceholder")}
              className={inputCls}
            />
            <datalist id="video-service-list">
              {vidServices.map((s) => (
                <option key={s.value} value={s.value}>
                  {s.label}
                </option>
              ))}
            </datalist>
            <p className="mt-1 text-[11px] text-muted">
              {videoDesc ??
                (vidServices.length === 0
                  ? t("admin:moderationConfigs.noVideoServiceInRegion", { region: form.region })
                  : t("admin:moderationConfigs.customServiceHint"))}
            </p>
          </div>

          <div>
            <label className={labelCls}>AccessKey ID</label>
            <input
              type="password"
              value={form.access_key_id}
              onChange={(e) => setForm({ ...form, access_key_id: e.target.value })}
              placeholder={form.id ? t("admin:moderationConfigs.keepPlaceholder") : "AccessKey ID"}
              className={inputCls}
            />
          </div>

          <div>
            <label className={labelCls}>AccessKey Secret</label>
            <input
              type="password"
              value={form.access_key_secret}
              onChange={(e) => setForm({ ...form, access_key_secret: e.target.value })}
              placeholder={form.id ? t("admin:moderationConfigs.keepPlaceholder") : "AccessKey Secret"}
              className={inputCls}
            />
          </div>
        </div>

        {/* 高级设置 */}
        <div className="mt-4">
          <button
            type="button"
            onClick={() => setShowAdvanced((v) => !v)}
            className="flex items-center gap-1.5 text-xs font-medium text-muted transition-colors hover:text-foreground"
          >
            <ChevronDown size={14} className={`transition-transform ${showAdvanced ? "" : "-rotate-90"}`} />
            {t("admin:moderationConfigs.advancedTitle")}
          </button>
          {showAdvanced && (
            <div className="mt-3 grid gap-4 sm:grid-cols-2">
              <div>
                <label className={labelCls}>{t("admin:moderationConfigs.labelMaxFrames")}</label>
                <input type="number" min={1} value={form.max_frames} onChange={numField("max_frames")} className={inputCls} />
              </div>
              <div>
                <label className={labelCls}>{t("admin:moderationConfigs.labelFrameInterval")}</label>
                <input type="number" min={1} value={form.frame_interval} onChange={numField("frame_interval")} className={inputCls} />
              </div>
              <div>
                <label className={labelCls}>{t("admin:moderationConfigs.labelPollInterval")}</label>
                <input type="number" min={1} value={form.poll_interval} onChange={numField("poll_interval")} className={inputCls} />
              </div>
              <div>
                <label className={labelCls}>{t("admin:moderationConfigs.labelPollTimeout")}</label>
                <input type="number" min={1} value={form.poll_timeout} onChange={numField("poll_timeout")} className={inputCls} />
              </div>
              <div>
                <div className="mb-1.5 flex items-center gap-1.5">
                  <span className="text-xs font-medium text-muted">{t("admin:moderationConfigs.labelCallbackUrl")}</span>
                  <Tooltip label={t("admin:moderationConfigs.hintCallbackUrl")}>
                    <Info size={13} className="cursor-help text-muted" />
                  </Tooltip>
                </div>
                <input
                  value={form.callback_url}
                  onChange={(e) => setForm({ ...form, callback_url: e.target.value })}
                  placeholder="https://example.com/callback"
                  className={inputCls}
                />
                <p className="mt-1 text-[11px] text-muted">{t("admin:moderationConfigs.hintCallbackMode")}</p>
              </div>
              <div>
                <label className={labelCls}>{t("admin:moderationConfigs.labelSeed")}</label>
                <input
                  value={form.seed}
                  onChange={(e) => setForm({ ...form, seed: e.target.value })}
                  placeholder={t("admin:moderationConfigs.seedPlaceholder")}
                  className={inputCls}
                />
                <p className="mt-1 text-[11px] text-muted">{t("admin:moderationConfigs.hintSeed")}</p>
              </div>
              <div>
                <label className={labelCls}>{t("admin:moderationConfigs.labelAliyunUid")}</label>
                <input
                  value={form.aliyun_uid}
                  onChange={(e) => setForm({ ...form, aliyun_uid: e.target.value })}
                  placeholder={t("admin:moderationConfigs.aliyunUidPlaceholder")}
                  className={inputCls}
                />
                <p className="mt-1 text-[11px] text-muted">{t("admin:moderationConfigs.hintAliyunUid")}</p>
              </div>
              <div className="sm:col-span-2">
                <Toggle
                  checked={form.offline_mode}
                  onChange={(v) => setForm({ ...form, offline_mode: v })}
                  disabled={busy}
                  label={t("admin:moderationConfigs.labelOfflineMode")}
                />
              </div>
            </div>
          )}
        </div>

        {/* 开关 */}
        <div className="mt-4 flex flex-wrap items-center gap-6">
          <Toggle checked={form.review_image} onChange={(v) => setForm({ ...form, review_image: v })} disabled={busy} label={t("admin:moderationConfigs.labelReviewImage")} />
          <Toggle checked={form.review_video} onChange={(v) => setForm({ ...form, review_video: v })} disabled={busy} label={t("admin:moderationConfigs.labelReviewVideo")} />
          <Toggle checked={form.enabled} onChange={(v) => setForm({ ...form, enabled: v })} disabled={busy} label={t("admin:moderationConfigs.labelEnabled")} />
        </div>

        {/* 操作按钮 */}
        <div className="mt-4 flex items-center gap-2">
          <button
            onClick={save}
            disabled={busy || !form.provider.trim()}
            className="inline-flex items-center gap-2 rounded-full bg-accent px-5 py-2.5 text-sm font-semibold text-white transition hover:brightness-105 disabled:opacity-50"
          >
            <Plus size={16} /> {t(form.id ? "admin:moderationConfigs.btnUpdate" : "common.save")}
          </button>
          {form.id && (
            <button
              onClick={resetForm}
              disabled={busy}
              className="rounded-full border border-line px-5 py-2.5 text-sm font-medium text-muted transition hover:text-foreground disabled:opacity-50"
            >
              {t("common.cancel")}
            </button>
          )}
        </div>
      </div>

      {/* 配置列表 */}
      <div className="mt-6 space-y-3">
        {loading ? (
          Array.from({ length: 3 }).map((_, i) => <Skeleton key={i} className="h-20 w-full rounded-2xl" />)
        ) : configs.length === 0 ? (
          <EmptyState title={t("admin:moderationConfigs.emptyTitle")} description={t("admin:moderationConfigs.emptyDesc")} />
        ) : (
          configs.map((c) => (
            <div
              key={c.id}
              className={`flex items-center justify-between rounded-2xl border p-4 transition ${form.id === c.id ? "border-accent bg-accent-soft/30" : "border-line bg-surface-raised hover:bg-surface"}`}
            >
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-semibold">{c.provider}</span>
                  <span className="rounded-full bg-line px-2 py-0.5 text-[11px] text-muted">
                    {labelOf(REGIONS(t), c.region)}
                  </span>
                  <span
                    className={`rounded-full px-2 py-0.5 text-[11px] ${c.endpoint_type === "vpc" ? "bg-accent-soft text-accent" : "bg-surface text-muted"}`}
                  >
                    {c.endpoint_type === "vpc" ? t("admin:moderationConfigs.badgeVpc") : t("admin:moderationConfigs.badgeExternal")}
                  </span>
                  <span
                    className={`rounded-full px-2 py-0.5 text-[11px] ${c.enabled ? "bg-success/10 text-success" : "bg-surface text-muted"}`}
                  >
                    {c.enabled ? t("admin:moderationConfigs.statusEnabled") : t("admin:moderationConfigs.statusDisabled")}
                  </span>
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted">
                  <span>{t("admin:moderationConfigs.imageServiceLine", { service: labelOf(IMAGE_SERVICES(t), c.image_service) })}</span>
                  <span>{t("admin:moderationConfigs.videoServiceLine", { service: labelOf(VIDEO_SERVICES(t), c.video_service) })}</span>
                  <span>{t("admin:moderationConfigs.reviewImageLine", { state: c.review_image ? t("admin:moderationConfigs.statusOn") : t("admin:moderationConfigs.statusOff") })}</span>
                  <span>{t("admin:moderationConfigs.reviewVideoLine", { state: c.review_video ? t("admin:moderationConfigs.statusOn") : t("admin:moderationConfigs.statusOff") })}</span>
                </div>
              </div>
              <div className="flex shrink-0 gap-1.5">
                <Tooltip label={t("admin:moderationConfigs.btnTest")}>
                  <button
                    onClick={() => testConn(c.id)}
                    disabled={testingId === c.id}
                    className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent-soft hover:text-accent disabled:opacity-50"
                  >
                    <Zap size={15} className={testingId === c.id ? "animate-pulse" : ""} />
                  </button>
                </Tooltip>
                <Tooltip label={t("admin:moderationConfigs.btnEdit")}>
                  <button
                    onClick={() => startEdit(c)}
                    className="rounded-lg p-1.5 text-muted transition-colors hover:bg-accent-soft hover:text-accent"
                  >
                    <Pencil size={15} />
                  </button>
                </Tooltip>
                <Tooltip label={t("common.delete")}>
                  <button
                    onClick={() => setPendingDelete(c.id)}
                    className="rounded-lg p-1.5 text-muted transition-colors hover:bg-error/10 hover:text-error"
                  >
                    <Trash2 size={15} />
                  </button>
                </Tooltip>
              </div>
            </div>
          ))
        )}
      </div>

      <ConfirmDialog
        open={pendingDelete !== null}
        title={t("admin:moderationConfigs.deleteTitle")}
        description={pendingName ? t("admin:moderationConfigs.deleteDesc", { name: pendingName }) : null}
        danger
        busy={busy}
        onConfirm={confirmDelete}
        onCancel={() => setPendingDelete(null)}
      />
    </div>
  );
}
