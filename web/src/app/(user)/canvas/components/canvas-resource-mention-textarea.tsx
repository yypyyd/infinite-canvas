"use client";

import { forwardRef, useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ClipboardEvent, CSSProperties, KeyboardEvent, MouseEvent, PointerEvent, TextareaHTMLAttributes } from "react";
import { createPortal } from "react-dom";
import { Image as AntImage } from "antd";
import { FileText, Image as ImageIcon, Music2, Video } from "lucide-react";

import { canvasThemes } from "@/lib/canvas-theme";
import { useThemeStore } from "@/stores/use-theme-store";
import type { CanvasResourceReference } from "../utils/canvas-resource-references";
import {
    findActiveMentionInEditor,
    findActiveMentionInPlainText,
    findAdjacentMentionChip,
    getDomSelectionOffsets,
    hasMentionLabel,
    normalizePastedText,
    normalizeTrailingLineBreak,
    removeAdjacentMentionLabel,
    renderMentionDom,
    replaceTextRange,
    serializeMentionDom,
    setDomSelectionOffsets,
    sortMentionLabels,
} from "../utils/canvas-mention-editor";

type MentionState = {
    start: number;
    end: number;
    query: string;
    caretRect?: DOMRect | null;
};

type HistoryEntry = {
    value: string;
    start: number;
    end: number;
};

type Props = Omit<TextareaHTMLAttributes<HTMLTextAreaElement>, "onChange" | "value"> & {
    value: string;
    references: CanvasResourceReference[];
    onChange: (value: string) => void;
    onSubmit?: () => void;
    onReferenceSelect?: (reference: CanvasResourceReference) => void;
    onReferenceRemove?: (reference: CanvasResourceReference) => void;
    containerClassName?: string;
    highlightLabels?: boolean;
    mentionMenuDisabled?: boolean;
    insertReferenceText?: boolean;
};

const MAX_HISTORY_ENTRIES = 100;
const HISTORY_COALESCE_MS = 450;

export const CanvasResourceMentionTextarea = forwardRef<HTMLTextAreaElement, Props>(function CanvasResourceMentionTextarea(props, forwardedRef) {
    if (!props.highlightLabels && props.highlightLabels !== undefined) {
        return <PlainMentionTextarea {...props} forwardedRef={forwardedRef} />;
    }
    return <RichMentionEditor {...props} forwardedRef={forwardedRef} />;
});

function PlainMentionTextarea({
    value,
    references,
    onChange,
    onSubmit,
    onReferenceSelect,
    onReferenceRemove,
    onKeyDown,
    className,
    containerClassName,
    style,
    mentionMenuDisabled = false,
    insertReferenceText = true,
    forwardedRef,
    ...props
}: Props & { forwardedRef: React.ForwardedRef<HTMLTextAreaElement> }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const textareaRef = useRef<HTMLTextAreaElement | null>(null);
    const [mention, setMention] = useState<MentionState | null>(null);
    const [activeIndex, setActiveIndex] = useState(0);
    const activeReferences = useMemo(() => references.filter((item) => item.active), [references]);
    const activeLabels = useMemo(() => sortMentionLabels(activeReferences.map((item) => item.label)), [activeReferences]);
    const candidates = useMemo(() => filterMentionCandidates(activeReferences, mention, mentionMenuDisabled), [activeReferences, mention, mentionMenuDisabled]);

    useEffect(() => {
        if (!mentionMenuDisabled) return;
        setMention(null);
        setActiveIndex(0);
    }, [mentionMenuDisabled]);

    const closeMention = () => {
        setMention(null);
        setActiveIndex(0);
    };

    const updateValue = (next: string, selectionStart?: number) => {
        notifyRemovedReferences(activeReferences, value, next, onReferenceRemove);
        onChange(next);
        if (typeof selectionStart !== "number") return;
        requestAnimationFrame(() => {
            textareaRef.current?.focus();
            textareaRef.current?.setSelectionRange(selectionStart, selectionStart);
        });
    };

    const syncMention = (nextValue: string, cursor: number) => {
        if (mentionMenuDisabled) return;
        const match = findActiveMentionInPlainText(nextValue, cursor, activeLabels);
        if (!match) {
            closeMention();
            return;
        }
        setMention(match);
        setActiveIndex(0);
    };

    const insertReference = (reference: CanvasResourceReference) => {
        if (!mention) return;
        const textarea = textareaRef.current;
        const end = textarea?.selectionStart ?? mention.end;
        const insertText = insertReferenceText ? `${reference.label} ` : "";
        const { next, caret } = replaceTextRange(value, mention.start, end, insertText);
        closeMention();
        onReferenceSelect?.(reference);
        updateValue(next, caret);
    };

    return (
        <div className={`relative h-full w-full ${containerClassName || ""}`}>
            <textarea
                {...props}
                ref={(node) => {
                    textareaRef.current = node;
                    assignForwardedRef(forwardedRef, node);
                }}
                value={value}
                className={className}
                style={{ ...(style || {}), caretColor: theme.node.text }}
                onChange={(event) => {
                    const next = event.target.value;
                    updateValue(next);
                    syncMention(next, event.target.selectionStart);
                }}
                onKeyDown={(event) => {
                    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
                    if (insertReferenceText && (event.key === "Backspace" || event.key === "Delete")) {
                        const textarea = textareaRef.current;
                        if (textarea && textarea.selectionStart === textarea.selectionEnd) {
                            const removed = removeAdjacentMentionLabel(value, textarea.selectionStart, activeLabels, event.key);
                            if (removed) {
                                event.preventDefault();
                                closeMention();
                                updateValue(removed.next, removed.caret);
                                return;
                            }
                        }
                    }
                    if (handleMentionMenuKeyDown(event, mention, candidates, activeIndex, setActiveIndex, insertReference, closeMention)) return;
                    if (event.key === "Enter" && onSubmit && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
                        event.preventDefault();
                        onSubmit();
                        return;
                    }
                    onKeyDown?.(event);
                }}
                onBlur={(event) => {
                    window.setTimeout(closeMention, 120);
                    props.onBlur?.(event);
                }}
            />
            {mention && textareaRef.current ? (
                <MentionMenu anchor={textareaRef.current} references={candidates} hasReferences={activeReferences.length > 0} activeIndex={Math.max(0, Math.min(activeIndex, candidates.length - 1))} theme={theme} onSelect={insertReference} />
            ) : null}
        </div>
    );
}

