"use client";

import { useEffect, useState } from "react";
import { useMutation, useQueryClient, type QueryKey } from "@tanstack/react-query";
import { App } from "antd";

import { useUserStore } from "@/stores/use-user-store";

export const ADMIN_DEFAULT_PAGE_SIZE = 10;

export function useAdminQueryError(error: unknown, fallbackMessage: string) {
    const { message } = App.useApp();
    const refreshUser = useUserStore((state) => state.refreshUser);

    useEffect(() => {
        if (!error) return;
        const errorMessage = error instanceof Error ? error.message : fallbackMessage;
        message.error(errorMessage);
        if (errorMessage.includes("未登录") || errorMessage.includes("请先登录") || errorMessage.includes("权限不足") || errorMessage.includes("登录状态无效")) {
            void refreshUser();
        }
    }, [refreshUser, error, fallbackMessage, message]);
}

export function useAdminMutation<TData, TVariables>({
    mutationFn,
    invalidateKeys,
    successMessage,
    errorMessage,
    onSuccessExtra,
}: {
    mutationFn: (variables: TVariables) => Promise<TData>;
    invalidateKeys: QueryKey[];
    successMessage: string | ((data: TData, variables: TVariables) => string);
    errorMessage: string;
    onSuccessExtra?: (data: TData, variables: TVariables) => void;
}) {
    const { message } = App.useApp();
    const queryClient = useQueryClient();

    return useMutation({
        mutationFn,
        onSuccess: async (data, variables) => {
            onSuccessExtra?.(data, variables);
            for (const queryKey of invalidateKeys) {
                await queryClient.invalidateQueries({ queryKey });
            }
            message.success(typeof successMessage === "function" ? successMessage(data, variables) : successMessage);
        },
        onError: (error) => {
            message.error(error instanceof Error ? error.message : errorMessage);
        },
    });
}

export function useAdminPagedFilters<T extends { keyword: string; page: number; pageSize: number }>(initial: T) {
    const [filters, setFilters] = useState<T>(initial);
    const updateFilters = (next: Partial<T>) => {
        setFilters((prev) => {
            const merged = { ...prev, ...next };
            const changedNonPage = Object.keys(next).some((key) => key !== "page" && next[key as keyof T] !== undefined);
            if (changedNonPage && next.page === undefined) {
                merged.page = 1;
            }
            return merged;
        });
    };
    const resetFilters = () => setFilters(initial);
    return { filters, updateFilters, resetFilters };
}
