import { describe, expect, test } from "bun:test";
import { CanvasNodeType, type CanvasConnection, type CanvasNodeData } from "../src/app/(user)/canvas/types";
import {
    buildNodeGenerationContext,
    classifySavedReferenceKind,
    findNodeReferenceLimitError,
    hasParentVideoLineageEdge,
    resolveSavedVideoReferences,
    selectNodeGenerationInputsForValidation,
    shouldRestoreSavedVideoReferences,
    type NodeReferenceCapabilities,
} from "../src/app/(user)/canvas/components/canvas-node-generation";

function makeNode(id: string, type: CanvasNodeType, metadata: CanvasNodeData["metadata"] = {}): CanvasNodeData {
    return {
        id,
        type,
        title: id,
        position: { x: 0, y: 0 },
        width: 240,
        height: 240,
        metadata,
    };
}

function makeEdge(fromNodeId: string, toNodeId: string): CanvasConnection {
    return { id: `${fromNodeId}->${toNodeId}`, fromNodeId, toNodeId };
}

const museVideoCaps: NodeReferenceCapabilities = {
    image: true,
    video: false,
    audio: false,
    maxImages: 4,
    maxVideos: 0,
    maxAudios: 0,
    maxMedia: 0,
    referenceMode: "asset",
};

const omniVideoCaps: NodeReferenceCapabilities = {
    image: true,
    video: true,
    audio: true,
    maxImages: 4,
    maxVideos: 2,
    maxAudios: 2,
    maxMedia: 5,
    referenceMode: "asset",
};

