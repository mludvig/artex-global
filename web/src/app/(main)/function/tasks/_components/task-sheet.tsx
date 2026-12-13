"use client";

import * as React from "react";

import { ChevronRightIcon, Loader2Icon, PaperclipIcon, PlusIcon } from "lucide-react";
import { useTranslations } from "next-intl";
import { toast } from "sonner";

import { AssetInterceptRulesEditor } from "@/components/asset-intercept-rules-editor";
import { DuplicateButton, type FormSheetMode, useCopyName } from "@/components/form-sheet-mode";
import { StatusBadge } from "@/components/status-badge";
import { TaskLLMProfileChain } from "@/components/task-llm-profile-chain";
import { TaskTemplateControls } from "@/components/task-template-controls";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxChipsInput,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxItem,
  ComboboxList,
  ComboboxValue,
} from "@/components/ui/combobox";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import { Spinner } from "@/components/ui/spinner";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { AssetInterceptRuleInput, ChatAttachment, Company, LLMProfile, Task, TaskCategory } from "@/lib/types";

type Translator = ReturnType<typeof useTranslations>;

// fmtBytes renders a human file size for the upload manifest.
function fmtBytes(n: number): string {
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n >= 1 << 10) return `${(n / (1 << 10)).toFixed(1)} KB`;
  return `${n} B`;
}

// appendUploads folds newly-uploaded files' ABSOLUTE paths into the description as a
// Read/Bash-friendly manifest — the worker opens them by path. Keeps one marked block
// (tasksPage.upload.marker): first upload adds the header, later uploads append bullets
// under it. The marker/hint come from the active locale so the description seed matches
// the UI language; the includes() check reuses the same translated marker.
function appendUploads(desc: string, atts: ChatAttachment[], t: Translator): string {
  const marker = t("upload.marker");
  const bullets = atts.map((a) => `- ${a.abs ?? a.path} (${fmtBytes(a.size)})`).join("\n");
  if (desc.includes(marker)) {
    return `${desc.replace(/\s*$/, "")}\n${bullets}\n`;
  }
  const head = desc.trim() ? `${desc.replace(/\s*$/, "")}\n\n` : "";
  return `${head}${marker} ${t("upload.hint")}\n${bullets}\n`;
}

const MAX_SOURCE_TASKS = 8;

function SourceTaskPicker({
  tasks,
  value,
  onValueChange,
  portalContainer,
}: {
  tasks: Task[];
  value: string[];
  onValueChange: (value: string[]) => void;
  portalContainer?: React.RefObject<HTMLElement | null>;
}) {
  const t = useTranslations("tasksPage");
  const tasksByID = React.useMemo(() => new Map(tasks.map((task) => [task.id, task])), [tasks]);
  const taskIDs = React.useMemo(() => tasks.map((task) => task.id), [tasks]);
  const atLimit = value.length >= MAX_SOURCE_TASKS;

  const handleValueChange = (next: string[]) => {
    onValueChange(next.slice(0, MAX_SOURCE_TASKS));
  };

  return (
    <Combobox
      items={taskIDs}
      itemToStringValue={(taskID) => {
        const task = tasksByID.get(taskID);
        return task ? `${task.id} ${task.description} ${task.goal}` : taskID;
      }}
      multiple
      value={value}
      onValueChange={handleValueChange}
    >
      <ComboboxChips>
        <ComboboxValue>
          {value.map((taskID) => (
            <ComboboxChip key={taskID}>#{taskID}</ComboboxChip>
          ))}
        </ComboboxValue>
        <ComboboxChipsInput
          id="source-tasks"
          placeholder={atLimit ? t("sourcePicker.atLimit", { max: MAX_SOURCE_TASKS }) : t("sourcePicker.placeholder")}
          disabled={atLimit}
        />
      </ComboboxChips>
      <ComboboxContent portalContainer={portalContainer}>
        <ComboboxEmpty>{t("sourcePicker.empty")}</ComboboxEmpty>
        <ComboboxList>
          {(taskID) => {
            const task = tasksByID.get(taskID);
            return (
              <ComboboxItem key={taskID} value={taskID} disabled={atLimit && !value.includes(taskID)}>
                <div className="flex min-w-0 flex-1 items-center gap-2">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">
                      #{taskID} · {task?.description ?? t("sourcePicker.unknownTask")}
                    </p>
                    {task?.goal && <p className="text-muted-foreground truncate text-xs">{task.goal}</p>}
                  </div>
                  {task && <StatusBadge domain="task" value={task.status} />}
                </div>
              </ComboboxItem>
            );
          }}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  );
}