function RichMentionEditor({
    value,
    references,
    onChange,
    onSubmit,
    onReferenceSelect,
    onReferenceRemove,
    onKeyDown,
    onPaste,
    onBlur,
    onFocus,
    onMouseDown,
    onPointerDown,
    onWheel,
    onScroll,
    className,
    containerClassName,
    style,
    placeholder,
    autoFocus,
    disabled,
    readOnly,
    spellCheck,
    mentionMenuDisabled = false,
    insertReferenceText = true,
    forwardedRef,
}: Props & { forwardedRef: React.ForwardedRef<HTMLTextAreaElement> }) {
    const theme = canvasThemes[useThemeStore((state) => state.theme)];
    const editorRef = useRef<HTMLDivElement | null>(null);
    const composingRef = useRef(false);
    const [isComposing, setIsComposing] = useState(false);
    const [mention, setMention] = useState<MentionState | null>(null);
    const [activeIndex, setActiveIndex] = useState(0);
    const [previewUrl, setPreviewUrl] = useState<string | null>(null);
    const lastSyncedValueRef = useRef<string | null>(null);
    const lastVisualSignatureRef = useRef<string>("");
    const historyRef = useRef<{ stack: HistoryEntry[]; index: number; lastPushAt: number }>({
        stack: [{ value, start: value.length, end: value.length }],
        index: 0,
        lastPushAt: 0,
    });

    const activeReferences = useMemo(() => references.filter((item) => item.active), [references]);
    const activeLabels = useMemo(() => sortMentionLabels(activeReferences.map((item) => item.label)), [activeReferences]);
    const referenceByLabel = useMemo(() => new Map(activeReferences.map((item) => [item.label, item])), [activeReferences]);
    const visualSignature = useMemo(() => activeReferences.map((item) => `${item.label}:${item.kind}:${item.title}:${item.previewUrl || ""}`).join("|"), [activeReferences]);
    const candidates = useMemo(() => filterMentionCandidates(activeReferences, mention, mentionMenuDisabled), [activeReferences, mention, mentionMenuDisabled]);

    const closeMention = useCallback(() => {
        setMention(null);
        setActiveIndex(0);
    }, []);

    useEffect(() => {
        if (!mentionMenuDisabled) return;
        closeMention();
    }, [closeMention, mentionMenuDisabled]);

    const createChipElement = useCallback((label: string) => createMentionChipElement(label, referenceByLabel.get(label)), [referenceByLabel]);

    const recordHistory = useCallback((entry: HistoryEntry, coalesce = false) => {
        const state = historyRef.current;
        const current = state.stack[state.index];
        if (current && current.value === entry.value) {
            state.stack[state.index] = entry;
            return;
        }
        const now = Date.now();
        if (coalesce && state.index === state.stack.length - 1 && now - state.lastPushAt < HISTORY_COALESCE_MS && state.stack.length > 1) {
            state.stack[state.index] = entry;
            state.lastPushAt = now;
            return;
        }
        const nextStack = state.stack.slice(0, state.index + 1);
        nextStack.push(entry);
        if (nextStack.length > MAX_HISTORY_ENTRIES) nextStack.shift();
        state.stack = nextStack;
        state.index = nextStack.length - 1;
        state.lastPushAt = now;
    }, []);

    const rebuildEditorDom = useCallback(
        (nextValue: string, selection?: { start: number; end: number; direction?: "forward" | "backward" } | null) => {
            const editor = editorRef.current;
            if (!editor) return;
            const isFocused = document.activeElement === editor;
            const preserved = selection !== undefined ? selection : isFocused ? getDomSelectionOffsets(editor) : null;
            renderMentionDom(editor, nextValue, activeLabels, createChipElement);
            lastSyncedValueRef.current = nextValue;
            lastVisualSignatureRef.current = visualSignature;
            if (isFocused && preserved) {
                setDomSelectionOffsets(editor, preserved.start, preserved.end, preserved.direction);
            }
        },
        [activeLabels, createChipElement, visualSignature],
    );

    useEffect(() => {
        if (composingRef.current) return;
        const editor = editorRef.current;
        if (!editor) return;
        const valueChanged = lastSyncedValueRef.current !== value;
        const visualChanged = lastVisualSignatureRef.current !== visualSignature;
        if (!valueChanged && !visualChanged) return;
        if (valueChanged) {
            const currentHistory = historyRef.current.stack[historyRef.current.index];
            if (!currentHistory || currentHistory.value !== value) {
                historyRef.current = { stack: [{ value, start: value.length, end: value.length }], index: 0, lastPushAt: 0 };
            }
        }
        rebuildEditorDom(value);
    }, [rebuildEditorDom, value, visualSignature]);

    useEffect(() => {
        if (!autoFocus || disabled) return;
        const editor = editorRef.current;
        if (!editor) return;
        requestAnimationFrame(() => {
            editor.focus();
            const len = serializeMentionDom(editor).length;
            setDomSelectionOffsets(editor, len, len);
        });
    }, [autoFocus, disabled]);

    const commitValue = useCallback(
        (next: string, options?: { rebuild?: boolean; caret?: number; selectionEnd?: number; coalesceHistory?: boolean; direction?: "forward" | "backward" }) => {
            const prev = lastSyncedValueRef.current ?? value;
            if (options?.rebuild) {
                const start = options.caret ?? next.length;
                const end = options.selectionEnd ?? start;
                rebuildEditorDom(next, { start, end, direction: options.direction });
                ensureCaretVisible(editorRef.current);
            } else {
                lastSyncedValueRef.current = next;
            }
            const offsets = options?.caret !== undefined ? { start: options.caret, end: options.selectionEnd ?? options.caret } : getDomSelectionOffsets(editorRef.current!) || { start: next.length, end: next.length };
            recordHistory({ value: next, start: offsets.start, end: offsets.end }, options?.coalesceHistory);
            notifyRemovedReferences(activeReferences, prev, next, onReferenceRemove);
            if (next !== value) onChange(next);
        },
        [activeReferences, onChange, onReferenceRemove, rebuildEditorDom, recordHistory, value],
    );

    const syncMention = useCallback(() => {
        if (mentionMenuDisabled || disabled || readOnly) {
            closeMention();
            return;
        }
        const editor = editorRef.current;
        if (!editor) return;
        const match = findActiveMentionInEditor(editor, activeLabels);
        if (!match) {
            closeMention();
            return;
        }
        setMention(match);
        setActiveIndex(0);
    }, [closeMention, disabled, mentionMenuDisabled, readOnly]);

    const syncFromDom = useCallback(
        (options?: { coalesceHistory?: boolean; checkMention?: boolean }) => {
            const editor = editorRef.current;
            if (!editor) return;
            normalizeTrailingLineBreak(editor);
            const next = serializeMentionDom(editor);
            commitValue(next, { coalesceHistory: options?.coalesceHistory });
            if (options?.checkMention !== false) syncMention();
        },
        [commitValue, syncMention],
    );

    const applyTextEditAtSelection = useCallback(
        (replacement: string, options?: { rebuild?: boolean; checkMention?: boolean }) => {
            const editor = editorRef.current;
            if (!editor) return;
            const current = serializeMentionDom(editor);
            const selection = getDomSelectionOffsets(editor) || { start: current.length, end: current.length, direction: "forward" as const };
            recordHistory({ value: current, start: selection.start, end: selection.end }, false);
            const { next, caret } = replaceTextRange(current, selection.start, selection.end, replacement);
            commitValue(next, { rebuild: options?.rebuild ?? true, caret, coalesceHistory: false });
            if (options?.checkMention) syncMention();
            else closeMention();
        },
        [closeMention, commitValue, recordHistory, syncMention],
    );

    const insertReference = useCallback(
        (reference: CanvasResourceReference) => {
            const editor = editorRef.current;
            if (!editor || !mention) return;
            const current = serializeMentionDom(editor);
            const selection = getDomSelectionOffsets(editor);
            const end = selection ? Math.max(mention.start, selection.end) : mention.end;
            recordHistory({ value: current, start: selection?.start ?? end, end: selection?.end ?? end }, false);
            const insertText = insertReferenceText ? `${reference.label} ` : "";
            const { next, caret } = replaceTextRange(current, mention.start, end, insertText);
            closeMention();
            onReferenceSelect?.(reference);
            editor.focus();
            commitValue(next, { rebuild: true, caret, coalesceHistory: false });
        },
        [closeMention, commitValue, insertReferenceText, mention, onReferenceSelect, recordHistory],
    );

    const applyHistoryStep = useCallback(
        (delta: -1 | 1) => {
            const state = historyRef.current;
            const nextIndex = state.index + delta;
            if (nextIndex < 0 || nextIndex >= state.stack.length) return;
            state.index = nextIndex;
            const entry = state.stack[nextIndex];
            closeMention();
            const prev = lastSyncedValueRef.current ?? value;
            rebuildEditorDom(entry.value, { start: entry.start, end: entry.end });
            ensureCaretVisible(editorRef.current);
            notifyRemovedReferences(activeReferences, prev, entry.value, onReferenceRemove);
            if (entry.value !== value) onChange(entry.value);
        },
        [activeReferences, closeMention, onChange, onReferenceRemove, rebuildEditorDom, value],
    );

    const handleEditorKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
        if (event.nativeEvent.isComposing || composingRef.current || event.keyCode === 229) return;
        const isModifier = event.ctrlKey || event.metaKey;
        const lowerKey = event.key.toLowerCase();

        if (isModifier && !event.altKey && lowerKey === "z") {
            event.preventDefault();
            event.stopPropagation();
            applyHistoryStep(event.shiftKey ? 1 : -1);
            return;
        }
        if (isModifier && !event.altKey && lowerKey === "y") {
            event.preventDefault();
            event.stopPropagation();
            applyHistoryStep(1);
            return;
        }

        if (handleMentionMenuKeyDown(event, mention, candidates, activeIndex, setActiveIndex, insertReference, closeMention)) return;

        if ((event.key === "Backspace" || event.key === "Delete") && editorRef.current) {
            const adjacentChip = findAdjacentMentionChip(editorRef.current, event.key);
            if (adjacentChip) {
                event.preventDefault();
                const current = serializeMentionDom(editorRef.current);
                const selection = getDomSelectionOffsets(editorRef.current) || { start: current.length, end: current.length };
                recordHistory({ value: current, start: selection.start, end: selection.end }, false);
                const labelLength = adjacentChip.dataset.mentionLabel?.length || 0;
                const deleteStart = event.key === "Backspace" ? Math.max(0, selection.start - labelLength) : selection.start;
                const deleteEnd = event.key === "Backspace" ? selection.start : Math.min(current.length, selection.start + labelLength);
                const { next, caret } = replaceTextRange(current, deleteStart, deleteEnd, "");
                closeMention();
                commitValue(next, { rebuild: true, caret, coalesceHistory: false });
                return;
            }
        }

        if (event.key === "Enter") {
            if (onSubmit && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
                event.preventDefault();
                onSubmit();
                return;
            }
            event.preventDefault();
            applyTextEditAtSelection("\n", { rebuild: true, checkMention: false });
            return;
        }

        if (mention && (event.key === "ArrowLeft" || event.key === "ArrowRight" || event.key === "Home" || event.key === "End")) {
            requestAnimationFrame(syncMention);
        }

        onKeyDown?.(event as unknown as KeyboardEvent<HTMLTextAreaElement>);
    };

    const handlePaste = (event: ClipboardEvent<HTMLDivElement>) => {
        onPaste?.(event as unknown as ClipboardEvent<HTMLTextAreaElement>);
        if (event.defaultPrevented || disabled || readOnly) return;
        const text = event.clipboardData.getData("text/plain");
        event.preventDefault();
        if (!text) return;
        applyTextEditAtSelection(normalizePastedText(text), { rebuild: true, checkMention: false });
    };

    const handleCopyOrCut = (event: ClipboardEvent<HTMLDivElement>, cut: boolean) => {
        const editor = editorRef.current;
        const selection = window.getSelection();
        if (!editor || !selection || !selection.rangeCount || selection.isCollapsed) return;
        const range = selection.getRangeAt(0);
        if (!editor.contains(range.commonAncestorContainer)) return;
        const selectedText = serializeMentionDom(range.cloneContents());
        event.clipboardData.setData("text/plain", selectedText);
        event.preventDefault();
        if (!cut || disabled || readOnly) return;
        applyTextEditAtSelection("", { rebuild: true, checkMention: false });
    };

    const handleChipClick = (event: MouseEvent<HTMLDivElement>) => {
        const editor = editorRef.current;
        if (!editor) return;
        const chip = (event.target as Element | null)?.closest<HTMLElement>("[data-mention-label]");
        if (!chip || !editor.contains(chip)) {
            if (mention) requestAnimationFrame(syncMention);
            return;
        }
        const selection = window.getSelection();
        if (selection && !selection.isCollapsed) {
            const range = selection.getRangeAt(0);
            if (range.startContainer !== chip && range.endContainer !== chip && !chip.contains(range.commonAncestorContainer)) return;
        }
        const rect = chip.getBoundingClientRect();
        const placeAfter = event.clientX >= rect.left + rect.width / 2;
        const index = Array.from(editor.childNodes).indexOf(chip);
        if (index < 0) return;
        const nextRange = document.createRange();
        nextRange.setStart(editor, placeAfter ? index + 1 : index);
        nextRange.collapse(true);
        selection?.removeAllRanges();
        selection?.addRange(nextRange);
        closeMention();
    };

    const handleDoubleClick = (event: MouseEvent<HTMLDivElement>) => {
        const chip = (event.target as Element | null)?.closest<HTMLElement>("[data-mention-label]");
        if (!chip) return;
        const label = chip.dataset.mentionLabel;
        const reference = label ? referenceByLabel.get(label) : undefined;
        if (reference?.kind === "image" && reference.previewUrl) {
            event.preventDefault();
            event.stopPropagation();
            setPreviewUrl(reference.previewUrl);
        }
    };

    const showPlaceholder = Boolean(placeholder && !value && !isComposing);
    const editorStyle: CSSProperties = {
        ...(style || {}),
        color: style?.color || theme.node.text,
        caretColor: theme.node.text,
    };

    return (
        <div className={`relative h-full w-full ${containerClassName || ""}`}>
            {showPlaceholder ? (
                <div
                    aria-hidden="true"
                    className={`${className || ""} pointer-events-none absolute inset-0 select-none overflow-hidden whitespace-pre-wrap break-words border-transparent bg-transparent`}
                    style={{ ...editorStyle, background: "transparent", backgroundColor: "transparent", borderColor: "transparent", color: theme.node.placeholder }}
                >
                    {placeholder}
                </div>
            ) : null}
            <div
                ref={(node) => {
                    editorRef.current = node;
                    assignForwardedRef(forwardedRef, node as unknown as HTMLTextAreaElement | null);
                }}
                role="textbox"
                aria-multiline="true"
                aria-placeholder={placeholder}
                aria-disabled={disabled}
                aria-readonly={readOnly}
                data-canvas-mention-editor="true"
                contentEditable={!disabled && !readOnly}
                suppressContentEditableWarning
                spellCheck={spellCheck ?? false}
                className={`${className || ""} select-text overflow-y-auto overflow-x-hidden whitespace-pre-wrap break-words selection:bg-primary/30`}
                style={editorStyle}
                onInput={() => {
                    if (composingRef.current) return;
                    syncFromDom({ coalesceHistory: true, checkMention: true });
                }}
                onCompositionStart={() => {
                    composingRef.current = true;
                    setIsComposing(true);
                }}
                onCompositionEnd={() => {
                    composingRef.current = false;
                    setIsComposing(false);
                    syncFromDom({ coalesceHistory: false, checkMention: true });
                }}
                onKeyDown={handleEditorKeyDown}
                onPaste={handlePaste}
                onCopy={(event) => handleCopyOrCut(event, false)}
                onCut={(event) => handleCopyOrCut(event, true)}
                onClick={handleChipClick}
                onDoubleClick={handleDoubleClick}
                onDragStart={(event) => {
                    if ((event.target as Element | null)?.closest("[data-mention-label]")) event.preventDefault();
                }}
                onMouseDown={(event) => onMouseDown?.(event as unknown as MouseEvent<HTMLTextAreaElement>)}
                onPointerDown={(event) => onPointerDown?.(event as unknown as PointerEvent<HTMLTextAreaElement>)}
                onWheel={(event) => onWheel?.(event as unknown as React.WheelEvent<HTMLTextAreaElement>)}
                onScroll={(event) => onScroll?.(event as unknown as React.UIEvent<HTMLTextAreaElement>)}
                onFocus={(event) => onFocus?.(event as unknown as React.FocusEvent<HTMLTextAreaElement>)}
                onBlur={(event) => {
                    if (editorRef.current && !composingRef.current) {
                        const current = serializeMentionDom(editorRef.current);
                        if (activeLabels.some((label) => hasMentionLabel(current, label))) {
                            rebuildEditorDom(current, null);
                        }
                    }
                    window.setTimeout(closeMention, 120);
                    onBlur?.(event as unknown as React.FocusEvent<HTMLTextAreaElement>);
                }}
            />
            {mention && editorRef.current ? (
                <MentionMenu
                    anchor={editorRef.current}
                    caretRect={mention.caretRect}
                    references={candidates}
                    hasReferences={activeReferences.length > 0}
                    activeIndex={Math.max(0, Math.min(activeIndex, candidates.length - 1))}
                    theme={theme}
                    onSelect={insertReference}
                />
            ) : null}
            {previewUrl ? <AntImage src={previewUrl} alt="引用图片预览" style={{ display: "none" }} preview={{ visible: true, src: previewUrl, onVisibleChange: (visible) => !visible && setPreviewUrl(null) }} /> : null}
        </div>
    );
}

