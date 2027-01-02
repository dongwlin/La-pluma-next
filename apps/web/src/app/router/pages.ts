import type { ComponentType } from 'react'
import Dashboard from '@/pages/dashboard/Dashboard'
import AutomationTasks from '@/pages/automation/AutomationTasks'
import CombatTasks from '@/pages/combat/CombatTasks'
import RoguelikeTasks from '@/pages/roguelike/RoguelikeTasks'
import MiniGamePage from '@/pages/minigame/MiniGamePage'
import GachaPage from '@/pages/gacha/GachaPage'
import OperatorTraining from '@/pages/training/OperatorTraining'
import LogViewer from '@/pages/logs/LogViewer'
import DataStatistics from '@/pages/statistics/DataStatistics'
import ConfigManager from '@/pages/settings/ConfigManager'
import { appTabRoute, type AppTab } from '@/shared/navigation'

export interface AppRoute {
  id: AppTab
  path: string
  Component: ComponentType
}

export const appRoutes = [
  { id: 'dashboard', path: appTabRoute('dashboard'), Component: Dashboard },
  { id: 'automation', path: appTabRoute('automation'), Component: AutomationTasks },
  { id: 'combat', path: appTabRoute('combat'), Component: CombatTasks },
  { id: 'roguelike', path: appTabRoute('roguelike'), Component: RoguelikeTasks },
  { id: 'minigame', path: appTabRoute('minigame'), Component: MiniGamePage },
  { id: 'training', path: appTabRoute('training'), Component: OperatorTraining },
  { id: 'logs', path: appTabRoute('logs'), Component: LogViewer },
  { id: 'statistics', path: appTabRoute('statistics'), Component: DataStatistics },
  { id: 'gacha', path: appTabRoute('gacha'), Component: GachaPage },
  { id: 'config', path: appTabRoute('config'), Component: ConfigManager },
] satisfies AppRoute[]
