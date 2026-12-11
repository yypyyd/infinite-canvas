"use client";

import { useQuery } from "@tanstack/react-query";

import { ADMIN_DEFAULT_PAGE_SIZE, useAdminMutation, useAdminPagedFilters, useAdminQueryError } from "@/hooks/use-admin-query";
import { deleteAdminAsset, fetchAdminAssets, saveAdminAsset, type AdminAsset } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";

export function useAdminAssets() {
    const token = useUserStore((state) => state.token);
    const { filters, updateFilters, resetFilters } = useAdminPagedFilters({
        keyword: "",
        type: "",
        tag: [] as string[],
        page: 1,
        pageSize: ADMIN_DEFAULT_PAGE_SIZE,
    });

    const query = useQuery({
        queryKey: ["admin", "assets", token, filters.keyword, filters.type, filters.tag, filters.page, filters.pageSize],
        queryFn: () => fetchAdminAssets(token, filters),
        enabled: Boolean(token),
        retry: false,
    });
    useAdminQueryError(query.error, "读取素材失败");

    const saveMutation = useAdminMutation({
        mutationFn: (asset: Partial<AdminAsset>) => saveAdminAsset(token, asset),
        invalidateKeys: [["admin", "assets"]],
        successMessage: (_, asset) => (asset.id ? "素材已保存" : "素材已新增"),
        errorMessage: "保存失败",
    });

    const deleteMutation = useAdminMutation({
        mutationFn: (id: string) => deleteAdminAsset(token, id),
        invalidateKeys: [["admin", "assets"]],
        successMessage: "素材已删除",
        errorMessage: "删除失败",
    });

    const data = query.data;
    return {
        assets: data?.items || [],
        tags: data?.tags || [],
        keyword: filters.keyword,
        kind: filters.type,
        tag: filters.tag,
        page: filters.page,
        pageSize: filters.pageSize,
        total: data?.total || 0,
        isLoading: query.isFetching || saveMutation.isPending || deleteMutation.isPending,
        searchAssets: (value = filters.keyword) => updateFilters({ keyword: value }),
        changeKind: (value: string) => updateFilters({ type: value, tag: [] }),
        changeTag: (value: string[]) => updateFilters({ tag: value }),
        changePage: (value: number) => updateFilters({ page: value }),
        changePageSize: (value: number) => updateFilters({ pageSize: value }),
        resetFilters,
        refreshAssets: () => query.refetch(),
        saveAsset: (asset: Partial<AdminAsset>) => saveMutation.mutateAsync(asset),
        deleteAsset: (id: string) => deleteMutation.mutateAsync(id),
    };
}
