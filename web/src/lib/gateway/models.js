// Ported from imageNexa (MIT): closed model catalog and account providers.
export const TEXT_MODELS = Object.freeze(["gpt-6", "gpt-6-t-mini", "grok-4.5", "grok-chat-fast"]);

export const IMAGE_MODELS = Object.freeze(["gpt-image-2.6", "gpt-image-2", "seedream-5.0-pro", "seedream-5.0-lite", "nano-banana-2", "nano-banana-2-lite", "nano-banana-3", "nano-banana-pro", "grok-imagine-image", "muse-image"]);

export const VIDEO_MODELS = Object.freeze(["kling-3", "kling-o3", "seedance-2.0", "seedance-2.0-fast", "grok-imagine-video", "firefly-video", "muse-video", "veo-3.1-lite", "omni-flash-1.2"]);

export const MODEL_KIND = Object.freeze(Object.fromEntries([...TEXT_MODELS.map((id) => [id, "text"]), ...IMAGE_MODELS.map((id) => [id, "image"]), ...VIDEO_MODELS.map((id) => [id, "video"])]));

export const ALL_MODELS = Object.freeze(Object.keys(MODEL_KIND));

export const ACCOUNT_PROVIDERS = Object.freeze(["chatgpt", "byteplus", "adobe", "grok", "muse", "googleflow"]);
