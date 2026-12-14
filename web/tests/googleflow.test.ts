import { expect, test } from "bun:test";
import { googleFlowImports, parseCredentialImports } from "../src/lib/gateway/credential";
import { ACCOUNT_PROVIDERS, MODEL_KIND } from "../src/lib/gateway/models";

test("Flow 按邮箱登记，忽略重复和空行", () => {
    expect(googleFlowImports("A@example.com\r\n\n a@example.com \nb@example.com")).toEqual([
        { provider: "googleflow", credential: { email: "a@example.com" } },
        { provider: "googleflow", credential: { email: "b@example.com" } },
    ]);
    expect(googleFlowImports(" ")).toEqual([]);
});

test("Flow 文件导入只提取邮箱", () => {
    const account = { provider: "googleflow", email: "a@example.com", token: "ignored", cookie: "ignored" };
    expect(parseCredentialImports(JSON.stringify([account, account]))).toEqual([{ provider: "googleflow", credential: { email: account.email } }]);
    expect(parseCredentialImports(JSON.stringify({ provider: "googleflow", token: "ignored" }))).toEqual([]);
    expect(ACCOUNT_PROVIDERS).toContain("googleflow");
    expect(MODEL_KIND["nano-banana-3"]).toBe("image");
    expect(MODEL_KIND["omni-flash-1.2"]).toBe("video");
});