function createMentionChipElement(label: string, reference?: CanvasResourceReference) {
    const wrapper = document.createElement("span");
    wrapper.contentEditable = "false";
    wrapper.draggable = false;
    wrapper.dataset.mentionLabel = label;
    wrapper.setAttribute("aria-label", label);
    const hasCustomLabel = Boolean(reference?.defaultLabel && reference.defaultLabel !== label);
    const slotSuffix = hasCustomLabel ? ` (${reference?.defaultLabel})` : "";
    const titleSuffix = reference?.title && reference.title !== label ? ` · ${reference.title}` : "";
    wrapper.title = reference?.kind === "image" && reference.previewUrl ? `${label}${slotSuffix}${titleSuffix}（双击查看大图）` : `${label}${slotSuffix}${titleSuffix}`;

    if (reference?.previewUrl && reference.kind === "image") {
        if (hasCustomLabel) {
            wrapper.className =
                "mx-0.5 inline-flex h-6 max-w-44 translate-y-[-1px] cursor-pointer select-none items-center gap-1 overflow-hidden rounded-[5px] bg-accent-soft pr-1.5 align-middle text-xs font-medium leading-none text-primary ring-1 ring-primary/25";
            const img = document.createElement("img");
            img.src = reference.previewUrl;
            img.alt = "";
            img.draggable = false;
            img.className = "pointer-events-none size-6 shrink-0 rounded-none object-cover";
            const text = document.createElement("span");
            text.className = "pointer-events-none truncate";
            text.textContent = label;
            wrapper.append(img, text);
            return wrapper;
        }
        wrapper.className = "mx-0.5 inline-flex size-6 translate-y-[-1px] cursor-pointer select-none items-center justify-center overflow-hidden rounded-[4px] bg-accent-soft align-middle text-primary ring-1 ring-primary/25";
        const img = document.createElement("img");
        img.src = reference.previewUrl;
        img.alt = "";
        img.draggable = false;
        img.className = "pointer-events-none size-full rounded-none object-cover";
        wrapper.appendChild(img);
        return wrapper;
    }

    if (reference?.previewUrl && reference.kind === "video") {
        if (hasCustomLabel) {
            wrapper.className = "mx-0.5 inline-flex h-6 max-w-44 translate-y-[-1px] select-none items-center gap-1 overflow-hidden rounded-[5px] bg-accent-soft pr-1.5 align-middle text-xs font-medium leading-none text-primary ring-1 ring-primary/25";
            const video = document.createElement("video");
            video.src = reference.previewUrl;
            video.muted = true;
            video.preload = "metadata";
            video.draggable = false;
            video.className = "pointer-events-none size-6 shrink-0 rounded-none bg-black object-cover";
            const text = document.createElement("span");
            text.className = "pointer-events-none truncate";
            text.textContent = label;
            wrapper.append(video, text);
            return wrapper;
        }
        wrapper.className = "mx-0.5 inline-flex size-6 translate-y-[-1px] select-none items-center justify-center overflow-hidden rounded-[4px] bg-accent-soft align-middle text-primary ring-1 ring-primary/25";
        const video = document.createElement("video");
        video.src = reference.previewUrl;
        video.muted = true;
        video.preload = "metadata";
        video.draggable = false;
        video.className = "pointer-events-none size-full rounded-none bg-black object-cover";
        wrapper.appendChild(video);
        return wrapper;
    }

    wrapper.className = "mx-0.5 inline-flex h-[22px] max-w-44 translate-y-[-1px] select-none items-center gap-1 rounded-[5px] bg-accent-soft px-1.5 align-middle text-xs font-medium leading-none text-primary ring-1 ring-primary/25";
    const text = document.createElement("span");
    text.className = "pointer-events-none truncate";
    text.textContent = label;
    wrapper.appendChild(text);
    return wrapper;
}

