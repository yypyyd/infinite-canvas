// 画布布局工具：自动落位避让、可视安全区（扣除助手面板/顶栏/底部工具栏）、镜头适配与动画时长。

export type LayoutRect = { x: number; y: number; width: number; height: number };
export type LayoutPoint = { x: number; y: number };
export type LayoutViewport = { x: number; y: number; k: number };
export type SafeArea = { left: number; top: number; right: number; bottom: number };
export type SlotDirection = "right" | "down" | "left" | "up";
export type SafeAreaInsets = { left?: number; top?: number; right?: number; bottom?: number };
export type ArrangeMode = "horizontal" | "vertical" | "grid" | "flow";

export type AgentLayoutNode = LayoutRect & {
    id: string;
    type: string;
    runId?: string;
    sourceNodeIds?: string[];
    isComposed?: boolean;
    model?: string;
};

export type FlowLayoutEdge = { fromNodeId: string; toNodeId: string };

export const CANVAS_TOP_BAR_HEIGHT = 64;
export const CANVAS_BOTTOM_TOOLBAR_HEIGHT = 80;
/** 跟随助手时顶部“正在跟随”提示条（top-20 + 文字行高）占用的高度，镜头适配时一并避开。 */
export const CANVAS_FOLLOW_BANNER_BOTTOM = 112;
export const DEFAULT_SLOT_GAP = 32;
const MIN_SAFE_WIDTH = 240;
const MIN_SAFE_HEIGHT = 200;

/** 两个矩形是否有面积重叠（贴边不算）。 */
export function rectsOverlap(a: LayoutRect, b: LayoutRect): boolean {
    return a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;
}

/** 沿指定方向逐步越过碰到的节点，直到与所有障碍都不重叠，返回左上角坐标。 */
export function findFreeSlot(rect: LayoutRect, obstacles: LayoutRect[], direction: SlotDirection = "right", gap = DEFAULT_SLOT_GAP): LayoutPoint {
    const current = { ...rect };
    // 非负间距下，每次前进都永久越过至少一个障碍。
    for (let step = 0; step < obstacles.length; step += 1) {
        const hit = obstacles.find((obstacle) => rectsOverlap(current, obstacle));
        if (!hit) break;
        if (direction === "right") current.x = hit.x + hit.width + gap;
        else if (direction === "left") current.x = hit.x - gap - current.width;
        else if (direction === "down") current.y = hit.y + hit.height + gap;
        else current.y = hit.y - gap - current.height;
    }
    return { x: current.x, y: current.y };
}

/** 各列取最大宽度、各行取最大高度，前缀和给出每个格子的偏移。 */
export function arrangeRects(rects: LayoutRect[], mode: "horizontal" | "vertical" | "grid", gap: number) {
    if (!rects.length) return [];
    const columns = mode === "grid" ? Math.ceil(Math.sqrt(rects.length)) : mode === "vertical" ? 1 : rects.length;
    const widths = Array<number>(columns).fill(0);
    const heights = Array<number>(Math.ceil(rects.length / columns)).fill(0);
    let left = Infinity,
        top = Infinity;
    rects.forEach(({ x, y, width, height }, i) => {
        left = Math.min(left, x);
        top = Math.min(top, y);
        widths[i % columns] = Math.max(widths[i % columns], width);
        const row = Math.floor(i / columns);
        heights[row] = Math.max(heights[row], height);
    });
    function offsets(sizes: number[]) {
        let offset = 0;
        return sizes.map((size) => {
            const start = offset;
            offset = offset + size + gap;
            return start;
        });
    }
    const xs = offsets(widths),
        ys = offsets(heights);
    return rects.map((rect, i) => ({ ...rect, x: mode === "vertical" ? left : left + xs[i % columns], y: mode === "horizontal" ? top : top + ys[Math.floor(i / columns)] }));
}

/** 一组矩形的外包框；为空时返回 null。 */
export function boundsOfRects(rects: LayoutRect[]): LayoutRect | null {
    if (!rects.length) return null;
    const left = Math.min(...rects.map((rect) => rect.x));
    const top = Math.min(...rects.map((rect) => rect.y));
    const right = Math.max(...rects.map((rect) => rect.x + rect.width));
    const bottom = Math.max(...rects.map((rect) => rect.y + rect.height));
    return { x: left, y: top, width: right - left, height: bottom - top };
}

