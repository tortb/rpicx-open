"use client";

import { useState } from "react";
import { Copy, Download, Pencil, Share2, Trash2 } from "lucide-react";
import { useI18n } from "@/lib/i18n/provider";
import { MultiSelect, Select, type SelectOption } from "@/components/ui/select";
import { DataTable, type Column } from "@/components/admin/DataTable";
import { Button as DSButton, Badge as DSBadge } from "@/components/ui/primitives";
import { ContextMenu, Menu } from "@/components/ui/menu";
import { BottomSheet, ConfirmDialog, Dialog, Popover } from "@/components/ui/overlay";
import { ToastProvider, useToast } from "@/components/ui/toast";
import {
  Badge,
  Button,
  Checkbox,
  EmptyState,
  ErrorState,
  Field,
  IconButton,
  Pagination,
  ProgressBar,
  ProgressRing,
  SegmentedControl,
  Skeleton,
  Switch,
  Tabs,
  Tag,
  TextInput,
  Textarea,
} from "@/components/ui/primitives";

const FRUIT: SelectOption[] = [  { value: "apple", label: "Apple", group: "Fruit" },
  { value: "banana", label: "Banana", group: "Fruit" },
  { value: "cherry", label: "Cherry", group: "Fruit", disabled: true },
  { value: "carrot", label: "Carrot", group: "Vegetable" },
  { value: "broccoli", label: "Broccoli", group: "Vegetable" },
];

type DemoRow = { id: string; name: string; size: string; status: "approved" | "pending" | "blocked" };

const DEMO_ROWS: DemoRow[] = [
  { id: "row-a1", name: "sunset.jpg", size: "2.4 MB", status: "approved" },
  { id: "row-a2", name: "clip.mp4", size: "18.1 MB", status: "pending" },
  { id: "row-a3", name: "notes.pdf", size: "120 KB", status: "blocked" },
];

const DS_COLUMNS: Column<DemoRow>[] = [
  { key: "name", header: "Name", sortable: true },
  { key: "size", header: "Size", sortable: true, hideOnMobile: true },
  {
    key: "status",
    header: "Status",
    render: (r) => (
      <DSBadge tone={r.status === "approved" ? "success" : r.status === "blocked" ? "error" : "warning"}>
        {r.status}
      </DSBadge>
    ),
  },
];

function Section({ title, children, id }: { title: string; children: React.ReactNode; id: string }) {
  return (
    <section id={id} className="space-y-4">
      <h2 className="text-[17px] font-semibold tracking-tight text-foreground-strong">{title}</h2>
      <div className="card-surface p-5">{children}</div>
    </section>
  );
}