function MentionMenu({
    anchor,
    caretRect,
    references,
    hasReferences,
    activeIndex,
    theme,
    onSelect,
}: {
    anchor: HTMLElement;
    caretRect?: DOMRect | null;
    references: CanvasResourceReference[];
    hasReferences: boolean;
    activeIndex: number;
    theme: (typeof canvasThemes)[keyof typeof canvasThemes];
    onSelect: (reference: CanvasResourceReference) => void;
}) {
    const selectedRef = useRef(false);
    const activeItemRef = useRef<HTMLButtonElement | null>(null);
    const rect = anchor.getBoundingClientRect();
    const boundary = anchor.closest(".ant-modal-content")?.getBoundingClientRect() || { left: 8, top: 8, right: window.innerWidth - 8, bottom: window.innerHeight - 8 };
    const menuWidth = 256;
    const maxMenuHeight = 224;
    const gap = 6;
    const baseLeft = caretRect ? caretRect.left : rect.left;
    const baseTop = caretRect ? caretRect.top : rect.top;
    const baseBottom = caretRect ? caretRect.bottom : rect.bottom;
    const left = clamp(baseLeft, boundary.left + 8, boundary.right - menuWidth - 8);
    const showAbove = baseBottom + gap + maxMenuHeight > boundary.bottom && baseTop - gap - maxMenuHeight >= boundary.top;
    const top = clamp(showAbove ? baseTop - gap - maxMenuHeight : baseBottom + gap, boundary.top + 8, boundary.bottom - maxMenuHeight - 8);

    useEffect(() => {
        activeItemRef.current?.scrollIntoView({ block: "nearest" });
    }, [activeIndex, references]);

    const stopCanvasInteraction = (event: PointerEvent | MouseEvent) => {
        event.stopPropagation();
    };
    const selectReference = (reference: CanvasResourceReference) => {
        if (selectedRef.current) return;
        selectedRef.current = true;
        onSelect(reference);
    };

    return createPortal(
        <div
            data-canvas-resource-mention-menu="true"
            data-canvas-no-zoom
            className="fixed z-[1200] max-h-56 w-64 overflow-y-auto rounded-xl border p-1 shadow-2xl backdrop-blur-md"
            style={{ left, top, background: theme.toolbar.panel, borderColor: theme.toolbar.border, color: theme.node.text }}
            onPointerDown={stopCanvasInteraction}
            onMouseDown={(event) => {
                event.preventDefault();
                stopCanvasInteraction(event);
            }}
            onClick={(event) => event.stopPropagation()}
        >
            {references.length ? (
                references.map((reference, index) => (
                    <button
                        key={reference.id}
                        ref={index === activeIndex ? activeItemRef : undefined}
                        type="button"
                        className="flex w-full min-w-0 items-center gap-2 rounded-lg px-2 py-1.5 text-left text-xs transition"
                        style={{ background: index === activeIndex ? theme.toolbar.activeBg : "transparent", color: index === activeIndex ? theme.toolbar.activeText : theme.node.text }}
                        onPointerDown={(event) => {
                            event.preventDefault();
                            event.stopPropagation();
                            selectReference(reference);
                        }}
                        onClick={(event) => {
                            event.preventDefault();
                            event.stopPropagation();
                            selectReference(reference);
                        }}
                    >
                        <ReferencePreview reference={reference} />
                        <span className="min-w-0 flex-1">
                            <span className="flex items-center gap-1.5 font-medium">
                                <span className="truncate">{reference.label}</span>
                                {reference.defaultLabel && reference.defaultLabel !== reference.label ? <span className="shrink-0 font-mono text-[10px] opacity-55">{reference.defaultLabel}</span> : null}
                            </span>
                            <span className="block truncate opacity-65">{reference.text || reference.title}</span>
                        </span>
                    </button>
                ))
            ) : (
                <div className="px-3 py-4 text-center">
                    <div className="mb-2 flex items-center justify-center gap-2 opacity-55">
                        <ImageIcon className="size-4" />
                        <Video className="size-4" />
                        <FileText className="size-4" />
                    </div>
                    <div className="text-xs font-medium">{hasReferences ? "没有匹配的画布资源" : "画布中暂无可引用资源"}</div>
                    <div className="mt-1 text-[11px] opacity-55">{hasReferences ? "换个关键词继续搜索" : "先生成或上传图片、视频，再输入 @ 引用"}</div>
                </div>
            )}
        </div>,
        document.body,
    );
}

