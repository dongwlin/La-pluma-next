export interface paths {
    "/api/config/{namespace}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取配置 namespace */
        get: operations["config-get"];
        /** 保存配置 namespace */
        put: operations["config-put"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/copilot-sets/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取 Copilot 作业集与展开计划 */
        get: operations["copilot-sets-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/copilot-sets/{id}/reset-progress": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 重置 Copilot 作业集进度 */
        post: operations["copilot-sets-reset-progress"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/copilots": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 搜索作业站 Copilot 作业 */
        get: operations["copilots-search"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/copilots/{id}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取 Copilot 作业详情 */
        get: operations["copilots-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/copilots/import": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 导入本地 Copilot 作业文件 */
        post: operations["copilots-import"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/copilots/stages": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取 PRTS Copilot 关卡目录 */
        get: operations["copilots-stages-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/activity": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取本地活动信息 */
        get: operations["data-activity-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/depot": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取仓库识别快照 */
        get: operations["data-depot-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/drops": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 查询掉落记录 */
        get: operations["data-drops-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/drops/stats": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取掉落统计 */
        get: operations["data-drops-stats"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/minigames": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取当期活动小游戏条目 */
        get: operations["data-minigames-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/operators": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出只读干员目录 */
        get: operations["data-operators-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/operbox": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取干员识别快照 */
        get: operations["data-operbox-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/data/stages/open": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取今日开放资源关卡 */
        get: operations["data-stages-open"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取设备状态与 Core 状态 */
        get: operations["device-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device/connect": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 连接当前设备 */
        post: operations["device-connect"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device/discover": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 发现 ADB、本地端口与 Waydroid/PlayCover 设备 */
        get: operations["device-discover"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device/preview": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取简化预览状态与快照信息 */
        get: operations["device-preview-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device/preview/sessions": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 建立实时预览 WebRTC 会话 */
        post: operations["device-preview-session-create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device/preview/sessions/{sessionId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        post?: never;
        /** 关闭实时预览 WebRTC 会话 */
        delete: operations["device-preview-session-delete"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device/reconcile": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 对账设备（ADB 探活与截图） */
        post: operations["device-reconcile"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/device/screenshot": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 获取设备当前截图 PNG */
        get: operations["device-screenshot"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/infrast/schedules": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出基建排班文件 */
        get: operations["infrast-schedules-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/infrast/schedules/{name}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取基建排班文件 */
        get: operations["infrast-schedules-get"];
        /** 保存基建排班文件 */
        put: operations["infrast-schedules-put"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/logs": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 查询结构化日志 */
        get: operations["logs-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/logs/cleanup": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 清理过期或超限的日志文件 */
        post: operations["logs-cleanup"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/logs/files": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出历史 Run 日志文件 */
        get: operations["logs-files-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/maintenance/cancel": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 取消进行中的维护任务 */
        post: operations["maintenance-update-cancel"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/maintenance/check-update": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 检查 MaaCore 与游戏资源更新 */
        post: operations["maintenance-update-check"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/maintenance/core-update": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 触发 MaaCore 在线更新维护任务 */
        post: operations["maintenance-core-update"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/maintenance/diagnostics": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取维护任务与激活版本诊断 */
        get: operations["maintenance-diagnostics-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/maintenance/reference/refresh": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 强制刷新参考数据缓存 */
        post: operations["maintenance-reference-refresh"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/maintenance/resource-update": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 触发 MAA 资源在线更新维护任务 */
        post: operations["maintenance-resource-update"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/notifications": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取通知渠道配置 */
        get: operations["notifications-get"];
        /** 保存通知渠道配置 */
        put: operations["notifications-put"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/notifications/test": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 发送通知渠道测试消息 */
        post: operations["notifications-test"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/plans": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出执行计划 */
        get: operations["plans-list"];
        put?: never;
        /** 创建执行计划 */
        post: operations["plans-create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/plans/{planId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取执行计划 */
        get: operations["plans-get"];
        /** 更新执行计划 */
        put: operations["plans-put"];
        post?: never;
        /** 删除执行计划 */
        delete: operations["plans-delete"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/plans/{planId}/execute": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 执行计划并创建链式 Run */
        post: operations["plans-execute"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/plans/{planId}/schedule": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取计划定时 */
        get: operations["plans-schedule-get"];
        /** 保存计划定时 */
        put: operations["plans-schedule-put"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/profiles": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出执行配置 */
        get: operations["profiles-list"];
        put?: never;
        /** 创建执行配置 */
        post: operations["profiles-create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/profiles/{profileId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取执行配置 */
        get: operations["profiles-get"];
        /** 更新执行配置 */
        put: operations["profiles-put"];
        post?: never;
        /** 删除执行配置 */
        delete: operations["profiles-delete"];
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/profiles/{profileId}/activate": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 切换激活执行配置 */
        post: operations["profiles-activate"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/profiles/{profileId}/execute": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 执行配置任务流程并创建 Run */
        post: operations["profiles-execute"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/profiles/import": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 导入既有 MAA profile */
        post: operations["profiles-import"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/profiles/import-candidates": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出可导入的 MAA profile */
        get: operations["profiles-import-candidates"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/runs": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出 Run */
        get: operations["runs-list"];
        put?: never;
        /** 创建单 profile Run */
        post: operations["runs-create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/runs/{runId}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取 Run 资源 */
        get: operations["runs-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/runs/{runId}/continue": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 继续 paused Run */
        post: operations["runs-continue"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/runs/{runId}/events": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取 Run 增量事件 */
        get: operations["runs-events-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/runs/{runId}/skip": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 跳过 paused Run 的下一项 */
        post: operations["runs-skip"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/runs/{runId}/stop": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 停止 Run */
        post: operations["runs-stop"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/task-types": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出 Core 任务目录与参数 schema */
        get: operations["task-types-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/task-types/{type}": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 获取单个任务类型定义 */
        get: operations["task-types-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/training/apply": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 应用养成计划到任务流程 */
        post: operations["training-apply"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/training/operators": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 列出养成候选干员 */
        get: operations["training-operators-list"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/training/plan": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 生成养成刷取计划 */
        post: operations["training-plan-create"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/training/queue": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 读取训练队列与设置 */
        get: operations["training-queue-get"];
        /** 保存训练队列与设置 */
        put: operations["training-queue-put"];
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/training/sync": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        get?: never;
        put?: never;
        /** 同步训练队列到任务流程 */
        post: operations["training-sync"];
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
    "/api/version": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        /** 获取构建与 API 版本 */
        get: operations["version-get"];
        put?: never;
        post?: never;
        delete?: never;
        options?: never;
        head?: never;
        patch?: never;
        trace?: never;
    };
}
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        ActionSummary: {
            action: string;
            configuredFacilities?: string[] | null;
            details?: {
                [key: string]: unknown;
            }[] | null;
            /** Format: int64 */
            dropCount?: number;
            drops?: string;
            /** Format: int64 */
            index: number;
            message: string;
            notFound?: string[] | null;
            observed?: boolean;
            sanityDepleted?: boolean;
            stage?: string;
            status: string;
            task: string;
            taskId: string;
            /** Format: int64 */
            times?: number;
        };
        ActivityEntry: {
            code: string;
            /** Format: int64 */
            endTime: number | null;
            name: string;
            rerun: boolean;
            stages: string[] | null;
            /** Format: int64 */
            startTime: number | null;
        };
        ActivityFailure: {
            message: string;
            source: string;
        };
        ActivityView: {
            activities: components["schemas"]["ActivityEntry"][] | null;
            clientType: string;
            code: string | null;
            /** Format: int64 */
            dataUpdatedAt: number | null;
            /** Format: int64 */
            endTime: number | null;
            failure: components["schemas"]["ActivityFailure"];
            name: string | null;
            rerun: boolean;
            resourceCollection: components["schemas"]["ResourceCollectionView"];
            source: string;
            stages: string[] | null;
            /** Format: int64 */
            startTime: number | null;
            status: string;
        };
        BlackFlowActionPoints: {
            /** Format: int64 */
            after: number | null;
            at: string | null;
            /** Format: int64 */
            before: number | null;
        };
        BlackFlowMilestone: {
            at: string | null;
            /** Format: int64 */
            floor: number | null;
            id: string;
            /** Format: int64 */
            progress: number | null;
            status: string;
        };
        BlackFlowNode: {
            id: string;
            name: string | null;
            type: string | null;
        };
        BlackFlowProgress: {
            actionPoints: components["schemas"]["BlackFlowActionPoints"];
            currentNode: components["schemas"]["BlackFlowNode"];
            currentNodeAt: string | null;
            /** Format: int64 */
            floor: number | null;
            floorAt: string | null;
            lastNodeResolution: components["schemas"]["BlackFlowResolution"];
            lastRoute: components["schemas"]["BlackFlowRoute"];
            milestones: components["schemas"]["BlackFlowMilestone"][] | null;
            observed: boolean;
            strategy: components["schemas"]["BlackFlowStrategy"];
            updatedAt: string | null;
            warnings?: components["schemas"]["BlackFlowWarning"][] | null;
        };
        BlackFlowResolution: {
            at: string | null;
            eventName: string | null;
            /** Format: int64 */
            floor: number | null;
            node: components["schemas"]["BlackFlowNode"];
            progress: string | null;
        };
        BlackFlowRoute: {
            /** Format: int64 */
            actionPointsAfter: number | null;
            /** Format: int64 */
            actionPointsBefore: number | null;
            arrived: boolean;
            at: string | null;
            decisiveMilestoneIds?: string[] | null;
            /** Format: int64 */
            exactCost: number | null;
            /** Format: int64 */
            floor: number | null;
            landing: components["schemas"]["BlackFlowNode"];
            movement: string | null;
            /** Format: int64 */
            predictedCost: number | null;
            reasonCategory?: string;
            /** Format: int64 */
            safetyMargin?: number;
            target: components["schemas"]["BlackFlowNode"];
            usesInferredEdge?: boolean;
        };
        BlackFlowStrategy: {
            at: string | null;
            /** Format: int64 */
            cultivatedAnimals?: number;
            cultivatedAnimalTypes?: string[] | null;
            cultivationTarget?: string;
            nextAction: string | null;
            outcome: string | null;
            profile: string | null;
            succeeded: boolean | null;
            terminationReason: string | null;
        };
        BlackFlowWarning: {
            at: string;
            code: string;
            message?: string;
        };
        ChainProfileSummary: {
            message?: string;
            profileId: string;
            profileName: string;
            status: string;
            summary: components["schemas"]["ExecutionSummary"];
        };
        CleanupLogsBody: {
            /** Format: int64 */
            maxAgeDays?: number;
            /** Format: int64 */
            maxBytes?: number;
        };
        ConfigPutBody: {
            document: {
                [key: string]: unknown;
            };
            /** Format: int64 */
            revision?: number;
        };
        ConfigResource: {
            document: {
                [key: string]: unknown;
            };
            namespace: string;
            /** Format: int64 */
            revision: number;
            updatedAt: string;
        };
        ConnectionView: {
            adbPath?: string;
            address?: string;
            autoReconnect?: boolean;
            clientType?: string;
            config?: string;
            legacyPreset?: string;
            preset?: string;
            runtimeStart?: string;
            runtimeStop?: string;
        } & {
            [key: string]: unknown;
        };
        CopilotDetailView: {
            /** Format: int64 */
            apCost: number | null;
            content: {
                [key: string]: unknown;
            };
            details?: string;
            groupNames?: string[] | null;
            /** Format: double */
            hotScore?: number;
            id: string;
            match?: components["schemas"]["CopilotMatchSummary"];
            operatorDetails?: components["schemas"]["CopilotOperatorDetail"][] | null;
            operatorNames?: string[] | null;
            operators?: string;
            presetFormation: boolean;
            recommendedMode?: string;
            stage?: string;
            stageId?: string;
            /** Format: int64 */
            statusCode: number;
            title: string;
            uploader?: string;
            uploadTime?: string;
            uri: string;
            /** Format: int64 */
            views?: number;
        };
        CopilotImportBody: {
            content: string;
            name?: string;
        };
        CopilotImportView: {
            /** Format: int64 */
            bytes: number;
            id: string;
            name: string;
            path: string;
            stage: string;
            stageId: string;
        };
        CopilotItemProgress: {
            error?: string;
            filename: string;
            /** Format: int64 */
            itemIndex: number;
            key: string;
            stage: string | null;
            status: string;
            /** Format: int64 */
            stepIndex?: number;
        };
        CopilotMatchSummary: {
            check: string[] | null;
            missing: string[] | null;
            mode: string;
            /** Format: int64 */
            totalSlots: number;
            training: string[] | null;
        };
        CopilotOperatorDetail: {
            /** Format: int64 */
            elite?: number;
            group?: string;
            /** Format: int64 */
            level?: number;
            module?: string;
            name: string;
            /** Format: int64 */
            skillLevel?: number;
        };
        CopilotProgress: {
            action?: string;
            /** Format: int64 */
            actionCount: number;
            /** Format: int64 */
            currentItem: number | null;
            items: components["schemas"]["CopilotItemProgress"][] | null;
            target?: string;
        };
        CopilotProgressContext: {
            entries: components["schemas"]["CopilotProgressEntry"][] | null;
            setId: string;
        };
        CopilotProgressEntry: {
            entryKey: string;
            /** Format: int64 */
            stepIndex: number;
        };
        CopilotRecommended: {
            uri: string;
        };
        CopilotSearchItem: {
            details?: string;
            groupNames?: string[] | null;
            /** Format: double */
            hotScore: number;
            id: string;
            match?: components["schemas"]["CopilotMatchSummary"];
            operatorDetails?: components["schemas"]["CopilotOperatorDetail"][] | null;
            operators?: string[] | null;
            recommendedMode?: string;
            stageCode?: string;
            stageId?: string;
            stageLabel?: string;
            stageName?: string;
            title?: string;
            uploader?: string;
            uploadTime?: string;
            uri: string;
            /** Format: int64 */
            views: number;
        };
        CopilotSearchResult: {
            copilots: components["schemas"]["CopilotSearchItem"][] | null;
            hasNext: boolean;
            keyword?: string;
            /** Format: int64 */
            limit: number;
            orderBy: string;
            /** Format: int64 */
            page: number;
            recommended?: components["schemas"]["CopilotRecommended"];
            stage: string;
            stageId?: string;
            /** Format: int64 */
            total?: number;
        };
        CopilotSetEntry: {
            /** Format: int64 */
            apCost: number | null;
            completed: boolean;
            /** Format: int64 */
            completedAtMs?: number;
            /** Format: int64 */
            copilotId: number;
            displayStage: string;
            /** Format: int64 */
            itemIndex: number;
            key: string;
            mode: string;
            presetFormation: boolean;
            stageId: string;
        };
        CopilotSetItem: {
            /** Format: int64 */
            apCost: number | null;
            completedModes?: string[] | null;
            details?: string;
            groupNames?: string[] | null;
            /** Format: int64 */
            id: number;
            match?: components["schemas"]["CopilotMatchSummary"];
            name: string;
            operatorDetails?: components["schemas"]["CopilotOperatorDetail"][] | null;
            operators?: string;
            presetFormation: boolean;
            recommendedMode?: string;
            stage?: string;
            stageId?: string;
            supportsRaid: boolean;
            uri: string;
        };
        CopilotSetProgressResetView: {
            profileId: string;
            setId: string;
        };
        CopilotSetView: {
            entries: components["schemas"]["CopilotSetEntry"][] | null;
            items: components["schemas"]["CopilotSetItem"][] | null;
            name: string;
            progressProfileId?: string;
            raid: string;
            setId: string;
        };
        CopilotStageCatalogEntry: {
            category: string;
            code: string;
            name: string;
            stageId: string;
            zone: string;
        };
        CreateRunBody: {
            allowResourceConsumption?: boolean;
            copilotProgress?: components["schemas"]["CopilotProgressContext"];
            dryRun?: boolean;
            /** @enum {string} */
            onFailure?: "stop" | "continue";
            pauseAfterEach?: boolean;
            profileId?: string;
            steps: components["schemas"]["StepInput"][] | null;
        };
        DailyOpenStage: {
            isOpen: boolean;
            name: string;
            stage: string;
        };
        DeleteProfileBody: {
            confirmDeleteData?: boolean;
            deleteData?: boolean;
        };
        DeleteProfileResult: {
            pendingCleanup: string[] | null;
            removedPlans: string[] | null;
        };
        DepotItemView: {
            classifyType?: string;
            /** Format: int64 */
            count: number;
            icon?: string;
            iconId?: string;
            id: string;
            name: string;
            /** Format: int64 */
            rarity?: number;
            /** Format: int64 */
            sortId?: number;
        };
        DepotView: {
            capturedAt: string | null;
            /** Format: int64 */
            itemCount: number;
            items: components["schemas"]["DepotItemView"][] | null;
            profileId: string;
            timestamp: string | null;
        };
        DeviceConnectBody: {
            profileId?: string;
        };
        DeviceCoreView: {
            available: boolean;
            connected: boolean;
            poisoned: boolean;
            version?: string;
        };
        DeviceDiscoveryResult: {
            devices: components["schemas"]["DiscoveredDevice"][] | null;
            message?: string;
            success: boolean;
        };
        DeviceErrorView: {
            code: string;
            message: string;
        };
        DeviceReconcileBody: {
            confirm?: boolean;
            profileId?: string;
        };
        DeviceView: {
            adbPath: string;
            address: string;
            clientType: string;
            config: string;
            connected: boolean;
            core: components["schemas"]["DeviceCoreView"];
            deviceKey: string;
            lastError?: components["schemas"]["DeviceErrorView"];
            reconciledAt?: string;
            state: string;
        };
        DiscoveredDevice: {
            adbPath?: string;
            address: string;
            details?: string;
            source: string;
            state: string;
        };
        DropItem: {
            /** Format: int64 */
            count: number;
            itemId?: string;
            name: string;
        };
        DropListPage: {
            items: components["schemas"]["DropRecordView"][] | null;
            nextCursor: string | null;
        };
        DropRecordView: {
            businessDate: string;
            /** Format: int64 */
            id: number;
            items: components["schemas"]["DropItem"][] | null;
            /** Format: int64 */
            maxSanity?: number;
            /** Format: double */
            medicine: number;
            mode: string;
            profileId: string;
            recordKey?: string;
            /** Format: int64 */
            sanity: number | null;
            /** Format: int64 */
            sanityBefore?: number;
            source: string;
            stage: string;
            /** Format: double */
            stone: number;
            /** Format: int64 */
            times: number;
            timestamp: string;
        };
        DropStatsDay: {
            /** Format: int64 */
            battles: number;
            date: string;
            items: {
                [key: string]: number;
            };
            /** Format: double */
            medicine: number;
            /** Format: int64 */
            sanity: number;
            /** Format: double */
            stone: number;
        };
        DropStatsGroup: {
            /** Format: int64 */
            battles: number;
            /** Format: int64 */
            count: number;
            key: string;
            name: string;
            /** Format: int64 */
            sanity: number;
        };
        DropStatsItem: {
            /** Format: int64 */
            count: number;
            iconId?: string;
            id?: string;
            name: string;
            /** Format: int64 */
            rarity?: number;
            stages: {
                [key: string]: number;
            };
        };
        DropStatsStage: {
            /** Format: int64 */
            battles: number;
            items: {
                [key: string]: number;
            };
            /** Format: int64 */
            sanity: number;
        };
        DropStatsTotal: {
            /** Format: int64 */
            battles: number;
            /** Format: double */
            medicine: number;
            /** Format: int64 */
            records: number;
            /** Format: int64 */
            sanity: number;
            /** Format: double */
            stone: number;
        };
        DropStatsView: {
            dailyTrend: components["schemas"]["DropStatsDay"][] | null;
            dateRange: {
                [key: string]: unknown;
            };
            from: string | null;
            groupBy: string;
            groups: components["schemas"]["DropStatsGroup"][] | null;
            items: {
                [key: string]: components["schemas"]["DropStatsItem"];
            };
            stages: {
                [key: string]: components["schemas"]["DropStatsStage"];
            };
            to: string | null;
            total: components["schemas"]["DropStatsTotal"];
        };
        ErrorInfo: {
            code: string;
            details?: {
                [key: string]: unknown;
            };
            message: string;
            retryable: boolean;
            /** Format: int64 */
            statusCode?: number;
        };
        ErrorSummary: {
            error: string;
            task: string;
        };
        Example: {
            params: {
                [key: string]: unknown;
            };
            title: string;
        };
        ExecutionSummary: {
            actions: components["schemas"]["ActionSummary"][] | null;
            /** Format: int64 */
            durationMs: number;
            errors: components["schemas"]["ErrorSummary"][] | null;
            /** Format: int64 */
            failedCount: number;
            reports: components["schemas"]["ReportSummary"][] | null;
            /** Format: int64 */
            skippedCount: number;
            /** Format: int64 */
            successCount: number;
            summaries: components["schemas"]["TaskDetailSummary"][] | null;
            taskResults: components["schemas"]["TaskResultSummary"][] | null;
            warnings: string[] | null;
        };
        FightDrop: {
            /** Format: int64 */
            count: number;
            itemId?: string;
            name: string;
        };
        FightObserved: {
            fightTimes: boolean;
            sanityBeforeStage: boolean;
            stageDrops: boolean;
        };
        FightProgress: {
            /** Format: int64 */
            currentStage: number;
            stages: components["schemas"]["FightStageProgress"][] | null;
            totals: components["schemas"]["FightTotals"];
            /** Format: int64 */
            totalStages: number;
        };
        FightStageProgress: {
            /** Format: int64 */
            battles: number;
            drops: components["schemas"]["FightDrop"][] | null;
            /** Format: int64 */
            durationMs?: number;
            /** Format: int64 */
            maxSanity?: number;
            observed?: components["schemas"]["FightObserved"];
            /** Format: int64 */
            sanity?: number;
            /** Format: int64 */
            sanityAfter: number | null;
            /** Format: int64 */
            sanityBefore: number | null;
            stage: string;
            state: string;
            /** Format: int64 */
            times: number;
        };
        FightTotals: {
            /** Format: int64 */
            battles: number;
            /** Format: int64 */
            medicine: number;
            /** Format: int64 */
            sanitySpent: number;
            sanityUnknown?: boolean;
            /** Format: int64 */
            stone: number;
        };
        Info: {
            availability: string;
            description: string;
            examples: components["schemas"]["Example"][] | null;
            resultKind: string;
            safety: string;
            schema: unknown;
            title: string;
            type: string;
        };
        InfrastScheduleDocument: {
            document: {
                [key: string]: unknown;
            };
            name: string;
            /** Format: int64 */
            planCount: number;
            valid: boolean;
        };
        InfrastScheduleList: {
            items: components["schemas"]["InfrastScheduleSummary"][] | null;
        };
        InfrastScheduleSummary: {
            name: string;
            /** Format: int64 */
            planCount: number;
            /** Format: int64 */
            size: number;
            title?: string;
            updatedAt: string;
            valid: boolean;
        };
        LMDRequirement: {
            /** Format: int64 */
            have: number;
            /** Format: int64 */
            needed: number;
            /** Format: int64 */
            stillNeeded: number;
        };
        LogCleanupResult: {
            /** Format: int64 */
            freedBytes: number;
            /** Format: int64 */
            removedFiles: number;
        };
        LogFileList: {
            items: components["schemas"]["LogFileView"][] | null;
        };
        LogFileView: {
            filename: string;
            runId: string;
            /** Format: int64 */
            sizeBytes: number;
            updatedAt: string;
        };
        LogPage: {
            hasMore: boolean;
            items: components["schemas"]["Record"][] | null;
            nextCursor: string;
        };
        MaintenanceActivePointer: {
            activatedAt: string;
            path: string;
            sha256?: string;
            version: string;
        };
        MaintenanceCancelBody: {
            jobId?: string;
        };
        MaintenanceComponentCheck: {
            available: boolean;
            currentVersion?: string;
            error?: string;
            latestVersion?: string;
        };
        MaintenanceCoreUpdateBody: {
            channel?: string;
            sha256?: string;
            version?: string;
        };
        MaintenanceDiagnostics: {
            active: boolean;
            coreActive: components["schemas"]["MaintenanceActivePointer"];
            lastJob: components["schemas"]["MaintenanceJobView"];
            referenceData: components["schemas"]["ReferenceDataStatus"];
            resourceActive: components["schemas"]["MaintenanceActivePointer"];
            resourceReady: boolean;
            resourceVersion?: string;
        };
        MaintenanceJobError: {
            code: string;
            message: string;
        };
        MaintenanceJobView: {
            channel?: string;
            error?: components["schemas"]["MaintenanceJobError"];
            finishedAt?: string;
            id: string;
            kind: string;
            previousVersion?: string;
            /** Format: int64 */
            progressPercent?: number;
            runtimeVersion?: string;
            sha256?: string;
            stage: string;
            startedAt?: string;
            trigger?: string;
            updatedAt?: string;
            version?: string;
        };
        MaintenanceResourceUpdateBody: {
            sha256?: string;
        };
        MaintenanceUpdateCheck: {
            core: components["schemas"]["MaintenanceComponentCheck"];
            resource: components["schemas"]["MaintenanceComponentCheck"];
        };
        MiniGameCatalogView: {
            clientType: string;
            /** Format: int64 */
            dataUpdatedAt: number | null;
            entries: components["schemas"]["MiniGameEntryView"][] | null;
            failure: components["schemas"]["ActivityFailure"];
            source: string;
            status: string;
        };
        MiniGameEntryView: {
            activity?: string;
            category: string;
            display: string;
            /** Format: int64 */
            endTime: number | null;
            minimumRequired?: string;
            /** Format: int64 */
            startTime: number | null;
            tip?: string;
            value: string;
        };
        NotificationsTestBody: {
            channel: string;
            config?: {
                [key: string]: unknown;
            };
        };
        NotificationTestResult: {
            channel: string;
            message: string;
            success: boolean;
        };
        OpenStagesView: {
            allResourceStagesOpen: boolean;
            clientType: string;
            closed: components["schemas"]["DailyOpenStage"][] | null;
            gameDate: string;
            open: components["schemas"]["DailyOpenStage"][] | null;
            /** Format: int64 */
            weekday: number;
        };
        OperatorListBody: {
            items: components["schemas"]["OperatorView"][] | null;
        };
        OperatorView: {
            avatarUrl: string;
            id: string;
            name: string;
            position?: string;
            profession?: string;
            quote: string;
            /** Format: int64 */
            rarity?: number;
        };
        OperBoxView: {
            allOpers: {
                [key: string]: unknown;
            }[] | null;
            capturedAt: string | null;
            data: {
                [key: string]: unknown;
            }[] | null;
            /** Format: int64 */
            operCount: number;
            /** Format: int64 */
            operTotal: number;
            profileId: string;
            recognition: components["schemas"]["RecognitionSummary"];
            timestamp: string | null;
        };
        OperProgress: {
            details: components["schemas"]["OperProgressDetail"][] | null;
            observed: boolean;
            summary: components["schemas"]["OperProgressSummary"];
        };
        OperProgressDetail: {
            at: string;
            /** Format: int64 */
            elite?: number;
            name?: string;
            result?: string;
            resultDetail?: string;
            role?: string;
            /** Format: int64 */
            skillLevel?: number;
            skillMastery?: number[] | null;
        };
        OperProgressPlan: {
            /** Format: int64 */
            elite?: number;
            name: string;
            role?: string;
            /** Format: int64 */
            skillLevel?: number;
            skillMastery?: number[] | null;
        };
        OperProgressSummary: {
            at?: string;
            /** Format: int64 */
            failed: number;
            finished: components["schemas"]["OperProgressPlan"][] | null;
            /** Format: int64 */
            skipped: number;
            /** Format: int64 */
            success: number;
        };
        PlanCreateBody: {
            /** @enum {string} */
            failurePolicy?: "stop" | "continue";
            name: string;
            profileIds: string[] | null;
            schedule?: components["schemas"]["ScheduleBody"];
            timezoneProfileId?: string;
        };
        PlanExecuteBody: {
            allowResourceConsumption?: boolean;
        };
        PlanListBody: {
            items: components["schemas"]["PlanView"][] | null;
        };
        PlanPreview: {
            requirements: components["schemas"]["PlanPreviewRequirements"];
            steps: components["schemas"]["PlanPreviewStep"][] | null;
            warnings: components["schemas"]["PlanPreviewWarning"][] | null;
        };
        PlanPreviewRequirements: {
            consumesResources: boolean;
            /** Format: int64 */
            medicine: number;
            /** Format: int64 */
            stone: number;
        };
        PlanPreviewStep: {
            name?: string;
            params: unknown;
            type: string;
        };
        PlanPreviewWarning: {
            code: string;
            message: string;
            /** Format: int64 */
            stepIndex?: number;
        };
        PlanSnapshot: {
            onFailure: string;
            steps: components["schemas"]["StepDefinition"][] | null;
        };
        PlanUpdateBody: {
            /** @enum {string} */
            failurePolicy?: "stop" | "continue";
            name?: string;
            profileIds?: string[];
            schedule?: components["schemas"]["ScheduleBody"];
            timezoneProfileId?: string | null;
        };
        PlanView: {
            createdAt: string;
            failurePolicy: string;
            id: string;
            name: string;
            planRevision: string;
            profileIds: string[] | null;
            schedule: components["schemas"]["ScheduleView"];
            timezoneProfileId: string | null;
            updatedAt: string;
        };
        PreviewIssue: {
            code: string;
            message: string;
        };
        PreviewLiveState: {
            devices: string[] | null;
            deviceViewers?: {
                [key: string]: number;
            };
            note?: string;
            serverRunning: boolean;
            /** Format: int64 */
            udpPort: number;
            /** Format: int64 */
            viewers: number;
        };
        PreviewScrcpyOptions: {
            /** Format: int64 */
            bitrate: number;
            /** Format: int64 */
            maxFps: number;
            /** Format: int64 */
            maxSize: number;
        };
        PreviewSessionAnswer: {
            answer: components["schemas"]["PreviewSessionDescription"];
            sessionId: string;
        };
        PreviewSessionCreateBody: {
            deviceId?: string;
            offer: components["schemas"]["PreviewSessionDescription"];
            profileId?: string;
            scrcpyOptions?: components["schemas"]["PreviewScrcpyOptions"];
        };
        PreviewSessionDescription: {
            sdp: string;
            type: string;
        };
        PreviewSnapshotState: {
            available: boolean;
            capturedAt: string | null;
            error?: components["schemas"]["PreviewIssue"];
            fresh: boolean;
            /** Format: int64 */
            height?: number;
            /** Format: int64 */
            width?: number;
        };
        PreviewState: {
            defaultMode: string;
            frameUrl: string;
            live: components["schemas"]["PreviewLiveState"];
            snapshot: components["schemas"]["PreviewSnapshotState"];
            /** Format: int64 */
            snapshotIntervalSeconds: number;
        };
        Problem: {
            code: string;
            detail?: string;
            details?: {
                [key: string]: unknown;
            };
            errors?: components["schemas"]["ProblemError"][] | null;
            /** Format: uri */
            instance?: string;
            requestId?: string;
            retryable: boolean;
            /** Format: int64 */
            status: number;
            title: string;
            /** Format: uri */
            type: string;
        };
        ProblemError: {
            code: string;
            message: string;
            pointer: string;
        };
        ProfileCreateBody: {
            connection?: components["schemas"]["ConnectionView"];
            instanceOptions?: {
                [key: string]: unknown;
            };
            name: string;
            taskFlow?: unknown;
        };
        ProfileImportBody: {
            name?: string;
            profileName: string;
        };
        ProfileImportCandidate: {
            name: string;
        };
        ProfileImportCandidateList: {
            items: components["schemas"]["ProfileImportCandidate"][] | null;
        };
        ProfileListBody: {
            items: components["schemas"]["ProfileView"][] | null;
        };
        ProfileProgress: {
            profileId: string;
            profileName?: string;
            status: string;
        };
        ProfileUpdateBody: {
            connection?: components["schemas"]["ConnectionView"];
            instanceOptions?: {
                [key: string]: unknown;
            };
            name?: string;
            taskFlow?: unknown;
        };
        ProfileView: {
            active: boolean;
            connection: components["schemas"]["ConnectionView"];
            createdAt: string;
            id: string;
            instanceOptions: {
                [key: string]: unknown;
            };
            name: string;
            taskFlow: unknown;
            updatedAt: string;
        };
        Progress: {
            copilot?: components["schemas"]["CopilotProgress"];
            /** Format: int64 */
            currentProfileIndex?: number;
            currentStage?: unknown;
            /** Format: int64 */
            currentStep: number;
            currentType?: string;
            degraded?: boolean;
            fight?: components["schemas"]["FightProgress"];
            operProgress?: components["schemas"]["OperProgress"];
            planId?: string;
            profiles?: components["schemas"]["ProfileProgress"][] | null;
            reclamation?: components["schemas"]["ReclamationProgress"];
            roguelike?: components["schemas"]["RoguelikeProgress"];
            steps: components["schemas"]["StepProgress"][] | null;
            stopIntent?: string;
            switchTheme?: components["schemas"]["SwitchThemeProgress"];
            /** Format: int64 */
            totalProfiles?: number;
            /** Format: int64 */
            totalSteps: number;
        };
        ReclamationProgress: {
            currentAction: string | null;
            currentNode: string | null;
            events: components["schemas"]["RoguelikeEventEntry"][] | null;
            /** Format: int64 */
            mode: number | null;
            observed: boolean;
            phase: string;
            theme: string;
        };
        RecognitionSummary: {
            /** Format: int64 */
            owned: number;
            status: string;
            /** Format: int64 */
            total: number;
        };
        Record: {
            cardSplit?: string;
            data?: {
                [key: string]: unknown;
            };
            kind: string;
            level: string;
            raw?: string;
            runId?: string;
            /** Format: int64 */
            seq: number;
            source: string;
            /** Format: int64 */
            stepIndex?: number;
            subTask?: string;
            summary: string;
            taskChain?: string;
            /** Format: int64 */
            taskId?: number;
            tone?: string;
            /** Format: int64 */
            ts: number;
            visibility: string;
            what?: string;
        };
        RecoveryView: {
            deviceState: string;
            previousState: string | null;
            source: string;
        };
        ReferenceDataStatus: {
            gamedata: components["schemas"]["ReferenceGroupStatus"];
            lastError?: string;
            penguin: components["schemas"]["ReferenceGroupStatus"];
            status: string;
            updatedAt?: string;
        };
        ReferenceGroupStatus: {
            lastError?: string;
            status: string;
            updatedAt?: string;
        };
        ReportSummary: {
            message: string;
            provider: string;
            stage?: string;
            status: string;
        };
        ResourceCollectionView: {
            /** Format: int64 */
            endTime: number | null;
            open: boolean;
            /** Format: int64 */
            startTime: number | null;
            tip: string | null;
        };
        Result: {
            completion: string;
            message?: string;
            steps: components["schemas"]["StepResult"][] | null;
            summary: components["schemas"]["Summary"];
        };
        RoguelikeCombatProgress: {
            endedAt?: string;
            inCombat: boolean;
            stage: string | null;
            startedAt?: string;
        };
        RoguelikeEventEntry: {
            at: string;
            name: string;
            option?: string;
            type: string;
        };
        RoguelikeInvestmentProgress: {
            /** Format: int64 */
            count: number | null;
            /** Format: int64 */
            deposit: number | null;
            full: boolean | null;
            reachedLimit?: boolean;
            /** Format: int64 */
            rounds: number;
            /** Format: int64 */
            total: number | null;
        };
        RoguelikeProgress: {
            blackflow?: components["schemas"]["BlackFlowProgress"];
            collectibles: unknown;
            combat: components["schemas"]["RoguelikeCombatProgress"];
            /** Format: int64 */
            currentFloor: number | null;
            currentNode: string | null;
            degraded: boolean;
            investment: components["schemas"]["RoguelikeInvestmentProgress"];
            /** Format: int64 */
            mode: number | null;
            observed: boolean;
            operators: unknown;
            recentEvents: components["schemas"]["RoguelikeEventEntry"][] | null;
            recentRuns: components["schemas"]["RoguelikeRunEntry"][] | null;
            settlement: components["schemas"]["RoguelikeSettlementProgress"];
            squad: unknown;
            theme: string;
        };
        RoguelikeRunEntry: {
            endedAt?: string;
            /** Format: int64 */
            floor: number | null;
            /** Format: int64 */
            index: number;
            result: string;
            /** Format: int64 */
            score: number | null;
        };
        RoguelikeSettlementProgress: {
            /** Format: int64 */
            boss?: number;
            /** Format: int64 */
            collection?: number;
            /** Format: int64 */
            combat?: number;
            /** Format: int64 */
            difficulty?: number;
            /** Format: int64 */
            emergency?: number;
            /** Format: int64 */
            exp?: number;
            /** Format: int64 */
            floor: number | null;
            gamePass: boolean | null;
            /** Format: int64 */
            recruit?: number;
            /** Format: int64 */
            score: number | null;
            skill?: string;
            /** Format: int64 */
            steps: number | null;
        };
        RunErrorView: {
            code: string;
            details?: {
                [key: string]: unknown;
            };
            message: string;
            retryable: boolean;
            /** Format: int64 */
            statusCode?: number;
        };
        RunEventPage: {
            items: components["schemas"]["RunEventView"][] | null;
            nextCursor: string;
        };
        RunEventView: {
            at: string;
            payload?: unknown;
            /** Format: int64 */
            seq: number;
            type: string;
        };
        RunLinks: {
            self: string;
            stop: string;
        };
        RunListPage: {
            items: components["schemas"]["RunView"][] | null;
            nextCursor: string | null;
        };
        RunView: {
            createdAt: string;
            deviceKey: string;
            error: components["schemas"]["RunErrorView"];
            finishedAt: string | null;
            id: string;
            links: components["schemas"]["RunLinks"];
            operationId: string;
            plan: components["schemas"]["PlanSnapshot"];
            planId: string | null;
            profileId: string | null;
            progress: components["schemas"]["Progress"];
            recovery: components["schemas"]["RecoveryView"];
            result: components["schemas"]["Result"];
            /** Format: int64 */
            revision: number;
            startedAt: string | null;
            state: string;
        };
        ScheduleBody: {
            enabled: boolean;
            pausedTimes: string[] | null;
            times: string[] | null;
        };
        ScheduleView: {
            enabled: boolean;
            lastError: string | null;
            pausedTimes: string[] | null;
            registeredAt: string | null;
            times: string[] | null;
        };
        StepDefinition: {
            name?: string;
            params?: unknown;
            pinned?: boolean;
            required: boolean;
            smart?: boolean;
            sourceTaskKey?: string;
            trainingOperators?: string[] | null;
            type: string;
        };
        StepInput: {
            name?: string;
            params?: unknown;
            type: string;
        };
        StepProgress: {
            /** Format: int64 */
            index: number;
            progress?: unknown;
            state: string;
            type: string;
        };
        StepResult: {
            data?: unknown;
            error?: components["schemas"]["ErrorInfo"];
            finishedAt?: string;
            /** Format: int64 */
            index: number;
            pinned?: boolean;
            reason?: string;
            required: boolean;
            smart?: boolean;
            sourceTaskKey?: string;
            startedAt?: string;
            state: string;
            trainingOperators?: string[] | null;
            type: string;
        };
        StopRunBody: {
            /** @enum {string} */
            mode?: "now" | "afterCombat";
        };
        StopRunResponse: {
            alreadyStopping?: boolean;
            alreadyTerminal?: boolean;
            createdAt: string;
            deviceKey: string;
            error: components["schemas"]["RunErrorView"];
            finishedAt: string | null;
            id: string;
            links: components["schemas"]["RunLinks"];
            operationId: string;
            plan: components["schemas"]["PlanSnapshot"];
            planId: string | null;
            profileId: string | null;
            progress: components["schemas"]["Progress"];
            recovery: components["schemas"]["RecoveryView"];
            result: components["schemas"]["Result"];
            /** Format: int64 */
            revision: number;
            startedAt: string | null;
            state: string;
        };
        Summary: {
            actions: components["schemas"]["ActionSummary"][] | null;
            /** Format: int64 */
            durationMs: number;
            errors: components["schemas"]["ErrorSummary"][] | null;
            /** Format: int64 */
            failed: number;
            /** Format: int64 */
            failedCount: number;
            /** Format: int64 */
            failedProfiles: number;
            /** Format: int64 */
            pendingProfiles: number;
            planId?: string;
            planName?: string;
            profiles?: components["schemas"]["ChainProfileSummary"][] | null;
            reports: components["schemas"]["ReportSummary"][] | null;
            /** Format: int64 */
            skipped: number;
            /** Format: int64 */
            skippedCount: number;
            stopped: boolean;
            /** Format: int64 */
            stoppedCount?: number;
            /** Format: int64 */
            succeeded: number;
            /** Format: int64 */
            succeededProfiles: number;
            /** Format: int64 */
            successCount: number;
            summaries: components["schemas"]["TaskDetailSummary"][] | null;
            taskResults: components["schemas"]["TaskResultSummary"][] | null;
            /** Format: int64 */
            total: number;
            /** Format: int64 */
            totalProfiles: number;
            /** Format: int64 */
            unknown: number;
            warnings: string[] | null;
        };
        SwitchThemeProgress: {
            currentAction?: string;
            notFound: string[] | null;
            observed: boolean;
            skipped: boolean;
            status: string;
            themes: string[] | null;
        };
        TaskDetailSummary: {
            drops?: string;
            stage?: string;
            task: string;
            times?: string;
        };
        TaskResultSummary: {
            status: string;
            task: string;
            taskId: string;
        };
        TaskTypesBody: {
            items: components["schemas"]["Info"][] | null;
        };
        TrainingApplyBody: {
            plan: {
                [key: string]: unknown;
            };
            profileId?: string;
            settings?: {
                [key: string]: unknown;
            };
        };
        TrainingApplyResult: {
            flowName: string;
            flowSync: components["schemas"]["TrainingFlowSync"];
            hasFallback: boolean;
            profile?: components["schemas"]["ProfileView"];
            profileId: string;
            queueRevision: string;
            queueUpdated: boolean;
            scheduleSync: components["schemas"]["TrainingScheduleSync"];
            /** Format: int64 */
            stageCount: number;
            success: boolean;
            taskName: string;
            /** Format: int64 */
            totalStages: number;
            warnings?: string[] | null;
        };
        TrainingElitePlan: {
            chips?: components["schemas"]["TrainingMaterialRequirement"][] | null;
            /** Format: int64 */
            lmd?: number;
            materials?: components["schemas"]["TrainingMaterialRequirement"][] | null;
        };
        TrainingFlowSync: {
            error?: string;
            flowName: string;
            mode?: string;
            status: string;
            syncedRevision?: string;
            taskName: string;
        };
        TrainingMaterialHierarchyEntry: {
            children: unknown[] | null;
            /** Format: int64 */
            have: number;
            iconId?: string;
            id: string;
            name: string;
            /** Format: int64 */
            needed: number;
            /** Format: int64 */
            stillNeeded: number;
        };
        TrainingMaterialNeed: {
            /** Format: int64 */
            have: number;
            id: string;
            name: string;
            /** Format: int64 */
            needed: number;
            /** Format: int64 */
            stillNeeded: number;
        };
        TrainingMaterialRequirement: {
            /** Format: int64 */
            count: number;
            id: string;
            name: string;
        };
        TrainingOperatorCandidate: {
            canTrain: boolean;
            /** Format: int64 */
            currentElite: number;
            /** Format: int64 */
            currentLevel: number;
            disabledReason: string | null;
            hasMaterialData: boolean;
            id: string;
            materials: {
                [key: string]: components["schemas"]["TrainingElitePlan"];
            };
            name: string;
            owned: boolean;
            ownership: string;
            position?: string;
            /** Format: int64 */
            potential: number;
            profession: string;
            /** Format: int64 */
            rarity: number;
            /** Format: int64 */
            targetElite: number;
            trainingStatus: string;
        };
        TrainingOperatorList: {
            /** Format: int64 */
            count: number;
            operators: components["schemas"]["TrainingOperatorCandidate"][] | null;
            profileId: string;
            recognition: components["schemas"]["TrainingOperatorRecognitionSummary"];
        };
        TrainingOperatorRecognitionSummary: {
            missing: string[] | null;
            /** Format: int64 */
            owned: number;
            recognizedAt: string | null;
            status: string;
            /** Format: int64 */
            total: number;
            /** Format: int64 */
            unknown: number;
        };
        TrainingPlan: {
            clientType?: string;
            closedStages: components["schemas"]["TrainingPlanStage"][] | null;
            dropDataInfo?: {
                [key: string]: unknown;
            };
            /** Format: int64 */
            estimatedTime?: number;
            gameDate?: string;
            materialHierarchy: components["schemas"]["TrainingMaterialHierarchyEntry"][] | null;
            materials?: components["schemas"]["TrainingMaterialNeed"][] | null;
            mode: string;
            openStages: components["schemas"]["TrainingPlanStage"][] | null;
            operators: components["schemas"]["TrainingPlanOperator"][] | null;
            profileId: string;
            queueRevision: string;
            stages: components["schemas"]["TrainingPlanStage"][] | null;
            summary?: components["schemas"]["TrainingPlanSummary"];
            /** Format: int64 */
            totalSanity: number;
            warnings: string[] | null;
        };
        TrainingPlanBody: {
            clientType?: string;
            mode?: string;
            profileId?: string;
        };
        TrainingPlanOperator: {
            /** Format: int64 */
            currentElite: number;
            id: string;
            materials: components["schemas"]["TrainingMaterialNeed"][] | null;
            name: string;
            /** Format: int64 */
            rarity?: number;
            /** Format: int64 */
            targetElite: number;
        };
        TrainingPlanStage: {
            /** Format: int64 */
            apCost: number;
            dataSource: string;
            isOpen: boolean;
            materials: components["schemas"]["TrainingPlanStageMaterial"][] | null;
            /** Format: int64 */
            sanity: number;
            /** Format: int64 */
            sanityPerRun: number;
            stage: string;
            stageId?: string;
            /** Format: int64 */
            totalTimes: number;
        };
        TrainingPlanStageMaterial: {
            /** Format: int64 */
            count: number;
            id: string;
            name: string;
        };
        TrainingPlanSummary: {
            /** Format: int64 */
            backlogCount: number;
            clientType: string;
            /** Format: int64 */
            closedStageCount: number;
            gameDate: string;
            /** Format: int64 */
            openStageCount: number;
            todayClosedResourceStages: unknown[] | null;
            todayOpenResourceStages: unknown[] | null;
        };
        TrainingQueueItemView: {
            addedAt?: string;
            /** Format: int64 */
            currentElite: number;
            isComplete: boolean;
            lmd: components["schemas"]["LMDRequirement"];
            materials: components["schemas"]["TrainingMaterialNeed"][] | null;
            operator: {
                [key: string]: unknown;
            };
            operatorId: string;
            /** Format: int64 */
            priority?: number;
            /** Format: int64 */
            progress: number;
            status?: string;
            /** Format: int64 */
            targetElite: number;
        };
        TrainingQueuePutBody: {
            profileId?: string;
            queue?: {
                [key: string]: unknown;
            }[];
            revision?: string;
            settings?: {
                [key: string]: unknown;
            };
        };
        TrainingQueueSnapshot: {
            clientType: string;
            flowSync: components["schemas"]["TrainingFlowSync"];
            gameDate: string;
            lastUpdated: string;
            profileId: string;
            queue: components["schemas"]["TrainingQueueItemView"][] | null;
            revision: string;
            settings: {
                [key: string]: unknown;
            };
        };
        TrainingScheduleSync: {
            attempted: boolean;
            message: string | null;
            success: boolean;
        };
        TrainingSyncBody: {
            profileId?: string;
        };
        TrainingSyncResult: {
            flowName?: string;
            flowSync: components["schemas"]["TrainingFlowSync"];
            hasFallback?: boolean;
            queueRevision: string;
            queueUpdated: boolean;
            scheduleSync: components["schemas"]["TrainingScheduleSync"];
            /** Format: int64 */
            stageCount?: number;
            success?: boolean;
            taskName?: string;
            /** Format: int64 */
            totalStages?: number;
            warnings?: string[] | null;
        };
        VersionBody: {
            apiVersion: string;
            build: string;
        };
    };
    responses: never;
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export interface operations {
    "config-get": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                namespace: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConfigResource"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "config-put": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                namespace: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ConfigPutBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConfigResource"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "copilot-sets-get": {
        parameters: {
            query?: {
                profileId?: string;
                raid?: string;
            };
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CopilotSetView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Bad Gateway */
            502: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "copilot-sets-reset-progress": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CopilotSetProgressResetView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "copilots-search": {
        parameters: {
            query?: {
                document?: string;
                level?: string;
                limit?: number;
                operator?: string;
                orderBy?: string;
                page?: number;
                profileId?: string;
                query?: string;
                stage?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CopilotSearchResult"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Bad Gateway */
            502: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "copilots-get": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path: {
                id: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CopilotDetailView"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Bad Gateway */
            502: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "copilots-import": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CopilotImportBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CopilotImportView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "copilots-stages-list": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["CopilotStageCatalogEntry"][] | null;
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Bad Gateway */
            502: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-activity-get": {
        parameters: {
            query?: {
                clientType?: string;
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ActivityView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-depot-get": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DepotView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-drops-list": {
        parameters: {
            query?: {
                cursor?: string;
                from?: string;
                item?: string;
                limit?: number;
                profileId?: string;
                stage?: string;
                to?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DropListPage"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-drops-stats": {
        parameters: {
            query?: {
                from?: string;
                groupBy?: string;
                item?: string;
                profileId?: string;
                stage?: string;
                to?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DropStatsView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-minigames-list": {
        parameters: {
            query?: {
                clientType?: string;
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MiniGameCatalogView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-operators-list": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OperatorListBody"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-operbox-get": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OperBoxView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "data-stages-open": {
        parameters: {
            query?: {
                clientType?: string;
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["OpenStagesView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-get": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeviceView"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-connect": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["DeviceConnectBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeviceView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Service Unavailable */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-discover": {
        parameters: {
            query?: {
                adbPath?: string;
                address?: string;
                clientType?: string;
                preset?: string;
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeviceDiscoveryResult"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-preview-get": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PreviewState"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-preview-session-create": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PreviewSessionCreateBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PreviewSessionAnswer"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Service Unavailable */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-preview-session-delete": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                sessionId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-reconcile": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["DeviceReconcileBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeviceView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Service Unavailable */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "device-screenshot": {
        parameters: {
            query?: {
                profileId?: string;
                source?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    "Content-Type"?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": string;
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Service Unavailable */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "infrast-schedules-list": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InfrastScheduleList"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "infrast-schedules-get": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InfrastScheduleDocument"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "infrast-schedules-put": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                name: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    [key: string]: unknown;
                };
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["InfrastScheduleDocument"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "logs-list": {
        parameters: {
            query?: {
                beforeSeq?: number;
                cursor?: string;
                from?: number;
                keyword?: string;
                kind?: string;
                level?: string;
                limit?: number;
                profileId?: string;
                runId?: string;
                source?: string;
                subtask?: string;
                taskchain?: string;
                to?: number;
                visibility?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LogPage"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "logs-cleanup": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["CleanupLogsBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LogCleanupResult"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "logs-files-list": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["LogFileList"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "maintenance-update-cancel": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["MaintenanceCancelBody"];
            };
        };
        responses: {
            /** @description Accepted */
            202: {
                headers: {
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MaintenanceJobView"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "maintenance-update-check": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MaintenanceUpdateCheck"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "maintenance-core-update": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["MaintenanceCoreUpdateBody"];
            };
        };
        responses: {
            /** @description Accepted */
            202: {
                headers: {
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MaintenanceJobView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "maintenance-diagnostics-get": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MaintenanceDiagnostics"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "maintenance-reference-refresh": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ReferenceDataStatus"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "maintenance-resource-update": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["MaintenanceResourceUpdateBody"];
            };
        };
        responses: {
            /** @description Accepted */
            202: {
                headers: {
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["MaintenanceJobView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "notifications-get": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConfigResource"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "notifications-put": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": {
                    [key: string]: unknown;
                };
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ConfigResource"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "notifications-test": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["NotificationsTestBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["NotificationTestResult"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Bad Gateway */
            502: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-list": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PlanListBody"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-create": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PlanCreateBody"];
            };
        };
        responses: {
            /** @description Created */
            201: {
                headers: {
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PlanView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-get": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                planId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PlanView"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-put": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                planId: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["PlanUpdateBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PlanView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-delete": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                planId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description No Content */
            204: {
                headers: {
                    [name: string]: unknown;
                };
                content?: never;
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-execute": {
        parameters: {
            query?: never;
            header?: {
                "Idempotency-Key"?: string;
            };
            path: {
                planId: string;
            };
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["PlanExecuteBody"];
            };
        };
        responses: {
            /** @description 已受理的 Run */
            202: {
                headers: {
                    "Idempotency-Replayed"?: string;
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-schedule-get": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                planId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ScheduleView"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "plans-schedule-put": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                planId: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ScheduleBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ScheduleView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-list": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProfileListBody"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-create": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProfileCreateBody"];
            };
        };
        responses: {
            /** @description Created */
            201: {
                headers: {
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProfileView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-get": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                profileId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProfileView"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-put": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                profileId: string;
            };
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProfileUpdateBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProfileView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-delete": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                profileId: string;
            };
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["DeleteProfileBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["DeleteProfileResult"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-activate": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                profileId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProfileView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-execute": {
        parameters: {
            query?: never;
            header?: {
                "Idempotency-Key"?: string;
            };
            path: {
                profileId: string;
            };
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["PlanExecuteBody"];
            };
        };
        responses: {
            /** @description 已受理的 Run */
            202: {
                headers: {
                    "Idempotency-Replayed"?: string;
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-import": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["ProfileImportBody"];
            };
        };
        responses: {
            /** @description Created */
            201: {
                headers: {
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProfileView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Service Unavailable */
            503: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "profiles-import-candidates": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["ProfileImportCandidateList"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "runs-list": {
        parameters: {
            query?: {
                cursor?: string;
                limit?: number;
                state?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunListPage"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "runs-create": {
        parameters: {
            query?: never;
            header?: {
                "Idempotency-Key"?: string;
            };
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["CreateRunBody"];
            };
        };
        responses: {
            /** @description dryRun 预览 */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["PlanPreview"];
                };
            };
            /** @description 已受理的 Run */
            202: {
                headers: {
                    "Idempotency-Replayed"?: string;
                    Location?: string;
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunView"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "runs-get": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                runId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunView"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "runs-continue": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                runId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunView"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "runs-events-list": {
        parameters: {
            query?: {
                cursor?: string;
                limit?: number;
            };
            header?: never;
            path: {
                runId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunEventPage"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "runs-skip": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                runId: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["RunView"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "runs-stop": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                runId: string;
            };
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["StopRunBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["StopRunResponse"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "task-types-list": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TaskTypesBody"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "task-types-get": {
        parameters: {
            query?: never;
            header?: never;
            path: {
                type: string;
            };
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["Info"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "training-apply": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TrainingApplyBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TrainingApplyResult"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "training-operators-list": {
        parameters: {
            query?: {
                needsElite2?: boolean;
                owned?: string;
                profession?: string;
                profileId?: string;
                rarity?: number;
                status?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TrainingOperatorList"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "training-plan-create": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TrainingPlanBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TrainingPlan"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "training-queue-get": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TrainingQueueSnapshot"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "training-queue-put": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody: {
            content: {
                "application/json": components["schemas"]["TrainingQueuePutBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TrainingQueueSnapshot"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Conflict */
            409: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "training-sync": {
        parameters: {
            query?: {
                profileId?: string;
            };
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: {
            content: {
                "application/json": components["schemas"]["TrainingSyncBody"];
            };
        };
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["TrainingSyncResult"];
                };
            };
            /** @description Bad Request */
            400: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Not Found */
            404: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Unprocessable Entity */
            422: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
            /** @description Internal Server Error */
            500: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
    "version-get": {
        parameters: {
            query?: never;
            header?: never;
            path?: never;
            cookie?: never;
        };
        requestBody?: never;
        responses: {
            /** @description OK */
            200: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/json": components["schemas"]["VersionBody"];
                };
            };
            /** @description Error */
            default: {
                headers: {
                    [name: string]: unknown;
                };
                content: {
                    "application/problem+json": components["schemas"]["Problem"];
                };
            };
        };
    };
}
