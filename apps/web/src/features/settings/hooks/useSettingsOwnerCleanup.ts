import { useResourceInvalidation, type ResourceInvalidation } from '@/features/resource-invalidation'
import { releaseSettingsConnectionOwner } from '../model/connectionConfig'
import { releaseSettingsInstanceOptionsOwner } from '../model/instanceOptions'
import { releaseSettingsDeviceConnectionOwner } from '../model/deviceConnection'

const SETTINGS_OWNER_SCOPES = ['profile'] as const

/**
 * 配置删除后释放按配置缓存的设置草稿 owner。这些 Map 只在读取时创建，
 * 没有删除入口就会随会话累积；切换配置不需要处理，Query key 与 owner
 * 选择已经跟随当前配置变化。
 */
export function useSettingsOwnerCleanup(): void {
  useResourceInvalidation(SETTINGS_OWNER_SCOPES, (invalidation: ResourceInvalidation) => {
    if (invalidation.cause !== 'profile-delete') return
    const detail = invalidation.detail
    if (typeof detail !== 'object' || detail === null) return
    const profileId = (detail as { profileId?: unknown }).profileId
    if (typeof profileId !== 'string' || !profileId) return
    releaseSettingsConnectionOwner(profileId)
    releaseSettingsInstanceOptionsOwner(profileId)
    releaseSettingsDeviceConnectionOwner(profileId)
  })
}
