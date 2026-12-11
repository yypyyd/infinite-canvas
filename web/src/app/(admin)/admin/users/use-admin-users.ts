"use client";

import { useQuery } from "@tanstack/react-query";

import { ADMIN_DEFAULT_PAGE_SIZE, useAdminMutation, useAdminPagedFilters, useAdminQueryError } from "@/hooks/use-admin-query";
import { adjustAdminUserCredits, deleteAdminUser, fetchAdminUsers, saveAdminUser, type AdminUser } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";

export function useAdminUsers() {
    const token = useUserStore((state) => state.token);
    const { filters, updateFilters, resetFilters } = useAdminPagedFilters({
        keyword: "",
        page: 1,
        pageSize: ADMIN_DEFAULT_PAGE_SIZE,
    });

    const query = useQuery({
        queryKey: ["admin", "users", token, filters.keyword, filters.page, filters.pageSize],
        queryFn: () => fetchAdminUsers(token, filters),
        enabled: Boolean(token),
        retry: false,
    });
    useAdminQueryError(query.error, "读取用户失败");

    const saveMutation = useAdminMutation({
        mutationFn: (user: Partial<AdminUser> & { password?: string }) => saveAdminUser(token, user),
        invalidateKeys: [["admin", "users"]],
        successMessage: (_, user) => (user.id ? "用户已保存" : "用户已新增"),
        errorMessage: "保存失败",
    });

    const deleteMutation = useAdminMutation({
        mutationFn: (id: string) => deleteAdminUser(token, id),
        invalidateKeys: [["admin", "users"]],
        successMessage: "用户已删除",
        errorMessage: "删除失败",
    });

    const creditMutation = useAdminMutation({
        mutationFn: ({ id, credits }: { id: string; credits: number }) => adjustAdminUserCredits(token, id, credits),
        invalidateKeys: [["admin", "users"]],
        successMessage: "算力点已调整",
        errorMessage: "调整失败",
    });

    const data = query.data;
    return {
        users: data?.items || [],
        keyword: filters.keyword,
        page: filters.page,
        pageSize: filters.pageSize,
        total: data?.total || 0,
        isLoading: query.isFetching || saveMutation.isPending || deleteMutation.isPending || creditMutation.isPending,
        searchUsers: (value = filters.keyword) => updateFilters({ keyword: value }),
        changePage: (value: number) => updateFilters({ page: value }),
        changePageSize: (value: number) => updateFilters({ pageSize: value }),
        resetFilters,
        refreshUsers: () => query.refetch(),
        saveUser: (user: Partial<AdminUser> & { password?: string }) => saveMutation.mutateAsync(user),
        adjustCredits: (id: string, credits: number) => creditMutation.mutateAsync({ id, credits }),
        deleteUser: (id: string) => deleteMutation.mutateAsync(id),
    };
}
