import { expect, test } from "bun:test";
import { googleFlowImports, parseCredentialImports } from "../src/lib/gateway/credential";
import { ACCOUNT_PROVIDERS, MODEL_KIND } from "../src/lib/gateway/models";

test("同一个 Token 可导入多个已连接的 Google Flow 邮箱，忽略大小写重复和空行", () => {
    const items = googleFlowImports(" demo ", "A@example.com\r\n\n a@example.com \nb@example.com");
    expect(items).toEqual([
        { provider: "googleflow", credential: { email: "a@example.com", api_token: "demo" } },
        { provider: "googleflow", credential: { email: "b@example.com", api_token: "demo" } },
    ]);
    expect(googleFlowImports(" ", "a@example.com")).toEqual([]);
});

test("Flow 文件导入只提取指定的 API Token 和邮箱", () => {
    const account = { provider: "googleflow", email: "a@example.com", api_token: "demo", unrelated: 1 };
    expect(parseCredentialImports(JSON.stringify([account, account]))).toEqual(googleFlowImports("demo", account.email));
    expect(parseCredentialImports(JSON.stringify({ provider: "googleflow", email: account.email, token: "wrong-field" }))).toEqual([]);
    expect(ACCOUNT_PROVIDERS).toContain("googleflow");
    expect(MODEL_KIND["nano-banana-3"]).toBe("image");
    expect(MODEL_KIND["omni-flash-1.2"]).toBe("video");
});