/** 画布容器内真正可见、不被浮层遮挡的区域（容器坐标）。空间不足时退回整个容器。 */
export function computeSafeArea(width: number, height: number, insets: SafeAreaInsets = {}): SafeArea {
    let left = Math.max(0, insets.left || 0);
    let right = width - Math.max(0, insets.right || 0);
    let top = Math.max(0, insets.top || 0);
    let bottom = height - Math.max(0, insets.bottom || 0);
    if (right - left < MIN_SAFE_WIDTH) {
        left = 0;
        right = width;
    }
    if (bottom - top < MIN_SAFE_HEIGHT) {
        top = 0;
        bottom = height;
    }
    return { left, top, right, bottom };
}

export function safeAreaCenter(area: SafeArea): LayoutPoint {
    return { x: (area.left + area.right) / 2, y: (area.top + area.bottom) / 2 };
}

/** 外包框在安全区居中，最小缩放限制可能导致超大画布超出安全区。 */
export function fitRectInSafeArea(bounds: LayoutRect, area: SafeArea, options: { minScale?: number; maxScale?: number } = {}): LayoutViewport {
    const width = Math.max(1, area.right - area.left);
    const height = Math.max(1, area.bottom - area.top);
    const padding = Math.min(96, width * 0.08, height * 0.08);
    const minScale = options.minScale ?? 0.2;
    const maxScale = options.maxScale ?? 1;
    const fit = Math.min((width - padding * 2) / Math.max(1, bounds.width), (height - padding * 2) / Math.max(1, bounds.height));
    const k = Math.min(maxScale, Math.max(minScale, fit));
    const center = safeAreaCenter(area);
    return { x: center.x - (bounds.x + bounds.width / 2) * k, y: center.y - (bounds.y + bounds.height / 2) * k, k };
}

/** 镜头动画时长按屏幕位移与缩放变化在 200–600ms 之间伸缩。 */
export function viewportAnimationDuration(from: LayoutViewport, to: LayoutViewport, area: SafeArea): number {
    const span = Math.max(1, area.right - area.left, area.bottom - area.top);
    const center = safeAreaCenter(area);
    const worldX = (center.x - from.x) / from.k;
    const worldY = (center.y - from.y) / from.k;
    const movedX = worldX * to.k + to.x - center.x;
    const movedY = worldY * to.k + to.y - center.y;
    const zoom = Math.abs(Math.log(Math.max(1e-6, to.k) / Math.max(1e-6, from.k))) * span * 0.5;
    const ratio = Math.min(1, (Math.hypot(movedX, movedY) + zoom) / span);
    return Math.round(200 + 400 * (Number.isFinite(ratio) ? ratio : 1));
}

export function easeOutCubic(progress: number): number {
    const t = Math.min(1, Math.max(0, progress));
    return 1 - Math.pow(1 - t, 3);
}

export function interpolatePoint(from: LayoutPoint, to: LayoutPoint, progress: number): LayoutPoint {
    return { x: from.x + (to.x - from.x) * progress, y: from.y + (to.y - from.y) * progress };
}

