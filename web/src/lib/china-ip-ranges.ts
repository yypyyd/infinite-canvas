import ranges from "./china-ip-ranges.json";

export const CN_IPV4_RANGES = ranges.v4 as Array<[number, number]>;
export const CN_IPV6_RANGES = ranges.v6 as Array<[string, string]>;
