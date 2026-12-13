"use client";

import * as React from "react";

import { CopyPlusIcon } from "lucide-react";
import { useTranslations } from "next-intl";

import { Button } from "@/components/ui/button";

// Shared create / edit / duplicate plumbing for entity form sheets (LLM profiles,
// tasks, ...). Each form takes `mode` + `source` and prefills itself from source;
// in "duplicate" mode it saves as a new entity.
export type FormSheetMode = "create" | "edit" | "duplicate";

export interface FormSheetState<T> {
  open: boolean;
  mode: FormSheetMode;
  source: T | null;
}

export function useFormSheetState<T>() {
  const [state, setState] = React.useState<FormSheetState<T>>({ open: false, mode: "create", source: null });
  // Closing keeps mode/source so the title doesn't flicker during the close animation.
  const setOpen = React.useCallback((open: boolean) => setState((s) => ({ ...s, open })), []);
  const openCreate = React.useCallback(() => setState({ open: true, mode: "create", source: null }), []);
  const openEdit = React.useCallback((source: T) => setState({ open: true, mode: "edit", source }), []);
  const openDuplicate = React.useCallback((source: T) => setState({ open: true, mode: "duplicate", source }), []);
  return { ...state, setOpen, openCreate, openEdit, openDuplicate };
}

// useCopyName returns a formatter for the default name of a duplicate ("X (copy)").
export function useCopyName() {
  const t = useTranslations("formSheet");
  return React.useCallback((name: string) => (name.trim() ? t("copyName", { name: name.trim() }) : ""), [t]);
}

type DuplicateButtonProps = {
  onClick: () => void;
  // iconOnly renders a compact icon button (for cards / table rows).
  iconOnly?: boolean;
  size?: React.ComponentProps<typeof Button>["size"];
  variant?: React.ComponentProps<typeof Button>["variant"];
  disabled?: boolean;
  className?: string;
};

export function DuplicateButton({
  onClick,
  iconOnly = false,
  size,
  variant = "outline",
  disabled,
  className,
}: DuplicateButtonProps) {
  const t = useTranslations("formSheet");
  return (
    <Button
      type="button"
      size={size ?? (iconOnly ? "icon" : "sm")}
      variant={variant}
      disabled={disabled}
      className={className}
      aria-label={t("duplicate")}
      title={t("duplicate")}
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
    >
      <CopyPlusIcon />
      {!iconOnly && t("duplicate")}
    </Button>
  );
}
