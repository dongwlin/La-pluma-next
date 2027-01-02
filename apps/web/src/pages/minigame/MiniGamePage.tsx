import { PageShell } from '@/shared/components'
import { MiniGameWorkspace } from '@/features/minigame'

export default function MiniGamePage() {
  return (
    <PageShell pageKind="minigame" layout="workspace" surface="borderless">
      <MiniGameWorkspace />
    </PageShell>
  )
}