// CategoryPicker 是新建任务里的单选分类选择器：可搜索已有分类；输入库里没有的名称后
// 回车（或点下拉里的「创建」）即时新建分类并选中，选中项以可移除的 tag 展示。分类是
// 全局资源，这里即时创建与「分类管理」里手动新建等价。只允许一个分类。
function CategoryPicker({
  categories,
  value,
  onValueChange,
  onCategoryCreated,
  portalContainer,
}: {
  categories: TaskCategory[];
  value?: number;
  onValueChange: (categoryID?: number) => void;
  onCategoryCreated: () => void;
  portalContainer?: React.RefObject<HTMLElement | null>;
}) {
  const t = useTranslations("tasksPage");
  const [inputValue, setInputValue] = React.useState("");
  const [creating, setCreating] = React.useState(false);
  // 新建的分类要等父层重新拉取才回流到 categories，先本地留一份，避免选中的 chip 和
  // 下拉在这段窗口里显示成「未知分类」。
  const [localExtra, setLocalExtra] = React.useState<TaskCategory[]>([]);

  const allCategories = React.useMemo(() => {
    const byID = new Map<number, TaskCategory>();
    for (const category of categories) byID.set(category.id, category);
    for (const category of localExtra) if (!byID.has(category.id)) byID.set(category.id, category);
    return [...byID.values()];
  }, [categories, localExtra]);

  const byID = React.useMemo(() => new Map(allCategories.map((c) => [String(c.id), c])), [allCategories]);
  const categoryIDs = React.useMemo(() => allCategories.map((c) => String(c.id)), [allCategories]);
  const selectedIDs = value != null ? [String(value)] : [];

  const trimmed = inputValue.trim();
  const lower = trimmed.toLowerCase();
  // 与 base-ui 默认子串过滤保持一致，用来判断「有没有相关分类」。
  const matchCount = trimmed
    ? allCategories.filter((c) => c.name.toLowerCase().includes(lower)).length
    : allCategories.length;

  const createAndSelect = async () => {
    if (!trimmed || creating) return;
    // 精确同名已存在则直接选中，不重复创建。
    const existing = allCategories.find((c) => c.name.toLowerCase() === lower);
    if (existing) {
      onValueChange(existing.id);
      setInputValue("");
      return;
    }
    setCreating(true);
    try {
      const created = await api.createTaskCategory(trimmed);
      setLocalExtra((prev) => [...prev, created]);
      onValueChange(created.id);
      setInputValue("");
      onCategoryCreated();
      toast.success(t("categoryPicker.created", { name: created.name }));
    } catch (e) {
      toast.error(t("categoryPicker.createFailed", { msg: (e as Error).message }));
    } finally {
      setCreating(false);
    }
  };

  return (
    <Combobox
      items={categoryIDs}
      itemToStringValue={(id) => byID.get(id)?.name ?? id}
      multiple
      value={selectedIDs}
      onValueChange={(next: string[]) => {
        // 单选：取最新选中的一个；移除 chip（清空）则回到未分类。
        const last = next[next.length - 1];
        onValueChange(last ? Number(last) : undefined);
        setInputValue("");
      }}
      inputValue={inputValue}
      onInputValueChange={setInputValue}
    >
      <ComboboxChips>
        <ComboboxValue>
          {selectedIDs.map((id) => (
            <ComboboxChip key={id}>{byID.get(id)?.name ?? t("categoryPicker.unknown")}</ComboboxChip>
          ))}
        </ComboboxValue>
        <ComboboxChipsInput
          id="task-category"
          placeholder={selectedIDs.length ? "" : t("categoryPicker.placeholder")}
          onKeyDown={(e) => {
            // 完全无匹配时回车 = 创建；有匹配项时保留 base-ui 的「回车选中高亮项」。
            if (e.key === "Enter" && matchCount === 0 && trimmed) {
              e.preventDefault();
              void createAndSelect();
            }
          }}
        />
      </ComboboxChips>
      <ComboboxContent portalContainer={portalContainer}>
        <ComboboxList>
          {(id: string) => (
            <ComboboxItem key={id} value={id}>
              {byID.get(id)?.name ?? id}
            </ComboboxItem>
          )}
        </ComboboxList>
        {matchCount === 0 &&
          (trimmed ? (
            <button
              type="button"
              disabled={creating}
              onClick={() => void createAndSelect()}
              className="flex w-full items-center gap-2 px-2 py-2 text-left text-sm hover:bg-accent hover:text-accent-foreground disabled:opacity-50"
            >
              {creating ? <Spinner className="size-4" /> : <PlusIcon className="size-4" />}
              {t("categoryPicker.create", { name: trimmed })}
            </button>
          ) : (
            <div className="px-2 py-2 text-sm text-muted-foreground">{t("categoryPicker.hint")}</div>
          ))}
      </ComboboxContent>
    </Combobox>
  );
}

