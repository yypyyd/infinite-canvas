export type MentionToken = { type: "text"; value: string } | { type: "mention"; label: string };

export type ActiveMentionMatch = {
    start: number;
    end: number;
    query: string;
};

export type DomSelectionOffsets = {
    start: number;
    end: number;
    direction: "forward" | "backward";
};

const ZERO_WIDTH_PATTERN = /[\u200B\uFEFF]/g;
const MENTION_QUERY_PATTERN = /@([^\s@,，。；;：:！!？?（）()【】\[\]「」『』、]*)$/;
const BLOCK_TAGS = new Set(["DIV", "P", "LI"]);

export function escapeRegExp(value: string) {
    return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

export function sortMentionLabels(labels: string[]) {
    return Array.from(new Set(labels.filter(Boolean))).sort((a, b) => b.length - a.length);
}

export function buildMentionLabelPattern(labels: string[], flags = "g") {
    const sorted = sortMentionLabels(labels);
    if (!sorted.length) return null;
    const body = sorted.map((label) => (/\d$/.test(label) ? `${escapeRegExp(label)}(?!\\d)` : escapeRegExp(label))).join("|");
    return new RegExp(`(${body})`, flags);
}

export function tokenizeMentionValue(value: string, labels: string[]): MentionToken[] {
    if (!value) return [];
    const sorted = sortMentionLabels(labels);
    if (!sorted.length) return [{ type: "text", value }];
    const pattern = buildMentionLabelPattern(sorted, "g");
    if (!pattern) return [{ type: "text", value }];

    const tokens: MentionToken[] = [];
    let lastIndex = 0;
    for (const match of value.matchAll(pattern)) {
        if (match.index === undefined) continue;
        if (match.index > lastIndex) tokens.push({ type: "text", value: value.slice(lastIndex, match.index) });
        tokens.push({ type: "mention", label: match[0] });
        lastIndex = match.index + match[0].length;
    }
    if (lastIndex < value.length) tokens.push({ type: "text", value: value.slice(lastIndex) });
    return tokens;
}

export function hasMentionLabel(value: string, label: string) {
    if (!value || !label) return false;
    const pattern = buildMentionLabelPattern([label], "");
    return Boolean(pattern && pattern.test(value));
}

export function removeMentionLabel(value: string, label: string) {
    if (!value || !label) return value;
    const suffix = /\d$/.test(label) ? "(?!\\d)" : "";
    return value
        .replace(new RegExp(`(^|\\s)${escapeRegExp(label)}${suffix}(?=\\s|$)`, "g"), "$1")
        .replace(new RegExp(`${escapeRegExp(label)}${suffix}`, "g"), "")
        .replace(/ {2,}/g, " ")
        .trimStart();
}

export function findActiveMentionInSegment(segment: string, segmentStartOffset = 0, labels: string[] = []): ActiveMentionMatch | null {
    const match = MENTION_QUERY_PATTERN.exec(segment);
    if (!match) return null;
    const query = match[1];
    if (query && labels.length) {
        const tokens = tokenizeMentionValue(query, labels);
        if (tokens.length > 1 && tokens[0].type === "mention") {
            const rest = query.slice(tokens[0].label.length);
            if (rest && !/^\d+$/.test(rest)) return null;
        }
    }
    const end = segmentStartOffset + segment.length;
    const start = end - query.length - 1;
    return { start, end, query };
}

export function findActiveMentionInPlainText(value: string, cursor: number, labels: string[]): ActiveMentionMatch | null {
    const clamped = Math.max(0, Math.min(cursor, value.length));
    const prefix = value.slice(0, clamped);
    const lastNewline = prefix.lastIndexOf("\n");
    const lineStart = lastNewline >= 0 ? lastNewline + 1 : 0;
    const linePrefix = prefix.slice(lineStart);
    const tokens = tokenizeMentionValue(linePrefix, labels);
    let segmentStart = lineStart;
    let trailingText = "";
    for (const token of tokens) {
        if (token.type === "mention") {
            segmentStart += token.label.length;
            trailingText = "";
        } else {
            trailingText += token.value;
        }
    }
    if (trailingText) segmentStart = clamped - trailingText.length;
    return findActiveMentionInSegment(trailingText, segmentStart, labels);
}

export function replaceTextRange(value: string, start: number, end: number, replacement: string) {
    const safeStart = Math.max(0, Math.min(start, value.length));
    const safeEnd = Math.max(safeStart, Math.min(end, value.length));
    const next = `${value.slice(0, safeStart)}${replacement}${value.slice(safeEnd)}`;
    return { next, caret: safeStart + replacement.length };
}

export function removeAdjacentMentionLabel(value: string, cursor: number, labels: string[], key: "Backspace" | "Delete") {
    const sorted = sortMentionLabels(labels);
    if (!sorted.length) return null;
    const tokens = tokenizeMentionValue(value, sorted);
    let offset = 0;
    for (const token of tokens) {
        const length = token.type === "mention" ? token.label.length : token.value.length;
        const start = offset;
        const end = offset + length;
        offset = end;
        if (token.type !== "mention") continue;
        if (key === "Backspace" && (cursor === end || (cursor === end + 1 && value[end] === " "))) {
            return replaceTextRange(value, start, cursor, "");
        }
        if (key === "Delete" && (cursor === start || (cursor === start - 1 && value[start - 1] === " "))) {
            const deleteEnd = value[end] === " " ? end + 1 : end;
            return replaceTextRange(value, start, deleteEnd, "");
        }
    }
    return null;
}

export function normalizePastedText(raw: string) {
    return raw.replace(/\r\n?/g, "\n");
}

function cleanTextData(text: string | null | undefined) {
    return (text || "").replace(ZERO_WIDTH_PATTERN, "");
}

function isElementNode(node: Node): node is HTMLElement {
    return node.nodeType === 1;
}

function isTextNode(node: Node): node is Text {
    return node.nodeType === 3;
}

function isTrailingBreakElement(node: Node): node is HTMLBRElement {
    return isElementNode(node) && node.tagName === "BR" && node.dataset.trailingBreak === "true";
}

function isBareEmptyBreak(root: Node, node: Node) {
    if (!isElementNode(node) || node.tagName !== "BR") return false;
    if (node.dataset.lineBreak === "true" || node.dataset.trailingBreak === "true") return false;
    const siblings = Array.from(root.childNodes).filter((child) => !(isTextNode(child) && cleanTextData(child.data) === ""));
    return siblings.length === 1 && siblings[0] === node;
}

export function serializeMentionDom(root: Node): string {
    const children = Array.from(root.childNodes);
    let result = "";
    children.forEach((child, index) => {
        if (isTextNode(child)) {
            result += cleanTextData(child.data);
            return;
        }
        if (!isElementNode(child)) return;
        const mentionLabel = child.dataset.mentionLabel;
        if (mentionLabel) {
            result += mentionLabel;
            return;
        }
        if (child.tagName === "BR") {
            if (isTrailingBreakElement(child) || isBareEmptyBreak(root, child)) return;
            result += "\n";
            return;
        }
        if (BLOCK_TAGS.has(child.tagName)) {
            if (index > 0 && !result.endsWith("\n")) result += "\n";
            const inner = serializeMentionDom(child);
            if (inner) result += inner;
            else if (index < children.length - 1 || child.querySelector("br[data-line-break='true']")) result += "\n";
            return;
        }
        result += serializeMentionDom(child);
    });
    return result;
}

function serializedNodeLength(root: Node, node: Node): number {
    if (isTextNode(node)) return cleanTextData(node.data).length;
    if (!isElementNode(node)) return 0;
    if (node.dataset.mentionLabel) return node.dataset.mentionLabel.length;
    if (node.tagName === "BR") {
        if (isTrailingBreakElement(node) || isBareEmptyBreak(root, node)) return 0;
        return 1;
    }
    return serializeMentionDom(node).length;
}

export function renderMentionDom(editor: HTMLElement, value: string, labels: string[], createChip: (label: string) => HTMLElement) {
    const doc = editor.ownerDocument;
    const fragment = doc.createDocumentFragment();
    const lines = value.split("\n");
    lines.forEach((line, lineIndex) => {
        const tokens = tokenizeMentionValue(line, labels);
        for (const token of tokens) {
            if (token.type === "mention") {
                fragment.appendChild(createChip(token.label));
            } else if (token.value) {
                fragment.appendChild(doc.createTextNode(token.value));
            }
        }
        if (lineIndex < lines.length - 1) {
            const br = doc.createElement("br");
            br.dataset.lineBreak = "true";
            fragment.appendChild(br);
        }
    });
    if (value.endsWith("\n")) {
        const sentinel = doc.createElement("br");
        sentinel.dataset.trailingBreak = "true";
        fragment.appendChild(sentinel);
    }
    editor.replaceChildren(fragment);
}

export function normalizeTrailingLineBreak(editor: HTMLElement) {
    const doc = editor.ownerDocument;
    const children = Array.from(editor.childNodes);
    const meaningful = children.filter((child) => {
        if (isTrailingBreakElement(child)) return false;
        if (isTextNode(child) && cleanTextData(child.data) === "") return false;
        return true;
    });

    if (meaningful.length === 1 && isBareEmptyBreak(editor, meaningful[0])) {
        editor.replaceChildren();
        return;
    }

    const lastMeaningful = meaningful[meaningful.length - 1];
    const needsTrailingBreak = Boolean(lastMeaningful && isElementNode(lastMeaningful) && lastMeaningful.tagName === "BR");
    const existingSentinels = children.filter(isTrailingBreakElement);

    if (needsTrailingBreak) {
        if (existingSentinels.length === 1 && editor.lastChild === existingSentinels[0]) return;
        existingSentinels.forEach((node) => node.remove());
        const sentinel = doc.createElement("br");
        sentinel.dataset.trailingBreak = "true";
        editor.appendChild(sentinel);
    } else if (existingSentinels.length) {
        existingSentinels.forEach((node) => node.remove());
    }
}

function offsetFromDomPoint(editor: HTMLElement, container: Node, offset: number): number | null {
    if (!editor.contains(container) && container !== editor) return null;

    let current: Node | null = container;
    while (current && current !== editor) {
        if (isElementNode(current) && current.dataset.mentionLabel) {
            const parent = current.parentNode;
            if (!parent) break;
            const childIndex = Array.from(parent.childNodes).indexOf(current as ChildNode);
            return offsetFromDomPoint(editor, parent, offset > 0 ? childIndex + 1 : childIndex);
        }
        current = current.parentNode;
    }

    let total = 0;
    let found = false;

    function walk(node: Node) {
        if (found) return;
        if (node === container) {
            if (isTextNode(node)) {
                total += cleanTextData(node.data.slice(0, offset)).length;
                found = true;
                return;
            }
            const limit = Math.min(offset, node.childNodes.length);
            for (let index = 0; index < limit; index += 1) {
                const child = node.childNodes[index];
                if (isElementNode(child) && BLOCK_TAGS.has(child.tagName) && index > 0) total += 1;
                total += serializedNodeLength(node, child);
            }
            found = true;
            return;
        }

        if (isTextNode(node)) {
            total += cleanTextData(node.data).length;
            return;
        }
        if (!isElementNode(node)) return;
        if (node.dataset.mentionLabel) {
            total += node.dataset.mentionLabel.length;
            return;
        }
        if (node.tagName === "BR") {
            if (!isTrailingBreakElement(node) && !isBareEmptyBreak(node.parentNode || editor, node)) total += 1;
            return;
        }

        const children = Array.from(node.childNodes);
        for (let index = 0; index < children.length; index += 1) {
            const child = children[index];
            if (isElementNode(child) && BLOCK_TAGS.has(child.tagName) && index > 0) total += 1;
            walk(child);
            if (found) return;
        }
    }

    walk(editor);
    return found ? total : null;
}

export function getDomSelectionOffsets(editor: HTMLElement): DomSelectionOffsets | null {
    const selection = editor.ownerDocument.defaultView?.getSelection();
    if (!selection || !selection.rangeCount || !selection.anchorNode || !selection.focusNode) return null;
    const anchor = offsetFromDomPoint(editor, selection.anchorNode, selection.anchorOffset);
    const focus = offsetFromDomPoint(editor, selection.focusNode, selection.focusOffset);
    if (anchor === null || focus === null) return null;
    return anchor <= focus ? { start: anchor, end: focus, direction: "forward" } : { start: focus, end: anchor, direction: "backward" };
}

function domPointFromOffset(editor: HTMLElement, targetOffset: number): { node: Node; offset: number } {
    const target = Math.max(0, targetOffset);
    let pos = 0;
    const children = Array.from(editor.childNodes);

    for (let index = 0; index < children.length; index += 1) {
        const child = children[index];
        if (isTrailingBreakElement(child)) {
            return { node: editor, offset: index };
        }
        if (isTextNode(child)) {
            const raw = child.data;
            let cleanPos = 0;
            for (let rawIndex = 0; rawIndex < raw.length; rawIndex += 1) {
                if (pos + cleanPos === target) return { node: child, offset: rawIndex };
                if (raw[rawIndex] !== "\u200B" && raw[rawIndex] !== "\uFEFF") cleanPos += 1;
            }
            if (pos + cleanPos >= target) return { node: child, offset: raw.length };
            pos += cleanPos;
            continue;
        }
        if (isElementNode(child)) {
            if (child.dataset.mentionLabel) {
                const len = child.dataset.mentionLabel.length;
                if (target <= pos) return { node: editor, offset: index };
                if (target < pos + len) return { node: editor, offset: index + 1 };
                pos += len;
                continue;
            }
            if (child.tagName === "BR") {
                if (isBareEmptyBreak(editor, child)) continue;
                if (target <= pos) return { node: editor, offset: index };
                pos += 1;
                continue;
            }
            const len = serializedNodeLength(editor, child);
            if (target <= pos) return { node: editor, offset: index };
            pos += len;
        }
    }

    const sentinelIndex = children.findIndex(isTrailingBreakElement);
    return { node: editor, offset: sentinelIndex >= 0 ? sentinelIndex : children.length };
}

export function setDomSelectionOffsets(editor: HTMLElement, start: number, end = start, direction: "forward" | "backward" = "forward") {
    const selection = editor.ownerDocument.defaultView?.getSelection();
    if (!selection) return;
    const startPoint = domPointFromOffset(editor, start);
    const endPoint = domPointFromOffset(editor, end);
    if (direction === "backward" && typeof selection.setBaseAndExtent === "function") {
        selection.setBaseAndExtent(endPoint.node, endPoint.offset, startPoint.node, startPoint.offset);
        return;
    }
    const range = editor.ownerDocument.createRange();
    range.setStart(startPoint.node, startPoint.offset);
    range.setEnd(endPoint.node, endPoint.offset);
    selection.removeAllRanges();
    selection.addRange(range);
}

export function findActiveMentionInEditor(editor: HTMLElement, labels: string[] = []): (ActiveMentionMatch & { caretRect: DOMRect | null }) | null {
    const selection = editor.ownerDocument.defaultView?.getSelection();
    if (!selection || !selection.rangeCount || !selection.isCollapsed) return null;
    const range = selection.getRangeAt(0);
    if (!editor.contains(range.startContainer) && range.startContainer !== editor) return null;
    const caretOffset = offsetFromDomPoint(editor, range.startContainer, range.startOffset);
    if (caretOffset === null) return null;

    let segment = "";
    let segmentStart = 0;
    let pos = 0;
    let reached = false;

    function walk(node: Node) {
        if (reached) return;
        if (node === range.startContainer) {
            if (isTextNode(node)) {
                const slice = cleanTextData(node.data.slice(0, range.startOffset));
                segment += slice;
                pos += slice.length;
                reached = true;
                return;
            }
            const limit = Math.min(range.startOffset, node.childNodes.length);
            for (let index = 0; index < limit; index += 1) {
                consume(node.childNodes[index], node);
            }
            reached = true;
            return;
        }
        if (isTextNode(node)) {
            const text = cleanTextData(node.data);
            segment += text;
            pos += text.length;
            return;
        }
        if (!isElementNode(node)) return;
        if (node.dataset.mentionLabel) {
            pos += node.dataset.mentionLabel.length;
            segment = "";
            segmentStart = pos;
            return;
        }
        if (node.tagName === "BR") {
            if (!isTrailingBreakElement(node) && !isBareEmptyBreak(node.parentNode || editor, node)) {
                pos += 1;
                segment = "";
                segmentStart = pos;
            }
            return;
        }
        for (const child of Array.from(node.childNodes)) {
            walk(child);
            if (reached) return;
        }
    }

    function consume(child: Node, parent: Node) {
        if (isTextNode(child)) {
            const text = cleanTextData(child.data);
            segment += text;
            pos += text.length;
            return;
        }
        if (!isElementNode(child)) return;
        if (child.dataset.mentionLabel) {
            pos += child.dataset.mentionLabel.length;
            segment = "";
            segmentStart = pos;
            return;
        }
        if (child.tagName === "BR") {
            if (!isTrailingBreakElement(child) && !isBareEmptyBreak(parent, child)) {
                pos += 1;
                segment = "";
                segmentStart = pos;
            }
            return;
        }
        for (const nested of Array.from(child.childNodes)) consume(nested, child);
    }

    walk(editor);
    const match = findActiveMentionInSegment(segment, segmentStart, labels);
    if (!match) return null;
    const rect = range.getBoundingClientRect();
    return { ...match, caretRect: rect.height > 0 || rect.width > 0 ? rect : null };
}

export function findAdjacentMentionChip(editor: HTMLElement, key: "Backspace" | "Delete"): HTMLElement | null {
    const selection = editor.ownerDocument.defaultView?.getSelection();
    if (!selection || !selection.rangeCount || !selection.isCollapsed) return null;
    const range = selection.getRangeAt(0);
    if (!editor.contains(range.startContainer) && range.startContainer !== editor) return null;

    const backward = key === "Backspace";
    let candidate: Node | null = null;

    if (isTextNode(range.startContainer)) {
        const text = cleanTextData(range.startContainer.data);
        if (backward && range.startOffset > 0) return null;
        if (!backward && range.startOffset < range.startContainer.data.length) return null;
        if (!text && range.startContainer.parentNode) {
            candidate = backward ? range.startContainer.previousSibling : range.startContainer.nextSibling;
        } else {
            candidate = backward ? range.startContainer.previousSibling : range.startContainer.nextSibling;
        }
    } else if (isElementNode(range.startContainer)) {
        const children = range.startContainer.childNodes;
        candidate = backward ? children[range.startOffset - 1] || null : children[range.startOffset] || null;
    }

    while (candidate && isTextNode(candidate) && cleanTextData(candidate.data) === "") {
        candidate = backward ? candidate.previousSibling : candidate.nextSibling;
    }

    return candidate && isElementNode(candidate) && candidate.dataset.mentionLabel ? candidate : null;
}
