"use client";

import { useQuery } from "@tanstack/react-query";

import { ADMIN_DEFAULT_PAGE_SIZE, useAdminMutation, useAdminPagedFilters, useAdminQueryError } from "@/hooks/use-admin-query";
import { deleteAdminRedemptionCode, deleteAdminRedemptionCodes, fetchAdminRedemptionCodes, generateAdminRedemptionCodes, type AdminRedemptionCodeStatus, type GenerateRedemptionCodesPayload } from "@/services/api/admin";
import { useUserStore } from "@/stores/use-user-store";

export function useAdminRedeemCodes() {
    const token = useUserStore((state) => state.token);
    const { filters, updateFilters, resetFilters } = useAdminPagedFilters({
        keyword: "",
        page: 1,
        pageSize: ADMIN_DEFAULT_PAGE_SIZE,
    });

    const query = useQuery({
        queryKey: ["admin", "redeem-codes", token, filters.keyword, filters.page, filters.pageSize],
        queryFn: () => fetchAdminRedemptionCodes(token, filters),
        enabled: Boolean(token),
        retry: false,
    });
    useAdminQueryError(query.error, "读取兑换码失败");

    const generateMutation = useAdminMutation({
        mutationFn: (payload: GenerateRedemptionCodesPayload) => generateAdminRedemptionCodes(token, payload),
        invalidateKeys: [["admin", "redeem-codes"]],
        successMessage: (codes) => `已生成 ${codes.length} 个兑换码`,
        errorMessage: "生成失败",
    });

    const deleteMutation = useAdminMutation({
        mutationFn: (id: string) => deleteAdminRedemptionCode(token, id),
        invalidateKeys: [["admin", "redeem-codes"]],
        successMessage: "兑换码已删除",
        errorMessage: "删除失败",
    });

    const batchDeleteMutation = useAdminMutation({
        mutationFn: (payload: { ids?: string[]; status?: AdminRedemptionCodeStatus }) => deleteAdminRedemptionCodes(token, payload),
        invalidateKeys: [["admin", "redeem-codes"]],
        successMessage: (deleted) => `已删除 ${deleted} 个兑换码`,
        errorMessage: "批量删除失败",
    });

    const data = query.data;
    return {
        codes: data?.items || [],
        keyword: filters.keyword,
        page: filters.page,
        pageSize: filters.pageSize,
        total: data?.total || 0,
        isLoading: query.isFetching || generateMutation.isPending || deleteMutation.isPending || batchDeleteMutation.isPending,
        searchCodes: (value = filters.keyword) => updateFilters({ keyword: value }),
        changePage: (value: number) => updateFilters({ page: value }),
        changePageSize: (value: number) => updateFilters({ pageSize: value }),
        resetFilters,
        refreshCodes: () => query.refetch(),
        generateCodes: (payload: GenerateRedemptionCodesPayload) => generateMutation.mutateAsync(payload),
        deleteCode: (id: string) => deleteMutation.mutateAsync(id),
        deleteCodes: (ids: string[]) => batchDeleteMutation.mutateAsync({ ids }),
        deleteUsedCodes: () => batchDeleteMutation.mutateAsync({ status: "used" }),
    };
}
