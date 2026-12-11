import { useState } from 'react'
import { Check, LoaderCircle, X } from 'lucide-react'
import { notify } from '@/shared/notifications'
import { cn } from '@/shared/lib/utils'
import type { AppTab } from '@/shared/navigation'
import { SheetClose, SheetHeader, SheetTitle } from '@/shared/ui/sheet'
import {
  useExecutionProfileActions,
  useExecutionProfileDialogs,
  useExecutionProfiles,
} from '@/features/execution-profiles'
import type { AppTabDefinition } from '../router/tabs'

const PROFILE_NOTICE_ID = 'execution-profile'

type MoreSheetView = 'workspaces' | 'config'

const VIEWS: ReadonlyArray<{ value: MoreSheetView; label: string }> = [
  { value: 'workspaces', label: '工作区' },
  { value: 'config', label: '配置' },
]

interface MoreSheetContentProps {
  activeTab: AppTab
  overflowTabs: readonly AppTabDefinition[]
  onNavigate: (tab: AppTab) => void
}

/**
 * 移动端「更多」抽屉：工作区导航与执行配置切换共用一处。
 * 桌面顶栏保留配置下拉，此组件只随底部导航在小屏渲染。
 */
export default function MoreSheetContent({
  activeTab,
  overflowTabs,
  onNavigate,
}: MoreSheetContentProps) {
  const [view, setView] = useState<MoreSheetView>('workspaces')
  const { profiles, activeProfile, loadState, loadError, reload } = useExecutionProfiles()
  const { switchingProfileId, switchProfile } = useExecutionProfileActions()
  const { dialogs, openCreate, openRename, openDelete } = useExecutionProfileDialogs({
    profiles,
    activeProfile,
  })
  const switching = switchingProfileId !== null
  const manageable = loadState === 'ready'

  return (
    <div className="la-pluma-more-drawer">
      <SheetHeader className="la-pluma-more-sheet-header flex-row items-start justify-between gap-3.5 p-0 pt-0.5">
        <SheetTitle>更多</SheetTitle>
        <SheetClose aria-label="关闭更多" className="la-pluma-more-sheet-close">
          <X aria-hidden="true" />
        </SheetClose>
      </SheetHeader>

      <div className="la-pluma-more-tabs" role="tablist" aria-label="更多">
        {VIEWS.map(item => (
          <button
            key={item.value}
            type="button"
            role="tab"
            aria-selected={view === item.value}
            aria-controls={`la-pluma-more-pane-${item.value}`}
            id={`la-pluma-more-tab-${item.value}`}
            className={cn('la-pluma-more-tab', view === item.value && 'is-active')}
            onClick={() => setView(item.value)}
          >
            {item.label}
          </button>
        ))}
      </div>

      <div
        id="la-pluma-more-pane-workspaces"
        role="tabpanel"
        aria-labelledby="la-pluma-more-tab-workspaces"
        hidden={view !== 'workspaces'}
        className="la-pluma-more-pane"
      >
        <nav aria-label="更多功能" className="la-pluma-more-sheet-nav">
          {overflowTabs.map(tab => {
            const Icon = tab.icon
            return (
              <button
                key={tab.id}
                type="button"
                data-app-tab={tab.id}
                aria-current={activeTab === tab.id ? 'page' : undefined}
                onClick={() => onNavigate(tab.id)}
                className={cn('la-pluma-tabbar-link', activeTab === tab.id && 'is-active')}
              >
                <Icon aria-hidden="true" />
                <span className="la-pluma-tabbar-label">{tab.name}</span>
              </button>
            )
          })}
        </nav>
      </div>

      <div
        id="la-pluma-more-pane-config"
        role="tabpanel"
        aria-labelledby="la-pluma-more-tab-config"
        hidden={view !== 'config'}
        className="la-pluma-more-pane"
      >
        {loadState === 'failed' ? (
          <div className="la-pluma-more-profile-error">
            <span>{loadError ?? '执行配置读取失败'}</span>
            <button type="button" onClick={reload}>重试</button>
          </div>
        ) : (
          <>
            <div className="la-pluma-more-profile-list" role="radiogroup" aria-label="执行配置">
              {profiles.map(profile => {
                const isActive = profile.id === activeProfile?.id
                return (
                  <button
                    key={profile.id}
                    type="button"
                    role="radio"
                    aria-checked={isActive}
                    disabled={switching || !manageable}
                    onClick={() => {
                      if (isActive) return
                      void switchProfile(profile.id).then(result => {
                        if (!result.ok) {
                          notify(result.message, 'error', { id: PROFILE_NOTICE_ID })
                        }
                      })
                    }}
                    className={cn('la-pluma-more-profile-row', isActive && 'is-current')}
                  >
                    <span className="la-pluma-more-profile-name">{profile.name}</span>
                    {isActive
                      ? <Check size={16} aria-hidden="true" />
                      : switchingProfileId === profile.id
                        ? <LoaderCircle className="animate-spin" size={16} aria-hidden="true" />
                        : null}
                  </button>
                )
              })}
              {loadState === 'loading' && (
                <span className="la-pluma-more-profile-note">加载配置…</span>
              )}
              {manageable && profiles.length === 0 && (
                <span className="la-pluma-more-profile-note">未创建配置</span>
              )}
            </div>

            <div className="la-pluma-more-rule" />

            <div className="la-pluma-more-manage">
              <button
                type="button"
                className="la-pluma-more-manage-item"
                disabled={!manageable}
                onClick={openCreate}
              >
                新建配置
              </button>
              <button
                type="button"
                className="la-pluma-more-manage-item"
                disabled={!manageable || !activeProfile}
                onClick={openRename}
              >
                修改名称
              </button>
              <button
                type="button"
                className="la-pluma-more-manage-item is-danger"
                disabled={!manageable || !activeProfile || profiles.length <= 1}
                onClick={openDelete}
              >
                删除配置
              </button>
            </div>
          </>
        )}
      </div>

      {dialogs}
    </div>
  )
}