// IP/CIDR/ICP stay as identifiers; domain/keyword come from the translation catalog.
const COMPANY_SCOPE_LABELS: Record<string, string> = {
  ip: "IP",
  cidr: "CIDR",
  icp: "ICP",
};

function companyScopeLabel(t: Translator, kind: string): string {
  if (kind === "domain") return t("companyPicker.scopeDomain");
  if (kind === "keyword") return t("companyPicker.scopeKeyword");
  return COMPANY_SCOPE_LABELS[kind] ?? kind;
}

function companyScopeSummary(t: Translator, company: Company): string {
  const rows = company.scope ?? [];
  if (rows.length === 0) return t("companyPicker.scopeNone");
  const preview = rows.slice(0, 3).map((row) => {
    const value = row.raw || row.value || row.domain || row.net || "";
    return t("companyPicker.scopeEntry", { label: companyScopeLabel(t, row.kind), value });
  });
  const base = preview.join(" · ");
  if (rows.length > preview.length) {
    return `${base} · ${t("companyPicker.scopeMore", { count: rows.length - preview.length })}`;
  }
  return base;
}

function CompanyPicker({
  companies,
  value,
  onValueChange,
  portalContainer,
}: {
  companies: Company[];
  value: number[];
  onValueChange: (value: number[]) => void;
  portalContainer?: React.RefObject<HTMLElement | null>;
}) {
  const t = useTranslations("tasksPage");
  const companiesByID = React.useMemo(
    () => new Map(companies.map((company) => [String(company.id), company])),
    [companies],
  );
  const companyIDs = React.useMemo(() => companies.map((company) => String(company.id)), [companies]);
  const selectedIDs = React.useMemo(() => value.map(String), [value]);

  return (
    <Combobox
      items={companyIDs}
      itemToStringValue={(companyID) => {
        const company = companiesByID.get(companyID);
        return company ? `${company.name} ${companyScopeSummary(t, company)}` : companyID;
      }}
      multiple
      value={selectedIDs}
      onValueChange={(next) => onValueChange(next.map(Number).filter(Number.isFinite))}
    >
      <ComboboxChips>
        <ComboboxValue>
          {selectedIDs.map((companyID) => (
            <ComboboxChip key={companyID}>
              {companiesByID.get(companyID)?.name ?? t("companyPicker.fallback", { id: companyID })}
            </ComboboxChip>
          ))}
        </ComboboxValue>
        <ComboboxChipsInput id="task-companies" placeholder={t("companyPicker.placeholder")} />
      </ComboboxChips>
      <ComboboxContent portalContainer={portalContainer}>
        <ComboboxEmpty>{t("companyPicker.empty")}</ComboboxEmpty>
        <ComboboxList>
          {(companyID) => {
            const company = companiesByID.get(companyID);
            return (
              <ComboboxItem key={companyID} value={companyID}>
                <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                  <div className="flex min-w-0 items-center gap-2">
                    <span className="min-w-0 flex-1 truncate font-medium">
                      {company?.name ?? t("companyPicker.fallback", { id: companyID })}
                    </span>
                    <span className="text-muted-foreground shrink-0 text-xs tabular-nums">
                      {t("companyPicker.assetCount", { count: company?.asset_count ?? 0 })}
                    </span>
                  </div>
                  {company && (
                    <span className="text-muted-foreground truncate text-xs" title={companyScopeSummary(t, company)}>
                      {companyScopeSummary(t, company)}
                    </span>
                  )}
                </div>
              </ComboboxItem>
            );
          }}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  );
}