describe("canvas video retry reference restoration", () => {
    test("restores saved references on child video node retry when only lineage video edge exists", async () => {
        const images = [1, 2, 3, 4].map((i) =>
            makeNode(`img-${i}`, CanvasNodeType.Image, {
                content: `/api/v1/workspace/files/image%3Ak${i}`,
                storageKey: `image:k${i}`,
                mimeType: "image/png",
            }),
        );
        const parentVideo = makeNode("vid-parent", CanvasNodeType.Video, {
            content: "/api/v1/workspace/files/video%3Aparent",
            storageKey: "video:parent",
        });
        const childVideo = makeNode("vid-child", CanvasNodeType.Video, {
            prompt: "杜胖@图片4",
            status: "error",
            references: ["image:k1", "image:k2", "image:k3", "image:k4"],
        });
        const nodes = [...images, parentVideo, childVideo];
        const connections = [...images.map((img) => makeEdge(img.id, parentVideo.id)), makeEdge(parentVideo.id, childVideo.id)];

        // With muse-video (video refs unsupported): direct context has 0 refs -> must restore saved images.
        const museDirect = buildNodeGenerationContext(childVideo.id, nodes, connections, childVideo.metadata!.prompt!, museVideoCaps);
        expect(museDirect.referenceImages).toHaveLength(0);
        expect(shouldRestoreSavedVideoReferences(childVideo, childVideo, museDirect)).toBe(true);
        expect(hasParentVideoLineageEdge(childVideo.id, nodes, connections, childVideo.metadata!.references!)).toBe(true);

        // With omni video model (video refs supported): direct context has parentVideo (lineage edge, not in saved refs) -> must restore saved images instead of passing parentVideo.
        const omniDirect = buildNodeGenerationContext(childVideo.id, nodes, connections, childVideo.metadata!.prompt!, omniVideoCaps);
        expect(omniDirect.referenceVideos).toHaveLength(1);
        expect(shouldRestoreSavedVideoReferences(childVideo, childVideo, omniDirect)).toBe(true);

        // Resolve matches live canvas nodes (preserving node IDs for videoKeyframeIds).
        const resolved = await resolveSavedVideoReferences(childVideo.metadata!.references, nodes, {
            resolveImage: async (key) => `/resolved/${key}`,
            resolveMedia: async (key) => `/resolved/${key}`,
        });
        expect(resolved).not.toBeNull();
        expect(resolved!.referenceImages.map((img) => img.id)).toEqual(["img-1", "img-2", "img-3", "img-4"]);
        expect(resolved!.referenceImages.map((img) => img.storageKey)).toEqual(["image:k1", "image:k2", "image:k3", "image:k4"]);
    });

    test("resolves deleted nodes by storageKey and returns null when a saved reference cannot resolve", async () => {
        const resolved = await resolveSavedVideoReferences(["image:deleted1", "video:deleted2", "audio:deleted3"], [], {
            resolveImage: async (key) => `/resolved/${key}`,
            resolveMedia: async (key) => `/resolved/${key}`,
        });
        expect(resolved).not.toBeNull();
        expect(resolved!.referenceImages).toHaveLength(1);
        expect(resolved!.referenceImages[0].storageKey).toBe("image:deleted1");
        expect(resolved!.referenceVideos).toHaveLength(1);
        expect(resolved!.referenceVideos[0].storageKey).toBe("video:deleted2");
        expect(resolved!.referenceAudios).toHaveLength(1);
        expect(resolved!.referenceAudios[0].storageKey).toBe("audio:deleted3");

        const missing = await resolveSavedVideoReferences(["image:missing"], [], {
            resolveImage: async () => "",
            resolveMedia: async () => "",
        });
        expect(missing).toBeNull();
    });

    test("uses live edges when retrying a directly wired video node, a genuine video-to-video node, or a config-driven node", () => {
        const img1 = makeNode("img-1", CanvasNodeType.Image, { content: "/img1.png", storageKey: "image:k1" });
        const img2 = makeNode("img-2", CanvasNodeType.Image, { content: "/img2.png", storageKey: "image:k2" });
        const directVideo = makeNode("vid-direct", CanvasNodeType.Video, { prompt: "test", references: ["image:k1"] });
        const directCtx = buildNodeGenerationContext(directVideo.id, [img1, img2, directVideo], [makeEdge(img1.id, directVideo.id), makeEdge(img2.id, directVideo.id)], "test", museVideoCaps);
        expect(directCtx.referenceImages).toHaveLength(2);
        expect(shouldRestoreSavedVideoReferences(directVideo, directVideo, directCtx)).toBe(false);

        const srcVideo = makeNode("vid-src", CanvasNodeType.Video, { content: "/v.mp4", storageKey: "video:src" });
        const v2vNode = makeNode("vid-v2v", CanvasNodeType.Video, { prompt: "edit", references: ["video:src"] });
        const v2vCtx = buildNodeGenerationContext(v2vNode.id, [srcVideo, v2vNode], [makeEdge(srcVideo.id, v2vNode.id)], "edit", omniVideoCaps);
        expect(shouldRestoreSavedVideoReferences(v2vNode, v2vNode, v2vCtx)).toBe(false);
        expect(hasParentVideoLineageEdge(v2vNode.id, [srcVideo, v2vNode], [makeEdge(srcVideo.id, v2vNode.id)], ["video:src"])).toBe(false);

        const configNode = makeNode("cfg", CanvasNodeType.Config, { generationMode: "video", prompt: "cfg prompt" });
        expect(shouldRestoreSavedVideoReferences(directVideo, configNode, { referenceImages: [], referenceVideos: [], referenceAudios: [] })).toBe(false);
    });

    test("classifies saved reference kinds accurately", () => {
        expect(classifySavedReferenceKind("image:abc")).toBe("image");
        expect(classifySavedReferenceKind("video:abc")).toBe("video");
        expect(classifySavedReferenceKind("video-reference:abc")).toBe("video");
        expect(classifySavedReferenceKind("audio:abc")).toBe("audio");
        expect(classifySavedReferenceKind("audio-reference:abc")).toBe("audio");
        expect(classifySavedReferenceKind("https://example.com/a.mp4?x=1")).toBe("video");
        expect(classifySavedReferenceKind("https://example.com/a.mp3")).toBe("audio");
        expect(classifySavedReferenceKind("https://example.com/a.png")).toBe("image");
    });
});

