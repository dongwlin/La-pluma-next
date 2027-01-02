import { PageShell } from '@/shared/components'
import { GachaWorkspace } from '@/features/gacha'

export default function GachaPage() {
  return (
    <PageShell pageKind="gacha" layout="workspace" surface="borderless">
      <GachaWorkspace />
    </PageShell>
  )
}
