/**
 * 按执行配置隔离的作业进度 JSON 读改写存储
 *
 * copilot-progress.json 与 activity-copilot-progress.json 都是"单文件多键"的
 * 共享状态：不同键（作业集 / 活动代号）的并发更新必须互不覆盖，损坏文件必须
 * 可识别而不是静默清零。原子替换、同路径排队串行与完整读改写全部由 fileHelper
 * 承担，本模块只绑定 profile → 存储路径的解析并提供注入点。
 *
 * 读取值显式为 unknown：两种进度文件的键与值形状不同，由各领域服务在读取处
 * 收窄；本模块不冒充校验，也不替调用方决定损坏数据的降级方式。
 */

import { readJsonFile, updateJsonFile } from '../utils/fileHelper.ts';

export interface CopilotProgressStoreOptions {
  resolvePath(profileId: string): string;
}

export interface CopilotProgressStore {
  resolvePath(profileId: string): string;
  load(profileId: string): Promise<unknown>;
  update<T>(profileId: string, updateFn: (current: unknown) => T | Promise<T>): Promise<T>;
}

export function createCopilotProgressStore({ resolvePath }: CopilotProgressStoreOptions): CopilotProgressStore {
  if (typeof resolvePath !== 'function') {
    throw new TypeError('resolvePath 必须是函数');
  }
  const pathFor = (profileId: string): string => {
    const resolvedPath = resolvePath(profileId);
    if (typeof resolvedPath !== 'string' || !resolvedPath) {
      throw new TypeError('进度文件路径必须是非空字符串');
    }
    return resolvedPath;
  };

  return {
    resolvePath: pathFor,
    // 缺失文件按空进度处理；损坏文件抛出“读取 JSON 文件失败”的可识别错误，
    // 不再静默降级为空对象，避免后续写入把已有进度清零。
    load: (profileId: string) => readJsonFile(pathFor(profileId), {}),
    // 读改写整体在同一排队单元内执行：并发更新不同键互不丢失，
    // 写回为临时文件加原子替换，失败时保留原文件内容。
    update: (profileId: string, updateFn) => updateJsonFile(pathFor(profileId), updateFn, {})
  };
}