function Showcase() {
  const { t } = useI18n();
  const toast = useToast();
  const [single, setSingle] = useState("");
  const [multi, setMulti] = useState<string[]>(["apple"]);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [sheetOpen, setSheetOpen] = useState(false);
  const [sw, setSw] = useState(true);
  const [cb, setCb] = useState(false);
  const [tab, setTab] = useState("all");
  const [seg, setSeg] = useState("grid");
  const [page, setPage] = useState(2);
  const [email, setEmail] = useState("");
  const [emailErr, setEmailErr] = useState("");

  const menuItems = [
    { key: "copy", label: t("common.copy"), icon: <Copy size={15} /> },
    { key: "download", label: "Download", icon: <Download size={15} /> },
    { key: "share", label: "Share", icon: <Share2 size={15} />, separatorBefore: true },
    { key: "delete", label: t("common.delete"), icon: <Trash2 size={15} />, danger: true, separatorBefore: true },
  ];

  return (
    <main className="mx-auto max-w-4xl space-y-8 px-4 py-8 sm:px-6 lg:px-8" data-testid="ds-page">
      <header className="space-y-2">
        <h1 className="text-[28px] font-semibold tracking-tight text-foreground-strong">Design System</h1>
        <p className="text-safe text-[14px] text-muted">
          {t("common:designSystem.desc")}
        </p>
      </header>

      <Section id="buttons" title="Buttons / Badges / Tags">
        <div className="flex flex-wrap items-center gap-3">
          <Button>Primary</Button>
          <Button variant="secondary">Secondary</Button>
          <Button variant="ghost">Ghost</Button>
          <Button variant="danger">Danger</Button>
          <Button variant="link">Link</Button>
          <Button loading>Loading</Button>
          <IconButton label="edit"><Pencil size={18} /></IconButton>
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-2">
          <Badge tone="neutral">Neutral</Badge>
          <Badge tone="accent">Accent</Badge>
          <Badge tone="success">Success</Badge>
          <Badge tone="warning">Warning</Badge>
          <Badge tone="error">Error</Badge>
          <Badge tone="info">Info</Badge>
          <Tag onRemove={() => {}} removeLabel={t("common.clear")}>filter: png</Tag>
        </div>
      </Section>

      <Section id="select" title="Select / MultiSelect">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Single (search + group + disabled)">
            <Select
              value={single}
              onChange={setSingle}
              options={FRUIT}
              searchable
              clearable
              data-testid="ds-select-single"
            />
          </Field>
          <Field label="Multi">
            <MultiSelect
              value={multi}
              onChange={setMulti}
              options={FRUIT}
              searchable
              data-testid="ds-select-multi"
            />
          </Field>
        </div>
      </Section>

      <Section id="menu" title="Menu / ContextMenu">
        <div className="flex flex-wrap items-center gap-3">
          <Menu
            trigger={<Button variant="secondary">Open menu</Button>}
            items={menuItems}
            ariaLabel={t("common.moreActions")}
          />
          <p className="text-safe text-[13px] text-muted">{t("common:designSystem.contextMenuHint")}</p>
        </div>
        <ContextMenu items={menuItems} className="mt-3 rounded-xl border border-dashed border-line px-6 py-8 text-center text-[13px] text-muted">
          Right-click / long-press this area
        </ContextMenu>
      </Section>

      <Section id="overlay" title="Dialog / Sheet / Popover / Toast">
        <div className="flex flex-wrap items-center gap-3">
          <Button variant="secondary" onClick={() => setDialogOpen(true)}>Dialog</Button>
          <Button variant="secondary" onClick={() => setConfirmOpen(true)}>Confirm</Button>
          <Button variant="secondary" onClick={() => setSheetOpen(true)}>Bottom sheet</Button>
          <Popover trigger={<Button variant="secondary">Popover</Button>}>
            <p className="text-safe w-56 text-[13px] text-muted">{t("common:designSystem.popoverBody")}</p>
          </Popover>
          <Button onClick={() => toast.success("Saved")}>Toast success</Button>
          <Button variant="danger" onClick={() => toast.error("Failed")}>Toast error</Button>
          <Button variant="secondary" onClick={() => toast.withUndo("Deleted", () => toast.info("Restored"))}>
            Toast + Undo
          </Button>
        </div>
      </Section>

      <Section id="form" title="Form controls">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Email" error={emailErr} htmlFor="ds-email">
            <TextInput
              id="ds-email"
              value={email}
              invalid={!!emailErr}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="you@example.com"
            />
          </Field>
          <Field label="Note" hint="Optional">
            <Textarea rows={3} placeholder="…" />
          </Field>
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-6">
          <Switch checked={sw} onChange={setSw} label="Switch" />
          <Checkbox checked={cb} onChange={setCb} label={<span className="text-sm text-foreground">Checkbox</span>} />
          <Button size="sm" variant="secondary" onClick={() => setEmailErr(email ? "" : "Required")}>
            Validate
          </Button>
        </div>
      </Section>

      <Section id="nav" title="Tabs / Segmented / Pagination">
        <Tabs
          items={[
            { value: "all", label: "All", count: 12 },
            { value: "image", label: "Images", count: 8 },
            { value: "video", label: "Videos", count: 4 },
          ]}
          value={tab}
          onChange={setTab}
        />
        <div className="mt-4">
          <SegmentedControl
            ariaLabel="view"
            items={[
              { value: "grid", label: "Grid" },
              { value: "list", label: "List" },
            ]}
            value={seg}
            onChange={setSeg}
          />
        </div>
        <Pagination className="mt-6" page={page} pageSize={10} total={47} onChange={setPage} />
      </Section>

      <Section id="states" title="States">
        <div className="grid gap-6 lg:grid-cols-2">
          <div className="space-y-3">
            <Skeleton className="h-4 w-2/3" />
            <Skeleton className="h-4 w-1/2" />
            <Skeleton className="h-24 w-full" />
          </div>
          <div className="space-y-6">
            <ProgressBar value={64} />
            <div className="flex items-center gap-6">
              <ProgressRing value={72} label="72%" sublabel="used" />
              <ProgressRing value={38} size={72} stroke={7} />
            </div>
          </div>
        </div>
        <div className="mt-6 grid gap-4 sm:grid-cols-2">
          <EmptyState title="No files" description="Upload your first file to get started." />
          <ErrorState description="Network error, please retry." onRetry={() => toast.info("Retried")} />
        </div>
      </Section>

      <Section id="table" title="DataTable (sticky header / batch bar / row menu)">
        <div data-testid="ds-table">
          <DataTable<DemoRow>
            columns={DS_COLUMNS}
            rows={DEMO_ROWS}
            rowKey={(r) => r.id}
            selectable
            pagination
            pageSize={10}
            batchActions={(keys) => (
              <>
                <DSBadge tone="accent">{keys.length}</DSBadge>
                <DSButton size="sm" variant="secondary" onClick={() => toast.info(`batch ${keys.length}`)}>
                  Batch action
                </DSButton>
              </>
            )}
            rowActions={(row) => [
              { key: "copy", label: "Copy name", onSelect: () => toast.info(row.name) },
              { key: "delete", label: "Delete", danger: true, separatorBefore: true, onSelect: () => toast.error("Deleted") },
            ]}
          />
        </div>
      </Section>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} title="Dialog title" description="Focus is trapped; ESC and overlay close.">
        <p className="text-safe text-sm text-muted">Dialog body content.</p>
      </Dialog>
      <ConfirmDialog
        open={confirmOpen}
        onClose={() => setConfirmOpen(false)}
        onConfirm={() => toast.success("Confirmed")}
        title="Delete this item?"
        message="This action cannot be undone."
        variant="danger"
      />
      <BottomSheet open={sheetOpen} onClose={() => setSheetOpen(false)} title="Bottom sheet">
        <div className="px-4 pb-6 text-sm text-muted">Mobile-friendly panel content.</div>
      </BottomSheet>
    </main>
  );
}

export default function DesignSystemPage() {
  return (
    <ToastProvider>
      <Showcase />
    </ToastProvider>
  );
}