export function prefersReducedMotion(): boolean {
    return typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

/** 画布顶部被遮挡的高度：顶栏，跟随助手时还要加上跟随提示条。 */
export function canvasTopInset(following: boolean): number {
    return following ? Math.max(CANVAS_TOP_BAR_HEIGHT, CANVAS_FOLLOW_BANNER_BOTTOM) : CANVAS_TOP_BAR_HEIGHT;
}

/** 按数量与单张卡片宽高比选择紧凑的二维网格列数，避免 4 张图拉成 1×4 长条。 */
export function gridColumnsForCount(count: number, itemWidth: number, itemHeight: number): number {
    if (count <= 1) return 1;
    if (count === 2) return itemHeight >= itemWidth ? 2 : 1;
    if (count === 3) return itemHeight > itemWidth * 1.1 ? 3 : 2;
    if (count === 4) return 2;
    if (count <= 9) return 3;
    return Math.ceil(Math.sqrt(count));
}

/** 无明确列锚点时的二维平衡落位：已有内容偏宽时向下开新行，偏高时向右展开。 */
export function findBalancedFreeSlot(rect: LayoutRect, obstacles: LayoutRect[], gap = DEFAULT_SLOT_GAP): LayoutPoint {
    if (!obstacles.some((obstacle) => rectsOverlap(rect, obstacle))) {
        return { x: rect.x, y: rect.y };
    }
    const bounds = boundsOfRects(obstacles);
    const direction: SlotDirection = bounds && bounds.width > bounds.height * 1.1 ? "down" : "right";
    return findFreeSlot(rect, obstacles, direction, gap);
}

/**
 * 智能体生成媒体的二维泳道落位：
 * - 不同阶段从左到右分列，同阶段同轮兄弟节点纵向向下对齐（绝不一路向右堆叠）；
 * - 音频节点默认落在上游或当前运行下方独立行，不抢占视频列；
 * - 抽帧节点紧贴来源视频下方，续拍视频沿同一视频列纵向接续；
 * - 最终成片落在所有入片素材右侧并垂直居中。
 */
export function computeAgentMediaOrigin({
    type,
    model,
    isComposed,
    runId,
    sourceNodeIds,
    blockWidth,
    blockHeight,
    nodes,
    viewportCenter,
    columnGap = 96,
    rowGap = 36,
}: {
    type: "image" | "video" | "audio";
    model?: string;
    isComposed?: boolean;
    runId?: string;
    sourceNodeIds: string[];
    blockWidth: number;
    blockHeight: number;
    nodes: AgentLayoutNode[];
    viewportCenter: LayoutPoint;
    columnGap?: number;
    rowGap?: number;
}): LayoutPoint {
    const obstacles: LayoutRect[] = nodes;
    const sourceSet = new Set(sourceNodeIds);
    const sources = nodes.filter((node) => sourceSet.has(node.id));
    const runNodes = runId ? nodes.filter((node) => node.runId === runId) : [];
    const fallbackRect: LayoutRect = {
        x: viewportCenter.x - blockWidth / 2,
        y: viewportCenter.y - blockHeight / 2,
        width: blockWidth,
        height: blockHeight,
    };

    if (isComposed || model === "ffmpeg-compose") {
        const anchors = sources.length ? sources : runNodes;
        if (!anchors.length) return findBalancedFreeSlot(fallbackRect, obstacles, rowGap);
        const x = Math.max(...anchors.map((node) => node.x + node.width)) + columnGap;
        const minY = Math.min(...anchors.map((node) => node.y));
        const maxBottom = Math.max(...anchors.map((node) => node.y + node.height));
        const y = (minY + maxBottom) / 2 - blockHeight / 2;
        return findFreeSlot({ x, y, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
    }

    if (type === "audio") {
        const runAudios = runNodes.filter((node) => node.type === "audio");
        if (runAudios.length) {
            const baseX = runAudios[0].x;
            const baseY = runAudios[0].y;
            const slot = findFreeSlot({ x: baseX, y: baseY, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
            if (slot.y - baseY > 5 * (blockHeight + rowGap)) {
                const nextX = Math.max(...runAudios.map((node) => node.x + node.width)) + rowGap;
                return findFreeSlot({ x: nextX, y: baseY, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
            }
            return slot;
        }
        const anchors = sources.length ? sources : runNodes;
        if (!anchors.length) return findBalancedFreeSlot(fallbackRect, obstacles, rowGap);
        const x = Math.min(...anchors.map((node) => node.x));
        const y = Math.max(...anchors.map((node) => node.y + node.height)) + rowGap + 12;
        return findFreeSlot({ x, y, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
    }

    if (model === "frame-extract" && sources.length) {
        const source = sources[0];
        return findFreeSlot({ x: source.x, y: source.y + source.height + rowGap, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
    }

    if (type === "video") {
        const runVideos = runNodes.filter((node) => node.type === "video" && !node.isComposed);
        if (runVideos.length) {
            const colX = runVideos[0].x;
            const farRightSource = sources.some((source) => source.x + source.width > colX + blockWidth + columnGap);
            const x = farRightSource ? Math.max(...sources.map((node) => node.x + node.width)) + columnGap : colX;
            const sameColSources = sources.filter((source) => Math.abs(source.x - x) < Math.max(blockWidth, source.width) * 0.6);
            const y = sameColSources.length ? Math.max(...sameColSources.map((node) => node.y + node.height)) + rowGap : sources.length ? Math.min(...sources.map((node) => node.y)) : runVideos[0].y;
            return findFreeSlot({ x, y, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
        }
        const anchors = sources.length ? sources : runNodes;
        if (!anchors.length) return findBalancedFreeSlot(fallbackRect, obstacles, rowGap);
        const x = Math.max(...anchors.map((node) => node.x + node.width)) + columnGap;
        const y = Math.min(...anchors.map((node) => node.y));
        return findFreeSlot({ x, y, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
    }

    // 图片：有上游引用时落到上游右侧列并同列向下叠放；无上游引用时与同轮设定图纵向对齐并在超长时自动换列。
    if (sources.length) {
        const minRight = Math.max(...sources.map((node) => node.x + node.width));
        const preferredX = minRight + columnGap;
        const sibling = runNodes.find((node) => node.type === "image" && node.model !== "frame-extract" && (node.sourceNodeIds?.length || 0) > 0 && node.x >= minRight + 40 && Math.abs(node.x - preferredX) <= 240);
        const x = sibling ? sibling.x : preferredX;
        const y = Math.min(...sources.map((node) => node.y));
        return findFreeSlot({ x, y, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
    }

    const runRootImages = runNodes.filter((node) => node.type === "image" && node.model !== "frame-extract" && (node.sourceNodeIds?.length || 0) === 0);
    if (runRootImages.length) {
        const baseX = runRootImages[0].x;
        const baseY = runRootImages[0].y;
        const maxColSpan = Math.max(1500, blockHeight * 3 + rowGap * 2);
        const slot = findFreeSlot({ x: baseX, y: baseY, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
        if (slot.y + blockHeight - baseY > maxColSpan) {
            const nextX = Math.max(...runRootImages.map((node) => node.x + node.width)) + rowGap;
            return findFreeSlot({ x: nextX, y: baseY, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
        }
        return slot;
    }

    if (runNodes.length) {
        const x = Math.max(...runNodes.map((node) => node.x + node.width)) + columnGap;
        const y = Math.min(...runNodes.map((node) => node.y));
        return findFreeSlot({ x, y, width: blockWidth, height: blockHeight }, obstacles, "down", rowGap);
    }

    return findBalancedFreeSlot(fallbackRect, obstacles, rowGap);
}

/** 占位节点加载真实尺寸变大后，顺移与之重叠的下方同列节点（或右侧邻列），保持左上角不跳动且零重叠。 */
export function resolveVerticalResizeOverlaps<T extends { id: string; position: LayoutPoint; width: number; height: number }>(resizedId: string, nodes: T[], gap = DEFAULT_SLOT_GAP): T[] {
    const rects = new Map<string, LayoutRect>(nodes.map((node) => [node.id, { x: node.position.x, y: node.position.y, width: node.width, height: node.height }]));
    const primary = rects.get(resizedId);
    if (!primary) return nodes;

    // 若上方已有节点重叠，先让自身下移避让上方节点。
    const above = nodes.filter((node) => node.id !== resizedId && node.position.y < primary.y - 1).map((node) => rects.get(node.id)!);
    if (above.some((other) => rectsOverlap(primary, other))) {
        const cleared = findFreeSlot(primary, above, "down", gap);
        primary.x = cleared.x;
        primary.y = cleared.y;
    }

    const queue = [resizedId];
    const maxPasses = Math.max(nodes.length * 3, 12);
    let passes = 0;
    while (queue.length && passes < maxPasses) {
        passes += 1;
        const blockerId = queue.shift()!;
        const blocker = rects.get(blockerId)!;
        for (const node of nodes) {
            if (node.id === blockerId || node.id === resizedId) continue;
            const candidate = rects.get(node.id)!;
            if (!rectsOverlap(blocker, candidate)) continue;
            if (candidate.x >= blocker.x + blocker.width * 0.5 && candidate.y < blocker.y + blocker.height) {
                candidate.x = blocker.x + blocker.width + gap;
            } else {
                candidate.y = blocker.y + blocker.height + gap;
            }
            if (!queue.includes(node.id)) queue.push(node.id);
        }
    }

    let changed = false;
    const next = nodes.map((node) => {
        const rect = rects.get(node.id)!;
        if (rect.x === node.position.x && rect.y === node.position.y) return node;
        changed = true;
        return { ...node, position: { x: rect.x, y: rect.y } };
    });
    return changed ? next : nodes;
}

/** 按连线拓扑分层从左到右分列、同层纵向对齐排布工作流节点；终态成片列自动居中，超长叶列自动二维折行。 */
export function arrangeFlowRects(items: AgentLayoutNode[], edges: FlowLayoutEdge[], gap: number): LayoutRect[] {
    if (!items.length) return [];
    const colGap = Math.max(gap, 80);
    const byId = new Map(items.map((item, index) => [item.id, { item, index }]));
    const parents = new Map<string, string[]>(items.map((item) => [item.id, []]));
    const children = new Map<string, string[]>(items.map((item) => [item.id, []]));
    for (const edge of edges) {
        if (edge.fromNodeId === edge.toNodeId || !byId.has(edge.fromNodeId) || !byId.has(edge.toNodeId)) continue;
        parents.get(edge.toNodeId)!.push(edge.fromNodeId);
        children.get(edge.fromNodeId)!.push(edge.toNodeId);
    }

    const depthCache = new Map<string, number>();
    const visiting = new Set<string>();
    const depthOf = (id: string): number => {
        const cached = depthCache.get(id);
        if (cached !== undefined) return cached;
        if (visiting.has(id)) return 0;
        visiting.add(id);
        const list = parents.get(id) || [];
        const depth = list.length ? Math.max(...list.map(depthOf)) + 1 : 0;
        visiting.delete(id);
        depthCache.set(id, depth);
        return depth;
    };
    items.forEach((item) => depthOf(item.id));

    // 若第 0 列同时存在孤立剧本/配置节点与起点素材节点，把起点素材自动推到第 1 列，剧本自然居左领跑。
    const hasIsolatedRootText = items.some((item) => depthOf(item.id) === 0 && (item.type === "text" || item.type === "config") && (children.get(item.id)?.length || 0) === 0);
    const hasRootMedia = items.some((item) => depthOf(item.id) === 0 && item.type !== "text" && item.type !== "config" && item.type !== "audio");
    if (hasIsolatedRootText && hasRootMedia) {
        for (const item of items) {
            if (item.type !== "text" && item.type !== "config" && !(item.type === "audio" && (parents.get(item.id)?.length || 0) === 0)) {
                depthCache.set(item.id, depthOf(item.id) + 1);
            }
        }
    }

    const maxDepth = Math.max(...items.map((item) => depthOf(item.id)), 0);
    for (const item of items) {
        if (item.isComposed) depthCache.set(item.id, Math.max(maxDepth, depthOf(item.id)));
    }

    const columns = new Map<number, AgentLayoutNode[]>();
    for (const item of items) {
        const col = depthCache.get(item.id) || 0;
        const bucket = columns.get(col) || [];
        bucket.push(item);
        columns.set(col, bucket);
    }

    const typeRank = (type: string) => (type === "text" ? 0 : type === "config" ? 1 : type === "image" ? 2 : type === "video" ? 3 : type === "audio" ? 4 : 5);
    const sortedCols = [...columns.entries()]
        .sort(([a], [b]) => a - b)
        .map(([, list]) =>
            list.sort((a, b) => {
                const rankDiff = typeRank(a.type) - typeRank(b.type);
                if (rankDiff !== 0) return rankDiff;
                if (a.y !== b.y) return a.y - b.y;
                return a.x - b.x;
            }),
        );

    const left = Math.min(...items.map((item) => item.x));
    const top = Math.min(...items.map((item) => item.y));
    const result = new Array<LayoutRect>(items.length);

    // 预计算每列布局（超过 4 个纯叶节点时自动在列内二维折行），再按最大高度居中对齐单节点成片列。
    const laidOutCols = sortedCols.map((colItems) => {
        const isLeafOnly = colItems.every((item) => (children.get(item.id)?.length || 0) === 0);
        if (isLeafOnly && colItems.length > 4) {
            const sub = arrangeRects(colItems, "grid", gap);
            const bounds = boundsOfRects(sub) || { x: 0, y: 0, width: 0, height: 0 };
            return {
                items: colItems.map((item, idx) => ({ id: item.id, relX: sub[idx].x - bounds.x, relY: sub[idx].y - bounds.y, width: item.width, height: item.height })),
                width: bounds.width,
                height: bounds.height,
                centerVertically: false,
            };
        }
        let cursorY = 0;
        let maxW = 0;
        const placed = colItems.map((item) => {
            const entry = { id: item.id, relX: 0, relY: cursorY, width: item.width, height: item.height };
            cursorY += item.height + gap;
            maxW = Math.max(maxW, item.width);
            return entry;
        });
        return {
            items: placed,
            width: maxW,
            height: Math.max(0, cursorY - gap),
            centerVertically: colItems.length === 1 && Boolean(colItems[0].isComposed),
        };
    });

    const maxHeight = Math.max(...laidOutCols.map((col) => col.height), 0);
    let cursorX = left;
    for (const col of laidOutCols) {
        const baseY = col.centerVertically ? top + (maxHeight - col.height) / 2 : top;
        for (const entry of col.items) {
            const slot = byId.get(entry.id)!;
            result[slot.index] = { x: cursorX + entry.relX, y: baseY + entry.relY, width: entry.width, height: entry.height };
        }
        cursorX += col.width + colGap;
    }
    return result;
}
