import { useEffect, useState } from 'react'
import { Ellipsis } from 'lucide-react'
import { BREAKPOINTS } from '@/shared/lib/breakpoints'
import {
  Sheet,
  SheetContent,
  SheetTrigger,
} from '@/shared/ui/sheet'
import { cn } from '@/shared/lib/utils'
import type { AppTab } from '@/shared/navigation'
import { appTabs, type AppTabDefinition } from '../router/tabs'
import MoreSheetContent from './MoreSheetContent'

const mobileTabs = appTabs.filter(tab => ['dashboard', 'automation', 'combat', 'config'].includes(tab.id))
const overflowTabs = appTabs.filter(tab => !mobileTabs.some(primary => primary.id === tab.id))

interface AppTabbarProps {
  activeTab: AppTab
  onNavigate: (tab: AppTab) => void
}

function TabbarLink({
  tab,
  active,
  onNavigate,
}: {
  tab: AppTabDefinition
  active: boolean
  onNavigate: (tab: AppTab) => void
}) {
  const Icon = tab.icon
  return (
    <button
      type="button"
      data-app-tab={tab.id}
      aria-current={active ? 'page' : undefined}
      onClick={() => onNavigate(tab.id)}
      className={cn('la-pluma-tabbar-link', active && 'is-active')}
    >
      <Icon aria-hidden="true" />
      <span className="la-pluma-tabbar-label">{tab.name}</span>
    </button>
  )
}

export default function AppTabbar({ activeTab, onNavigate }: AppTabbarProps) {
  const [moreOpen, setMoreOpen] = useState(false)
  const isOverflowActive = overflowTabs.some(tab => tab.id === activeTab)

  const navigateFromSheet = (tab: AppTab) => {
    setMoreOpen(false)
    onNavigate(tab)
  }

  useEffect(() => {
    const desktopQuery = window.matchMedia(`(width >= ${BREAKPOINTS.lg}px)`)
    const closeOnDesktop = (event?: MediaQueryListEvent) => {
      if (event?.matches ?? desktopQuery.matches) setMoreOpen(false)
    }

    if (typeof desktopQuery.addEventListener === 'function') {
      desktopQuery.addEventListener('change', closeOnDesktop)
    } else {
      desktopQuery.addListener(closeOnDesktop)
    }
    closeOnDesktop()

    return () => {
      if (typeof desktopQuery.removeEventListener === 'function') {
        desktopQuery.removeEventListener('change', closeOnDesktop)
      } else {
        desktopQuery.removeListener(closeOnDesktop)
      }
    }
  }, [])

  return (
    <footer data-region="tabbar" className="la-pluma-tabbar">
      <div className="la-pluma-tabbar-inner">
        <nav
          id="app-tabbar-navigation"
          className="la-pluma-tabbar-pill"
          aria-label="主要功能"
          tabIndex={-1}
        >
          {mobileTabs.map(tab => (
            <TabbarLink key={tab.id} tab={tab} active={activeTab === tab.id} onNavigate={onNavigate} />
          ))}
        </nav>
        <Sheet open={moreOpen} onOpenChange={setMoreOpen}>
          <SheetTrigger
            aria-label="更多页面"
            className={cn('la-pluma-tabbar-more', (isOverflowActive || moreOpen) && 'is-active')}
          >
            <Ellipsis aria-hidden="true" />
          </SheetTrigger>
          <SheetContent side="bottom" showCloseButton={false} className="la-pluma-more-sheet">
            <MoreSheetContent
              activeTab={activeTab}
              overflowTabs={overflowTabs}
              onNavigate={navigateFromSheet}
            />
          </SheetContent>
        </Sheet>
      </div>
    </footer>
  )
}
