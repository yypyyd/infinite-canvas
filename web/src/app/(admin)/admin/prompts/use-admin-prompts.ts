"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";

import { ADMIN_DEFAULT_PAGE_SIZE, useAdminMutation, useAdminPagedFilters, useAdminQueryError } from "@/hooks/use-admin-query";
import { deleteAdminPrompt, deleteAdminPrompts, fetchAdminPromptCategories, fetchAdminPrompts, saveAdminPrompt, syncAdminPromptCategory, type AdminPromptCategory } from "@/services/api/admin";
import type { Prompt } from "@/services/api/prompts";
import { useUserStore } from "@/stores/use-user-store";

const promptInvalidateKeys = [
    ["admin", "prompt-categories"],
    ["admin", "prompts"],
];

export function useAdminPrompts() {
    const queryClient = useQueryClient();
    const token = useUserStore((state) => state.token);
    const { filters, updateFilters, resetFilters } = useAdminPagedFilters({
        keyword: "",
        category: "",
        tag: [] as string[],
        page: 1,
        pageSize: ADMIN_DEFAULT_PAGE_SIZE,
    });

    const categoriesQuery = useQuery({
        queryKey: ["admin", "prompt-categories", token],
        queryFn: () => fetchAdminPromptCategories(token),
        enabled: Boolean(token),
        retry: false,
    });

    const promptsQuery = useQuery({
        queryKey: ["admin", "prompts", token, filters.keyword, filters.category, filters.tag, filters.page, filters.pageSize],
        queryFn: () => fetchAdminPrompts(token, filters),
        enabled: Boolean(token),
        retry: false,
    });
    useAdminQueryError(categoriesQuery.error || promptsQuery.error, "读取提示词失败");

    const syncMutation = useAdminMutation({
        mutationFn: (category: string) => syncAdminPromptCategory(token, category),
        invalidateKeys: [["admin", "prompts"]],
        onSuccessExtra: (categories) => {
            queryClient.setQueryData<AdminPromptCategory[]>(["admin", "prompt-categories", token], categories);
        },
        successMessage: "远程提示词源已同步",
        errorMessage: "同步失败",
    });

    const saveMutation = useAdminMutation({
        mutationFn: (prompt: Partial<Prompt>) => saveAdminPrompt(token, prompt),
        invalidateKeys: promptInvalidateKeys,
        successMessage: (_, prompt) => (prompt.id ? "提示词已保存" : "提示词已新增"),
        errorMessage: "保存失败",
    });

    const deleteMutation = useAdminMutation({
        mutationFn: (id: string) => deleteAdminPrompt(token, id),
        invalidateKeys: promptInvalidateKeys,
        successMessage: "提示词已删除",
        errorMessage: "删除失败",
    });

    const batchDeleteMutation = useAdminMutation({
        mutationFn: (ids: string[]) => deleteAdminPrompts(token, ids),
        invalidateKeys: promptInvalidateKeys,
        successMessage: "提示词已批量删除",
        errorMessage: "批量删除失败",
    });

    const data = promptsQuery.data;
    return {
        categories: categoriesQuery.data || [],
        prompts: data?.items || [],
        tags: data?.tags || [],
        keyword: filters.keyword,
        category: filters.category,
        tag: filters.tag,
        page: filters.page,
        pageSize: filters.pageSize,
        total: data?.total || 0,
        isLoading: categoriesQuery.isFetching || promptsQuery.isFetching || saveMutation.isPending || deleteMutation.isPending || batchDeleteMutation.isPending,
        isSyncing: syncMutation.isPending,
        syncCategory: (category: string) => syncMutation.mutateAsync(category),
        searchPrompts: (value = filters.keyword) => updateFilters({ keyword: value }),
        changeCategory: (value: string) => updateFilters({ category: value, tag: [] }),
        changeTag: (value: string[]) => updateFilters({ tag: value }),
        changePage: (value: number) => updateFilters({ page: value }),
        changePageSize: (value: number) => updateFilters({ pageSize: value }),
        resetFilters,
        refreshPrompts: async () => {
            await categoriesQuery.refetch();
            await promptsQuery.refetch();
        },
        savePrompt: (prompt: Partial<Prompt>) => saveMutation.mutateAsync(prompt),
        deletePrompt: (id: string) => deleteMutation.mutateAsync(id),
        deletePrompts: (ids: string[]) => batchDeleteMutation.mutateAsync(ids),
    };
}
