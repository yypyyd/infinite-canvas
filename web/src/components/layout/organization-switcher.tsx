"use client";

import { useQuery, useQueryClient } from "@tanstack/react-query";
import { App, Dropdown, Select, Tooltip } from "antd";
import { Building2, Check } from "lucide-react";
import { useState } from "react";

import { flushActiveWorkspaceChanges } from "@/components/layout/workspace-provider";
import { fetchCommerceWorkspace, switchOrganization } from "@/services/api/commerce";
import { commerceQueryKeys } from "@/services/api/commerce-query-keys";
import { useUserStore } from "@/stores/use-user-store";

export function OrganizationSwitcher({ variant = "default" }: { variant?: "default" | "rail" }) {
    const { message } = App.useApp();
    const queryClient = useQueryClient();
    const user = useUserStore((state) => state.user);
    const refreshUser = useUserStore((state) => state.refreshUser);
    const setOrganizationId = useUserStore((state) => state.setOrganizationId);
    const [switching, setSwitching] = useState(false);
    const query = useQuery({ queryKey: commerceQueryKeys.workspace(user?.organizationId || ""), queryFn: fetchCommerceWorkspace, enabled: Boolean(user?.organizationId) });

    if (!user || !query.data) return null;

    const handleSwitch = (organizationId: string) => {
        if (switching || organizationId === user.organizationId) return;
        const previousOrganizationId = user.organizationId;
        setSwitching(true);
        void flushActiveWorkspaceChanges()
            .then(() => queryClient.cancelQueries({ queryKey: commerceQueryKeys.root(previousOrganizationId), exact: false }))
            .then(() => switchOrganization(organizationId))
            .then(async () => {
                setOrganizationId(organizationId);
                queryClient.removeQueries({ queryKey: commerceQueryKeys.root(previousOrganizationId), exact: false });
                await refreshUser();
                await queryClient.invalidateQueries({ queryKey: commerceQueryKeys.root(organizationId), exact: false });
                await queryClient.refetchQueries({ queryKey: commerceQueryKeys.root(organizationId), exact: false, type: "active" });
            })
            .catch((error) => message.error(error instanceof Error ? error.message : "切换企业失败"))
            .finally(() => setSwitching(false));
    };

    if (variant === "rail") {
        const currentOrg = query.data.organization;
        return (
            <div className="mt-2.5">
                <Dropdown
                    trigger={["click"]}
                    placement="bottomLeft"
                    menu={{
                        items: [
                            { key: "__label", disabled: true, label: <span className="text-[11px] font-medium text-muted-foreground">当前企业空间</span> },
                            { type: "divider" },
                            ...query.data.organizations.map((item) => ({
                                key: item.id,
                                label: (
                                    <span className="flex min-w-36 items-center justify-between gap-3">
                                        <span className="truncate">{item.name}</span>
                                        {item.id === currentOrg.id ? <Check className="size-3.5 text-primary" /> : null}
                                    </span>
                                ),
                                onClick: () => handleSwitch(item.id),
                            })),
                        ],
                    }}
                >
                    <Tooltip title={`企业空间：${currentOrg.name}`} placement="right">
                        <button
                            type="button"
                            disabled={switching}
                            className="inline-flex size-9 items-center justify-center rounded-xl border border-border bg-card/70 text-muted-foreground transition hover:border-primary/40 hover:text-foreground"
                            aria-label="切换企业"
                        >
                            <Building2 className="size-4" />
                        </button>
                    </Tooltip>
                </Dropdown>
            </div>
        );
    }

    return (
        <div className="ml-4 hidden min-w-0 items-center gap-1 border-l border-border pl-4 lg:flex">
            <Building2 className="size-3.5 shrink-0 text-muted-foreground" />
            <Select
                variant="borderless"
                size="small"
                value={query.data.organization.id}
                disabled={switching}
                className="max-w-40"
                popupMatchSelectWidth={240}
                options={query.data.organizations.map((item) => ({ value: item.id, label: item.name }))}
                onChange={handleSwitch}
            />
        </div>
    );
}
