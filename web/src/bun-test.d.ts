declare module "bun:test" {
    export const describe: (name: string, fn: () => void) => void;
    export const test: (name: string, fn: () => void | Promise<void>) => void;
    export const it: (name: string, fn: () => void | Promise<void>) => void;
    export const expect: (actual: unknown) => {
        toBe: (expected: unknown) => void;
        toEqual: (expected: unknown) => void;
        toBeCloseTo: (expected: number, precision?: number) => void;
        toBeGreaterThan: (expected: number) => void;
        toBeGreaterThanOrEqual: (expected: number) => void;
        toBeLessThan: (expected: number) => void;
        toBeLessThanOrEqual: (expected: number) => void;
        toContain: (expected: unknown) => void;
    };
}