function ReferencePreview({ reference }: { reference: CanvasResourceReference }) {
    if (reference.kind === "image" && reference.previewUrl) return <img src={reference.previewUrl} alt="" className="size-9 rounded-none object-cover" />;
    if (reference.kind === "video" && reference.previewUrl) return <video src={reference.previewUrl} className="size-9 rounded-none bg-black object-cover" muted preload="metadata" />;
    const Icon = reference.kind === "audio" ? Music2 : reference.kind === "video" ? Video : reference.kind === "image" ? ImageIcon : FileText;
    return (
        <span className="grid size-9 shrink-0 place-items-center rounded-md bg-black/10">
            <Icon className="size-4" />
        </span>
    );
}

function filterMentionCandidates(activeReferences: CanvasResourceReference[], mention: MentionState | null, mentionMenuDisabled: boolean) {
    if (!mention || mentionMenuDisabled) return [];
    const query = mention.query.trim().toLowerCase();
    if (!query) return activeReferences;
    return activeReferences.filter((item) => `${item.label} ${item.defaultLabel || ""} ${item.title} ${item.kind} ${item.text || ""}`.toLowerCase().includes(query));
}

function notifyRemovedReferences(activeReferences: CanvasResourceReference[], prevValue: string, nextValue: string, onReferenceRemove?: (reference: CanvasResourceReference) => void) {
    if (!onReferenceRemove) return;
    activeReferences.filter((reference) => hasMentionLabel(prevValue, reference.label) && !hasMentionLabel(nextValue, reference.label)).forEach((reference) => onReferenceRemove(reference));
}