describe("canvas upstream text deduplication", () => {
    test("does not append upstream text again when prompt already contains it (e.g. on retry)", () => {
        const textNode = makeNode("txt-1", CanvasNodeType.Text, { content: "画面：城堡正门的石阶前，暴雨夜。" });
        const videoNode = makeNode("vid-1", CanvasNodeType.Video, { prompt: "" });
        const nodes = [textNode, videoNode];
        const connections = [makeEdge(textNode.id, videoNode.id)];

        const first = buildNodeGenerationContext(videoNode.id, nodes, connections, "杜胖说话", museVideoCaps);
        expect(first.prompt).toBe("杜胖说话\n\n画面：城堡正门的石阶前，暴雨夜。");

        const second = buildNodeGenerationContext(videoNode.id, nodes, connections, first.prompt, museVideoCaps);
        expect(second.prompt).toBe(first.prompt);

        const third = buildNodeGenerationContext(videoNode.id, nodes, connections, second.prompt, museVideoCaps);
        expect(third.prompt).toBe(first.prompt);
    });
});

describe("canvas reference limit validation", () => {
    test("reports clear error when connected images exceed model maxImages without false-positiving on unsupported video edges", () => {
        const images = Array.from({ length: 11 }, (_, idx) => makeNode(`img-${idx + 1}`, CanvasNodeType.Image, { content: `/i${idx + 1}.png` }));
        const extraVideo = makeNode("vid-ref", CanvasNodeType.Video, { content: "/v.mp4" });
        const target = makeNode("vid-target", CanvasNodeType.Video, {});
        const nodes = [...images, extraVideo, target];
        const connections = [...images.map((img) => makeEdge(img.id, target.id)), makeEdge(extraVideo.id, target.id)];

        const inputs11 = selectNodeGenerationInputsForValidation(target.id, nodes, connections, "test", museVideoCaps);
        const err11 = findNodeReferenceLimitError(inputs11, museVideoCaps);
        expect(err11).toContain("最多支持 4 张参考图");
        expect(err11).toContain("已连接 11 张");

        const connections4 = [...images.slice(0, 4).map((img) => makeEdge(img.id, target.id)), makeEdge(extraVideo.id, target.id)];
        const inputs4 = selectNodeGenerationInputsForValidation(target.id, nodes, connections4, "test", museVideoCaps);
        expect(findNodeReferenceLimitError(inputs4, museVideoCaps)).toBeNull();
    });

    test("validates Config composer against actually referenced inputs and maxMedia cap", () => {
        const images = Array.from({ length: 6 }, (_, idx) => makeNode(`img-${idx + 1}`, CanvasNodeType.Image, { content: `/i${idx + 1}.png` }));
        const cfg = makeNode("cfg", CanvasNodeType.Config, { generationMode: "video", composerContent: "@[node:img-1] 和 @[node:img-2]" });
        const nodes = [...images, cfg];
        const connections = images.map((img) => makeEdge(img.id, cfg.id));

        // Composer only references 2 of 6 images -> allowed under maxImages: 4
        const selected2 = selectNodeGenerationInputsForValidation(cfg.id, nodes, connections, cfg.metadata!.composerContent!, museVideoCaps);
        expect(findNodeReferenceLimitError(selected2, museVideoCaps)).toBeNull();

        // Composer references 5 of 6 images -> blocked with clear count
        const prompt5 = "@[node:img-1] @[node:img-2] @[node:img-3] @[node:img-4] @[node:img-5]";
        const selected5 = selectNodeGenerationInputsForValidation(cfg.id, nodes, connections, prompt5, museVideoCaps);
        const err5 = findNodeReferenceLimitError(selected5, museVideoCaps);
        expect(err5).toContain("最多支持 4 张参考图");
        expect(err5).toContain("已连接 5 张");

        // maxMedia combined cap across supported image + video + audio
        const combinedErr = findNodeReferenceLimitError(
            [{ type: "image" }, { type: "image" }, { type: "image" }, { type: "video" }, { type: "video" }, { type: "audio" }],
            omniVideoCaps,
        );
        expect(combinedErr).toContain("最多支持 5 个参考素材");
        expect(combinedErr).toContain("已连接 6 个");
    });
});
