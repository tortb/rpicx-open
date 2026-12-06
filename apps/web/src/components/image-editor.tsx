"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import {
  ArrowUpRight, Braces, Crop, FlipHorizontal, FlipVertical,
  LoaderCircle, MousePointer2, Pencil, Redo2, RotateCcw,
  Save, Square, Type, Undo2, X,
} from "lucide-react";
import { fetchAssetDetail, type Asset } from "@/lib/api";
import { API_BASE, getAccessToken } from "@/lib/auth";
import { useMediaUrl } from "@/lib/media";
import { ROUTES } from "@/lib/routes";
import { useI18n } from "@/lib/i18n/provider";

// Dynamic import for fabric (client only)
import { Canvas as FabricCanvas, PencilBrush, Rect, Textbox, Line, FabricImage } from "fabric";

type Tool = "select" | "draw" | "mosaic" | "text" | "rect" | "arrow" | "crop";

export default function ImageEditor() {
  const { t } = useI18n();
  const router = useRouter();
  const searchParams = useSearchParams();
  const assetId = searchParams.get("assetId");

  const canvasRef = useRef<HTMLCanvasElement>(null);
  const fcRef = useRef<FabricCanvas | null>(null);
  const historyRef = useRef<string[]>([]);
  const historyIdxRef = useRef(-1);
  const toolRef = useRef<Tool>("select");
  const applyToolRef = useRef<(canvas: FabricCanvas, tool: Tool) => void>(() => {});

  const [asset, setAsset] = useState<Asset | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [saveMsg, setSaveMsg] = useState("");
  const [saveOk, setSaveOk] = useState(false);
  const [tool, setTool] = useState<Tool>("select");
  const [color, setColor] = useState("#FF0000");
  const [brushSize, setBrushSize] = useState(3);
  // 原图按资产存储节点解析（CDN 优先，回退后端 /media/ 代理）
  const mediaSrc = useMediaUrl(asset?.object_key, asset?.storage_config_id, asset?.moderation_status);

  // ---- history ----
  const saveHistory = useCallback((canvas: FabricCanvas) => {
    const json = JSON.stringify(canvas.toJSON());
    const h = historyRef.current;
    h.splice(historyIdxRef.current + 1);
    h.push(json);
    historyIdxRef.current = h.length - 1;
  }, []);

  const applyMosaic = useCallback((c: FabricCanvas, rect: Rect) => {
    const w = Math.abs(rect.width || 0), h = Math.abs(rect.height || 0);
    const l = (rect.left || 0) + (rect.width! < 0 ? rect.width! : 0);
    const t = (rect.top || 0) + (rect.height! < 0 ? rect.height! : 0);
    if (w < 5 || h < 5) return;
    c.remove(rect);
    const dataUrl = c.toDataURL({ multiplier: 1, format: "png", left: l, top: t, width: w, height: h });
    const sc = document.createElement("canvas");
    sc.width = Math.max(4, Math.floor(w / 20));
    sc.height = Math.max(4, Math.floor(h / 20));
    const sctx = sc.getContext("2d");
    if (!sctx) return;
    const img = new window.Image();
    img.onload = () => {
      sctx.drawImage(img, 0, 0, sc.width, sc.height);
      const bc = document.createElement("canvas");
      bc.width = Math.ceil(w);
      bc.height = Math.ceil(h);
      const bctx = bc.getContext("2d");
      if (!bctx) return;
      bctx.imageSmoothingEnabled = false;
      bctx.drawImage(sc, 0, 0, bc.width, bc.height);
      FabricImage.fromURL(bc.toDataURL("image/png"), { crossOrigin: "anonymous" }).then((mi) => {
        mi.set({ left: l, top: t, width: bc.width, height: bc.height });
        c.add(mi);
        c.renderAll();
        saveHistory(c);
      });
    };
    img.src = dataUrl;
  }, [saveHistory]);

  const undo = useCallback(() => {
    const c = fcRef.current;
    if (!c || historyIdxRef.current <= 0) return;
    historyIdxRef.current--;
    c.loadFromJSON(JSON.parse(historyRef.current[historyIdxRef.current])).then(() => {
      c.renderAll();
      applyToolRef.current(c, toolRef.current);
    });
  }, []);

  const redo = useCallback(() => {
    const c = fcRef.current;
    const nextIdx = historyIdxRef.current + 1;
    if (!c || nextIdx >= historyRef.current.length) return;
    c.loadFromJSON(JSON.parse(historyRef.current[nextIdx])).then(() => {
      historyIdxRef.current = nextIdx;
      c.renderAll();
      applyToolRef.current(c, toolRef.current);
    });
  }, []);


  const doCrop = useCallback((c: FabricCanvas, cropRect: Rect) => {
    const d = cropRect;
    const dataUrl = c.toDataURL({ multiplier: 1, format: "png", left: d.left, top: d.top, width: Math.abs(d.width || 0), height: Math.abs(d.height || 0) });
    FabricImage.fromURL(dataUrl, { crossOrigin: "anonymous" }).then((ni) => {
      const s = Math.min(700 / (ni.width || 700), 500 / (ni.height || 500), 1);
      ni.set({ scaleX: s, scaleY: s, left: 400 - (ni.width || 0) * s / 2, top: 300 - (ni.height || 0) * s / 2 });
      c.clear(); c.add(ni); c.renderAll();
      saveHistory(c);
    });
  }, [saveHistory]);

  // ---- apply tool mode ----
  const applyTool = useCallback((c: FabricCanvas, activeTool: Tool) => {
    c.isDrawingMode = false;
    c.selection = true;
    c.off("mouse:down"); c.off("mouse:move"); c.off("mouse:up");

    if (activeTool === "draw") {
      c.isDrawingMode = true;
      c.freeDrawingBrush = new PencilBrush(c);
      c.freeDrawingBrush.color = color;
      c.freeDrawingBrush.width = brushSize;
      c.on("mouse:up", () => saveHistory(c));
    } else if (activeTool === "mosaic") {
      let rect: Rect | null = null; let sx = 0, sy = 0;
      c.selection = false;
      c.on("mouse:down", (o) => { const p = c.getScenePoint(o.e); sx = p.x; sy = p.y; rect = new Rect({ left: sx, top: sy, width: 0, height: 0, fill: "rgba(0,0,0,0.3)", stroke: "#fff", strokeWidth: 1, strokeDashArray: [4, 4] }); c.add(rect); });
      c.on("mouse:move", (o) => { if (!rect) return; const p = c.getScenePoint(o.e); rect.set({ width: p.x - sx, height: p.y - sy }); c.renderAll(); });
      c.on("mouse:up", () => { if (rect) { applyMosaic(c, rect); c.remove(rect); saveHistory(c); rect = null; } });
    } else if (activeTool === "text") {
      c.selection = false;
      c.on("mouse:down", (o) => { const p = c.getScenePoint(o.e); const tb = new Textbox(t("common:editor.newText"), { left: p.x, top: p.y, fontSize: 20, fill: color, fontFamily: "sans-serif" }); c.add(tb); c.setActiveObject(tb); c.renderAll(); saveHistory(c); });
    } else if (activeTool === "rect" || activeTool === "arrow" || activeTool === "crop") {
      let s: Rect | Line | null = null; let sx = 0, sy = 0;
      c.selection = false;
      c.on("mouse:down", (o) => { const p = c.getScenePoint(o.e); sx = p.x; sy = p.y; s = activeTool === "arrow" ? new Line([sx, sy, sx, sy], { stroke: color, strokeWidth: 3 }) : new Rect({ left: sx, top: sy, width: 0, height: 0, fill: activeTool === "crop" ? "rgba(0,0,0,0.3)" : "transparent", stroke: activeTool === "crop" ? "#fff" : color, strokeWidth: activeTool === "crop" ? 2 : 3, strokeDashArray: activeTool === "crop" ? [6, 3] : undefined }); c.add(s); });
      c.on("mouse:move", (o) => { if (!s) return; const p = c.getScenePoint(o.e); if (activeTool === "arrow") { (s as Line).set({ x2: p.x, y2: p.y }); } else { (s as Rect).set({ width: p.x - sx, height: p.y - sy }); } c.renderAll(); });
      c.on("mouse:up", () => { if (!s) return; if (activeTool === "crop") { doCrop(c, s as Rect); c.remove(s); } else { c.setActiveObject(s); } saveHistory(c); s = null; });
    }
  }, [t, color, brushSize, doCrop, saveHistory, applyMosaic]);

  useEffect(() => {
    applyToolRef.current = applyTool;
  }, [applyTool]);

  // ---- load image ----
  useEffect(() => {
    if (!assetId) return;
    let active = true;
    fetchAssetDetail(assetId).then((detail) => { if (active) { setAsset(detail.asset); setLoading(false); } }).catch(() => { if (active) { setError(t("common:editor.loadFailed")); setLoading(false); } });
    return () => { active = false; };
    // t 只是用来渲染错误文案，不必因语言变化重取资产
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [assetId]);

  // ---- init canvas ----
  useEffect(() => {
    if (!asset || !mediaSrc || !canvasRef.current) return;
    const c = new FabricCanvas(canvasRef.current, { backgroundColor: "#1a1a1a", width: 800, height: 600 });
    fcRef.current = c;
    FabricImage.fromURL(mediaSrc, { crossOrigin: "anonymous" }).then((fi) => {
      if (!fcRef.current) return;
      const sc = Math.min(700 / (fi.width || 700), 500 / (fi.height || 500), 1);
      fi.set({ scaleX: sc, scaleY: sc, left: 400 - (fi.width || 0) * sc / 2, top: 300 - (fi.height || 0) * sc / 2 });
      c.add(fi); c.renderAll();
      saveHistory(c);
    });
    window.addEventListener("keydown", handleKey);
    return () => { window.removeEventListener("keydown", handleKey); c.dispose(); };

    function handleKey(e: KeyboardEvent) {
      if (e.ctrlKey && e.key === "z") { e.preventDefault(); undo(); }
      if (e.ctrlKey && e.key === "y") { e.preventDefault(); redo(); }
      if ((e.key === "Delete" || e.key === "Backspace") && document.activeElement?.tagName !== "INPUT") {
        const a = c.getActiveObject();
        if (a) { c.remove(a); c.renderAll(); saveHistory(c); }
      }
    }
  }, [asset, mediaSrc, saveHistory, undo, redo]);

  // ---- tool apply on change ----
  useEffect(() => {
    toolRef.current = tool;
    if (fcRef.current) applyTool(fcRef.current, tool);
  }, [tool, color, brushSize, applyTool]);

  // ---- flip / rotate ----
  function flipObj(prop: "flipX" | "flipY") {
    const c = fcRef.current; if (!c) return;
    const o = c.getActiveObject(); if (!o) return;
    o.set(prop, !o[prop]); c.renderAll(); saveHistory(c);
  }
  function rotateObj() {
    const c = fcRef.current; if (!c) return;
    const o = c.getActiveObject(); if (!o) return;
    o.rotate((o.angle || 0) + 90); c.renderAll(); saveHistory(c);
  }

  // ---- save ----
  async function handleSave(asCopy: boolean) {
    const c = fcRef.current; if (!c || !asset) return;
    setSaving(true); setSaveMsg(""); setSaveOk(false);
    try {
      const dataUrl = c.toDataURL({ multiplier: 1, format: "png" });
      const resp = await fetch(dataUrl);
      const blob = await resp.blob();
      const file = new File([blob], asCopy ? `edited-${asset.original_name}` : asset.original_name, { type: "image/png" });
      const form = new FormData(); form.append("file", file);
      const token = getAccessToken();
      const ur = await fetch(`${API_BASE}/upload`, { method: "POST", headers: { Authorization: `Bearer ${token}` }, body: form });
      if (!ur.ok) throw new Error(t("common:editor.uploadFailed"));
      setSaveMsg(t("common:editor.savedBack")); setSaveOk(true);
      setTimeout(() => router.push(ROUTES.library), 800);
    } catch (e) { setSaveMsg(e instanceof Error ? e.message : t("common:editor.saveFailed")); setSaveOk(false); }
    finally { setSaving(false); }
  }

  const tools: { key: Tool; icon: React.ReactNode; label: string }[] = [
    { key: "select", icon: <MousePointer2 size={15} />, label: t("common:editor.toolSelect") },
    { key: "crop", icon: <Crop size={15} />, label: t("common:editor.toolCrop") },
    { key: "draw", icon: <Pencil size={15} />, label: t("common:editor.toolDraw") },
    { key: "mosaic", icon: <Braces size={15} />, label: t("common:editor.toolMosaic") },
    { key: "text", icon: <Type size={15} />, label: t("common:editor.toolText") },
    { key: "rect", icon: <Square size={15} />, label: t("common:editor.toolRect") },
    { key: "arrow", icon: <ArrowUpRight size={15} />, label: t("common:editor.toolArrow") },
  ];

  if (!assetId) return <div className="flex h-screen flex-col items-center justify-center gap-3 bg-[#1a1a1a]"><p className="text-red-400">{t("common:editor.missingAssetId")}</p><button onClick={() => router.back()} className="text-sm text-blue-400">{t("common:editor.back")}</button></div>;
  if (loading) return <div className="flex h-screen items-center justify-center bg-[#1a1a1a]"><LoaderCircle className="animate-spin text-white/40" size={32} /></div>;
  if (error && !asset) return <div className="flex h-screen flex-col items-center justify-center gap-3 bg-[#1a1a1a]"><p className="text-red-400">{error}</p><button onClick={() => router.back()} className="text-sm text-blue-400">{t("common:editor.back")}</button></div>;

  return (
    <div className="flex h-screen flex-col bg-[#1a1a1a]">
      {/* 顶栏：撤销/重做/翻转/旋转；移动端把「保存为副本」移到底部拇指区 */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 px-3 py-2 sm:px-4">
        <div className="flex items-center gap-2">
          <button onClick={() => router.back()} aria-label={t("common:editor.exit")} className="flex h-11 w-11 items-center justify-center rounded-lg text-white/60 hover:bg-white/10 hover:text-white sm:h-8 sm:w-8"><X size={18} /></button>
          <span className="text-sm font-medium text-white/80">{t("common:editor.title")}</span>
          {asset && <span className="hidden text-xs text-white/40 sm:inline">{asset.original_name}</span>}
        </div>
        <div className="flex flex-wrap items-center gap-1 sm:gap-1.5">
          <button onClick={undo} className="flex h-11 w-11 items-center justify-center rounded-lg text-white/60 hover:bg-white/10 hover:text-white sm:h-8 sm:w-8" title={t("common:editor.undoHint")} aria-label={t("common:editor.undo")}><Undo2 size={15} /></button>
          <button onClick={redo} className="flex h-11 w-11 items-center justify-center rounded-lg text-white/60 hover:bg-white/10 hover:text-white sm:h-8 sm:w-8" title={t("common:editor.redoHint")} aria-label={t("common:editor.redo")}><Redo2 size={15} /></button>
          <span className="mx-1 hidden h-5 w-px bg-white/10 sm:block" />
          <button onClick={() => flipObj("flipX")} className="flex h-11 w-11 items-center justify-center rounded-lg text-white/60 hover:bg-white/10 hover:text-white sm:h-8 sm:w-8" title={t("common:editor.flipX")} aria-label={t("common:editor.flipX")}><FlipHorizontal size={15} /></button>
          <button onClick={() => flipObj("flipY")} className="flex h-11 w-11 items-center justify-center rounded-lg text-white/60 hover:bg-white/10 hover:text-white sm:h-8 sm:w-8" title={t("common:editor.flipY")} aria-label={t("common:editor.flipY")}><FlipVertical size={15} /></button>
          <button onClick={rotateObj} className="flex h-11 w-11 items-center justify-center rounded-lg text-white/60 hover:bg-white/10 hover:text-white sm:h-8 sm:w-8" title={t("common:editor.rotate")} aria-label={t("common:editor.rotate")}><RotateCcw size={15} /></button>
          <button onClick={() => handleSave(true)} disabled={saving} className="ml-1 hidden items-center gap-1.5 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-500 disabled:opacity-50 sm:flex">
            <Save size={14} /> {saving ? t("common:editor.saving") : t("common:editor.saveCopy")}
          </button>
        </div>
      </div>

      {/* 工具条：移动端可横向滚动、工具名常显、触控目标 ≥44px */}
      <div className="flex items-center gap-1 overflow-x-auto border-b border-white/10 px-3 py-1.5 sm:flex-wrap sm:px-4">
        {tools.map((toolItem) => (
          <button key={toolItem.key} onClick={() => setTool(toolItem.key)}
            aria-pressed={tool === toolItem.key}
            className={`flex min-h-11 shrink-0 items-center gap-1 rounded-lg px-2.5 text-xs font-medium transition sm:min-h-0 sm:py-1.5 ${
              tool === toolItem.key ? "bg-blue-600 text-white" : "text-white/60 hover:bg-white/10 hover:text-white"
            }`}>
            {toolItem.icon} <span>{toolItem.label}</span>
          </button>
        ))}
        {(tool === "draw" || tool === "text" || tool === "rect" || tool === "arrow") && (
          <span className="mx-1 h-4 w-px shrink-0 bg-white/15" />
        )}
        {tool === "draw" && <><input type="color" value={color} onChange={(e) => setColor(e.target.value)} className="h-8 w-8 shrink-0 cursor-pointer rounded border-0 bg-transparent sm:h-6 sm:w-6" aria-label={t("common:editor.color")} /><input type="range" min={1} max={20} value={brushSize} onChange={(e) => setBrushSize(+e.target.value)} className="w-20 shrink-0 accent-blue-500 sm:w-16" aria-label={t("common:editor.brushSize")} /><span className="shrink-0 text-[11px] text-white/30">{brushSize}px</span></>}
        {(tool === "text" || tool === "rect" || tool === "arrow") && <input type="color" value={color} onChange={(e) => setColor(e.target.value)} className="h-8 w-8 shrink-0 cursor-pointer rounded border-0 bg-transparent sm:h-6 sm:w-6" aria-label={t("common:editor.color")} />}
      </div>

      {/* 画布：touch-action 交给 fabric 处理手势，避免浏览器抢滚动 */}
      <div className="flex flex-1 items-center justify-center overflow-hidden p-3 sm:p-4">
        <canvas ref={canvasRef} className="max-h-full max-w-full touch-none rounded-lg shadow-2xl" />
      </div>

      {/* 底部：移动端拇指区操作栏；键盘提示只在桌面显示 */}
      <div className="border-t border-white/10 px-3 py-2 pb-safe sm:px-4">
        <div className="flex items-center gap-2 sm:hidden">
          <button onClick={() => router.back()} className="min-h-11 rounded-xl border border-white/15 px-4 text-sm text-white/70">{t("common:editor.exit")}</button>
          <button onClick={() => handleSave(true)} disabled={saving} className="flex min-h-11 flex-1 items-center justify-center gap-1.5 rounded-xl bg-blue-600 px-4 text-sm font-medium text-white disabled:opacity-50">
            <Save size={15} /> {saving ? t("common:editor.saving") : t("common:editor.saveCopy")}
          </button>
        </div>
        <div className="mt-1 flex items-center justify-between gap-2 sm:mt-0">
          <span className="hidden text-[11px] text-white/25 sm:block">{t("common:editor.shortcuts")}</span>
          <span className="text-[11px] text-white/35 sm:hidden">{t("common:editor.touchHint")}</span>
          {saveMsg && <span className={`text-[11px] ${saveOk ? "text-green-400" : "text-red-400"}`}>{saveMsg}</span>}
        </div>
      </div>
    </div>
  );
}