function handleMentionMenuKeyDown(
    event: KeyboardEvent,
    mention: MentionState | null,
    candidates: CanvasResourceReference[],
    activeIndex: number,
    setActiveIndex: React.Dispatch<React.SetStateAction<number>>,
    insertReference: (reference: CanvasResourceReference) => void,
    closeMention: () => void,
) {
    if (!mention || !candidates.length) return false;
    if (event.key === "ArrowDown") {
        event.preventDefault();
        setActiveIndex((index) => (index + 1) % candidates.length);
        return true;
    }
    if (event.key === "ArrowUp") {
        event.preventDefault();
        setActiveIndex((index) => (index - 1 + candidates.length) % candidates.length);
        return true;
    }
    if (event.key === "Enter") {
        event.preventDefault();
        insertReference(candidates[Math.min(activeIndex, candidates.length - 1)]);
        return true;
    }
    if (event.key === "Escape") {
        event.preventDefault();
        closeMention();
        return true;
    }
    return false;
}

function ensureCaretVisible(editor: HTMLElement | null) {
    if (!editor) return;
    const selection = window.getSelection();
    if (!selection?.rangeCount) return;
    const range = selection.getRangeAt(0);
    if (!editor.contains(range.startContainer) && range.startContainer !== editor) return;
    const editorRect = editor.getBoundingClientRect();
    let caretRect = range.getBoundingClientRect();
    if (caretRect.height === 0 && caretRect.top === 0) {
        const probe = range.startContainer === editor ? editor.childNodes[range.startOffset] || editor.childNodes[range.startOffset - 1] : range.startContainer;
        if (probe instanceof Element) caretRect = probe.getBoundingClientRect();
    }
    if (caretRect.height === 0 && caretRect.top === 0) return;
    if (caretRect.bottom > editorRect.bottom - 4) {
        editor.scrollTop += caretRect.bottom - editorRect.bottom + 8;
    } else if (caretRect.top < editorRect.top + 4) {
        editor.scrollTop -= editorRect.top - caretRect.top + 8;
    }
}

function assignForwardedRef<T>(ref: React.ForwardedRef<T>, value: T | null) {
    if (typeof ref === "function") ref(value);
    else if (ref) ref.current = value;
}

function clamp(value: number, min: number, max: number) {
    if (max < min) return min;
    return Math.min(Math.max(value, min), max);
}