// CreateTaskSheet is the 新建任务 drawer. Its form state lives HERE, not in TasksPage: with
// 描述/目标 held by the page component every keystroke re-rendered the whole task table
// behind the drawer (plus its sticky column and 20 AlertDialog trees), which showed up as
// input lag. Now typing only re-renders the drawer.
export function TaskSheet({
  mode,
  source,
  open,
  onOpenChange,
  tasks,
  categories,
  onSaved,
  onCategoriesChanged,
  onDuplicate,
}: {
  mode: FormSheetMode;
  source: Task | null; // edit target or duplicate source; null when creating
  open: boolean;
  onOpenChange: (open: boolean) => void;
  tasks: Task[];
  categories: TaskCategory[];
  onSaved: () => void;
  onCategoriesChanged: () => void;
  onDuplicate?: (task: Task) => void;
}) {
  const t = useTranslations("tasksPage");
  const copyName = useCopyName();
  const editing = mode === "edit" && !!source;
  const [name, setName] = React.useState("");
  const [categoryID, setCategoryID] = React.useState<number | undefined>(undefined);
  const [description, setDescription] = React.useState("");
  const [goal, setGoal] = React.useState("");
  const [selectedTemplateID, setSelectedTemplateID] = React.useState<number | null>(null);
  const [profiles, setProfiles] = React.useState<LLMProfile[]>([]);
  const [companies, setCompanies] = React.useState<Company[]>([]);
  const [sourceTaskIDs, setSourceTaskIDs] = React.useState<string[]>([]);
  const [companyIDs, setCompanyIDs] = React.useState<number[]>([]);
  const [llmProfileIDs, setLLMProfileIDs] = React.useState<string[]>([]);
  const [saving, setSaving] = React.useState(false);
  const [timeoutMin, setTimeoutMin] = React.useState(""); // 任务级超时(分钟);空/0 = 不限时
  const [heartbeatMin, setHeartbeatMin] = React.useState("10"); // planner 心跳(分钟);默认10,下限10(与后端一致)
  const [seedFirstIntent, setSeedFirstIntent] = React.useState(false); // 创建时下发种子意图,worker 免等首轮 planner 直接开跑;默认关闭,走标准先规划再执行
  const [coverageEnabled, setCoverageEnabled] = React.useState(true); // 资产覆盖度功能;默认开。关闭=不计算/展示覆盖度、不累积范围、隐藏范围类工具(company 关联不受影响)
  const [interceptRules, setInterceptRules] = React.useState<AssetInterceptRuleInput[]>([]); // 任务级资产拦截规则(仅本任务生效,不进全局表)
  const [resumeAfterSave, setResumeAfterSave] = React.useState(false);
  // 方式1 文件上传:建任务前把文件暂存到 drafts/<draftId>/uploads/,拿回绝对路径追加进描述。
  const [uploading, setUploading] = React.useState(false);
  const [uploadCount, setUploadCount] = React.useState(0);
  const draftIdRef = React.useRef<string>("");
  const fileInputRef = React.useRef<HTMLInputElement>(null);
  const sheetContentRef = React.useRef<HTMLDivElement>(null);
  // Which mode/source the form was last filled for. A plain "create" reopen keeps the
  // unsaved draft; edit/duplicate (or switching between them) refills the form.
  const loadedKeyRef = React.useRef("create:");

  // load LLM profiles once for the create-task profile picker.
  React.useEffect(() => {
    api
      .llmProfiles()
      .then(setProfiles)
      .catch(() => setProfiles([]));
    api
      .companies()
      .then(setCompanies)
      .catch(() => setCompanies([]));
  }, []);

  const resetForm = React.useCallback(() => {
    setName("");
    setCategoryID(undefined);
    setDescription("");
    setGoal("");
    setSelectedTemplateID(null);
    setSourceTaskIDs([]);
    setCompanyIDs([]);
    setLLMProfileIDs([]);
    setTimeoutMin("");
    setHeartbeatMin("10");
    setSeedFirstIntent(false);
    setCoverageEnabled(true);
    setInterceptRules([]);
    setResumeAfterSave(false);
    setUploadCount(0);
    draftIdRef.current = "";
  }, []);

  React.useEffect(() => {
    if (!open) {
      // Edit/duplicate always start from the source's current values on reopen.
      if (mode !== "create") loadedKeyRef.current = "";
      return;
    }
    const key = `${mode}:${source?.id ?? ""}`;
    if (key === loadedKeyRef.current) return;
    // Duplicating filters related tasks against the live list; wait until it has
    // loaded (it always contains the source task itself once it has).
    if (mode === "duplicate" && tasks.length === 0) return;
    loadedKeyRef.current = key;
    resetForm();
    if (mode === "create" || !source) return;
    const duplicate = mode === "duplicate";
    setName(duplicate ? copyName(source.name ?? "") : (source.name ?? ""));
    setCategoryID(source.category_id ?? undefined);
    setDescription(source.description);
    setGoal(source.goal);
    setLLMProfileIDs(taskProfileIDs(source));
    setCompanyIDs(source.company_ids ?? []);
    setTimeoutMin(source.timeout_seconds ? String(Math.round(source.timeout_seconds / 60)) : "");
    setHeartbeatMin(String(Math.max(10, Math.round((source.plan_heartbeat_seconds ?? 600) / 60))));
    setCoverageEnabled(source.coverage_enabled !== false);
    setResumeAfterSave(source.status === "timeout");
    const sources = source.source_task_ids ?? [];
    if (duplicate) {
      // Related tasks that were archived or deleted since can't be linked again.
      const live = new Set(tasks.map((task) => task.id));
      const kept = sources.filter((id) => live.has(id));
      if (kept.length < sources.length) {
        toast.warning(t("edit.droppedSources", { count: sources.length - kept.length }));
      }
      setSourceTaskIDs(kept);
      api
        .taskInterceptRules(source.id)
        .then((rules) =>
          setInterceptRules(
            rules.map((r) => ({
              action: r.action ?? "block",
              kind: r.kind,
              pattern: r.pattern,
              note: r.note ?? "",
              enabled: r.enabled,
            })),
          ),
        )
        .catch((e) => toast.error(t("edit.loadRulesFailed", { msg: (e as Error).message })));
    } else {
      setSourceTaskIDs(sources);
    }
  }, [open, mode, source, tasks, copyName, resetForm, t]);

  // pickFiles uploads the chosen files into this draft's staging dir and appends their
  // absolute paths to the description; the task's agents open them by path via Read/Bash.
  async function pickFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    // crypto.randomUUID 仅在安全上下文可用(https/localhost);经 IP+http 访问时降级。
    if (!draftIdRef.current) {
      draftIdRef.current =
        globalThis.crypto?.randomUUID?.() ?? `d${Date.now().toString(36)}${Math.random().toString(36).slice(2, 10)}`;
    }
    setUploading(true);
    try {
      const r = await api.chatUpload("staging", draftIdRef.current, Array.from(files));
      setDescription((prev) => appendUploads(prev, r.attachments, t));
      setUploadCount((n) => n + r.attachments.length);
    } catch (e) {
      toast.error(t("upload.failed", { msg: (e as Error).message }));
    } finally {
      setUploading(false);
      if (fileInputRef.current) fileInputRef.current.value = ""; // allow re-picking the same file
    }
  }

  const timeoutSeconds = () => Math.max(0, Math.floor(Number(timeoutMin) || 0)) * 60;
  const heartbeatSeconds = () => Math.max(10, Math.floor(Number(heartbeatMin) || 10)) * 60; // 下限 10min，与后端归一一致

  async function createTask() {
    if (!description.trim() || !goal.trim()) {
      toast.error(t("create.validateRequired"));
      return;
    }
    if (sourceTaskIDs.length > MAX_SOURCE_TASKS) {
      toast.error(t("create.validateSourceLimit", { max: MAX_SOURCE_TASKS }));
      return;
    }
    setSaving(true);
    try {
      await api.createTask({
        name: name.trim(),
        categoryId: categoryID,
        description: description.trim(),
        goal: goal.trim(),
        llmProfileIds: llmProfileIDs.map(Number),
        sourceTaskIds: sourceTaskIDs,
        companyIds: companyIDs,
        timeoutSeconds: timeoutSeconds(),
        seedFirstIntent,
        planHeartbeatSeconds: heartbeatSeconds(),
        coverageEnabled,
        interceptRules: interceptRules
          .map((r) => ({ ...r, pattern: r.pattern.trim() }))
          .filter((r) => r.pattern !== ""),
      });
      toast.success(t("create.createdToast"));
      resetForm();
      loadedKeyRef.current = "create:";
      onOpenChange(false);
      onSaved();
    } catch (e) {
      toast.error(t("create.createFailed", { msg: (e as Error).message }));
    } finally {
      setSaving(false);
    }
  }

  // saveEdits sends only what changed, each through its own endpoint: name and
  // category (metadata), the LLM chain (same call as the header's LLM control) and
  // the run settings (timeout / heartbeat / coverage, optionally reviving a
  // timed-out task).
  async function saveEdits(task: Task) {
    setSaving(true);
    try {
      if (name.trim() !== (task.name ?? "")) await api.renameTask(task.id, name.trim());
      if (categoryID !== (task.category_id ?? undefined)) await api.updateTaskCategory(task.id, categoryID);
      const chain = taskProfileIDs(task);
      if (chain.join(",") !== llmProfileIDs.join(",")) {
        const active = task.active_llm_profile_id ? String(task.active_llm_profile_id) : "";
        const nextActive = llmProfileIDs.includes(active) ? active : llmProfileIDs[0];
        await api.updateTaskLLMProfiles(
          task.id,
          llmProfileIDs.map(Number),
          nextActive ? Number(nextActive) : undefined,
        );
      }
      const resume = task.status === "timeout" && resumeAfterSave;
      if (
        resume ||
        timeoutSeconds() !== (task.timeout_seconds ?? 0) ||
        heartbeatSeconds() !== (task.plan_heartbeat_seconds ?? 600) ||
        coverageEnabled !== (task.coverage_enabled !== false)
      ) {
        await api.updateTaskSettings(task.id, {
          timeout_seconds: timeoutSeconds(),
          plan_heartbeat_seconds: heartbeatSeconds(),
          coverage_enabled: coverageEnabled,
          resume,
        });
      }
      toast.success(t("edit.savedToast"));
      onOpenChange(false);
    } catch (e) {
      toast.error(t("edit.saveFailed", { msg: (e as Error).message }));
    } finally {
      setSaving(false);
      onSaved(); // refresh even after a partial failure so the form reflects what was saved
    }
  }

  const sourceLabel = source ? source.name || `#${source.id}` : "";
  let title = t("create.newTask");
  let subtitle = t("create.description");
  if (editing) {
    title = t("edit.title", { name: sourceLabel });
    subtitle = t("edit.descriptionEdit");
  } else if (mode === "duplicate" && source) {
    title = t("edit.duplicateTitle", { name: sourceLabel });
    subtitle = t("edit.descriptionDuplicate", { id: source.id });
  }
  let submitLabel = t("create.create");
  if (editing) submitLabel = saving ? t("edit.saving") : t("edit.save");
  else if (saving) submitLabel = t("create.creating");
  const companyName = (id: number) =>
    companies.find((c) => c.id === id)?.name ?? t("companyPicker.fallback", { id: String(id) });

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      {/* 45vw 宽的右侧抽屉:整屏高度可滚动,长表单不再受弹窗高度限制。窄屏退化为全宽。
            内容为 flex 列:头/脚固定,中间字段区 flex-1 独立滚动。 */}
      <SheetContent
        ref={sheetContentRef}
        side="right"
        className="w-full! max-w-none! gap-0 p-0 sm:w-[45vw]! sm:max-w-[45vw]!"
      >
        <SheetHeader className="border-b p-6">
          <SheetTitle>{title}</SheetTitle>
          <SheetDescription>{subtitle}</SheetDescription>
        </SheetHeader>

        <div className="flex-1 overflow-y-auto p-6">
          <div className="grid gap-5">
            {!editing && (
              <TaskTemplateControls
                description={description}
                goal={goal}
                categoryID={categoryID}
                interceptRules={interceptRules}
                selectedTemplateID={selectedTemplateID}
                onSelectedTemplateIDChange={setSelectedTemplateID}
                onApply={(template) => {
                  setDescription(template.description);
                  setGoal(template.goal);
                  setCategoryID(template.category_id ?? undefined);
                  setInterceptRules(template.intercept_rules ?? []);
                  setUploadCount(0);
                }}
                portalContainer={sheetContentRef}
              />
            )}
            <div className="grid gap-2">
              <Label htmlFor="name">{t("create.nameLabel")}</Label>
              <Input
                id="name"
                placeholder={t("create.namePlaceholder")}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <Field>
              <FieldLabel htmlFor="task-category">{t("create.categoryLabel")}</FieldLabel>
              <CategoryPicker
                categories={categories}
                value={categoryID}
                onValueChange={setCategoryID}
                onCategoryCreated={onCategoriesChanged}
                portalContainer={sheetContentRef}
              />
              <FieldDescription>{t("create.categoryHint")}</FieldDescription>
            </Field>
            <div className="grid gap-2">
              <Label htmlFor="description">{t("create.descLabel")}</Label>
              <Textarea
                id="description"
                className="min-h-32"
                placeholder={t("create.descPlaceholder")}
                value={description}
                readOnly={editing}
                onChange={(e) => setDescription(e.target.value)}
              />
              {/* 上传文件(可多选):暂存到 drafts/,把绝对路径追加进上方描述,worker 据此 Read/Bash 打开。 */}
              {!editing && (
                <div className="flex flex-wrap items-center gap-2">
                  <input
                    ref={fileInputRef}
                    type="file"
                    multiple
                    className="hidden"
                    onChange={(e) => void pickFiles(e.target.files)}
                  />
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => fileInputRef.current?.click()}
                    disabled={uploading}
                  >
                    {uploading ? <Loader2Icon className="animate-spin" /> : <PaperclipIcon />}
                    {t("create.uploadButton")}
                  </Button>
                  <span className="text-muted-foreground text-xs">
                    {uploadCount > 0 ? t("create.uploadDone", { count: uploadCount }) : t("create.uploadIdle")}
                  </span>
                </div>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="goal">{t("create.goalLabel")}</Label>
              <Textarea
                id="goal"
                className="min-h-32"
                placeholder={t("create.goalPlaceholder")}
                value={goal}
                readOnly={editing}
                onChange={(e) => setGoal(e.target.value)}
              />
              {editing && <p className="text-muted-foreground text-xs">{t("edit.readOnlyHint")}</p>}
            </div>
            <Field>
              <FieldLabel htmlFor="source-tasks">{t("create.sourceLabel")}</FieldLabel>
              {editing ? (
                <ReadOnlyChips items={sourceTaskIDs.map((id) => `#${id}`)} empty={t("edit.none")} />
              ) : (
                <SourceTaskPicker
                  tasks={tasks}
                  value={sourceTaskIDs}
                  onValueChange={setSourceTaskIDs}
                  portalContainer={sheetContentRef}
                />
              )}
              <FieldDescription>
                {editing ? t("edit.readOnlyHint") : t("create.sourceHint", { max: MAX_SOURCE_TASKS })}
              </FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor="task-companies">{t("create.companyLabel")}</FieldLabel>
              {editing ? (
                <ReadOnlyChips items={companyIDs.map(companyName)} empty={t("edit.none")} />
              ) : (
                <CompanyPicker
                  companies={companies}
                  value={companyIDs}
                  onValueChange={setCompanyIDs}
                  portalContainer={sheetContentRef}
                />
              )}
              <FieldDescription>{editing ? t("edit.readOnlyHint") : t("create.companyHint")}</FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor="task-intercept-rules">{t("create.interceptLabel")}</FieldLabel>
              {editing ? (
                <FieldDescription>{t("edit.interceptHint")}</FieldDescription>
              ) : (
                <>
                  <AssetInterceptRulesEditor value={interceptRules} onChange={setInterceptRules} />
                  <FieldDescription>{t("create.interceptHint")}</FieldDescription>
                </>
              )}
            </Field>
            <Field>
              <FieldLabel htmlFor="llm-profiles">{t("create.llmLabel")}</FieldLabel>
              <TaskLLMProfileChain
                profiles={profiles}
                value={llmProfileIDs}
                onValueChange={setLLMProfileIDs}
                inputId="llm-profiles"
                portalContainer={sheetContentRef}
              />
              <FieldDescription>{t("create.llmHint")}</FieldDescription>
            </Field>

            {/* 高级参数默认折叠:超时/心跳/首个意图,展开才占空间,常用路径保持清爽。编辑时默认展开(超时是最常改的)。 */}
            <Collapsible key={editing ? "edit" : "create"} defaultOpen={editing}>
              <CollapsibleTrigger className="group flex w-full items-center gap-2 border-t pt-4 text-sm font-medium">
                <ChevronRightIcon className="text-muted-foreground size-4 transition-transform group-data-[state=open]:rotate-90" />
                {t("create.advanced")}
                <span className="text-muted-foreground ml-auto text-xs font-normal">{t("create.advancedSub")}</span>
              </CollapsibleTrigger>
              <CollapsibleContent className="grid gap-5 pt-5">
                <div className="grid gap-2">
                  <Label htmlFor="timeout-min">{t("create.timeoutLabel")}</Label>
                  <Input
                    id="timeout-min"
                    type="number"
                    min={0}
                    className="w-40"
                    placeholder={t("create.timeoutPlaceholder")}
                    value={timeoutMin}
                    onChange={(e) => setTimeoutMin(e.target.value)}
                  />
                  <p className="text-muted-foreground text-xs">{t("create.timeoutHint")}</p>
                  {editing && source.deadline_unix ? (
                    <p className="text-muted-foreground text-xs">
                      {t("edit.deadline", { time: new Date(source.deadline_unix * 1000).toLocaleString() })}
                    </p>
                  ) : null}
                  {editing && source.status === "timeout" && (
                    <label htmlFor="resume-after-save" className="flex items-center gap-2 text-sm">
                      <Checkbox
                        id="resume-after-save"
                        checked={resumeAfterSave}
                        onCheckedChange={(v) => setResumeAfterSave(!!v)}
                      />
                      {t("edit.resumeLabel")}
                    </label>
                  )}
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="heartbeat-min">{t("create.heartbeatLabel")}</Label>
                  <Input
                    id="heartbeat-min"
                    type="number"
                    min={10}
                    className="w-40"
                    placeholder={t("create.heartbeatPlaceholder")}
                    value={heartbeatMin}
                    onChange={(e) => setHeartbeatMin(e.target.value)}
                  />
                  <p className="text-muted-foreground text-xs">{t("create.heartbeatHint")}</p>
                </div>
                {!editing && (
                  <div className="grid gap-2">
                    <label htmlFor="seed-first-intent" className="flex items-center gap-2 text-sm">
                      <Checkbox
                        id="seed-first-intent"
                        checked={seedFirstIntent}
                        onCheckedChange={(v) => setSeedFirstIntent(!!v)}
                      />
                      {t("create.seedLabel")}
                    </label>
                    <p className="text-muted-foreground text-xs">{t("create.seedHint")}</p>
                  </div>
                )}
                <div className="grid gap-2">
                  <label htmlFor="coverage-enabled" className="flex items-center gap-2 text-sm">
                    <Checkbox
                      id="coverage-enabled"
                      checked={coverageEnabled}
                      onCheckedChange={(v) => setCoverageEnabled(!!v)}
                    />
                    {t("create.coverageLabel")}
                  </label>
                  <p className="text-muted-foreground text-xs">{t("create.coverageHint")}</p>
                </div>
              </CollapsibleContent>
            </Collapsible>
          </div>
        </div>

        <SheetFooter className="flex-row justify-end gap-2 border-t p-4">
          {editing && onDuplicate && <DuplicateButton className="mr-auto" onClick={() => onDuplicate(source)} />}
          <SheetClose asChild>
            <Button variant="outline">{t("create.cancel")}</Button>
          </SheetClose>
          <Button onClick={() => void (editing ? saveEdits(source) : createTask())} disabled={saving || uploading}>
            {saving && <Spinner data-icon="inline-start" />}
            {submitLabel}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}

function ReadOnlyChips({ items, empty }: { items: string[]; empty: string }) {
  if (items.length === 0) return <p className="text-muted-foreground text-sm">{empty}</p>;
  return (
    <div className="flex flex-wrap gap-1.5">
      {items.map((item) => (
        <Badge key={item} variant="secondary">
          {item}
        </Badge>
      ))}
    </div>
  );
}

export function taskProfileIDs(task: Task): string[] {
  if (task.llm_profile_ids && task.llm_profile_ids.length > 0) {
    return task.llm_profile_ids.map(String);
  }
  return task.llm_profile_id ? [String(task.llm_profile_id)] : [];
}
