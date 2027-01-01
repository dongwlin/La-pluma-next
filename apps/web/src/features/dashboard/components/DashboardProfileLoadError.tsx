import { ConfigLoadCard } from '@/shared/components'

interface DashboardProfileLoadErrorProps {
  readonly loadError: string | null
  readonly onRetry: () => void
}

export default function DashboardProfileLoadError({
  loadError,
  onRetry,
}: DashboardProfileLoadErrorProps) {
  return (
    <div data-dashboard-profile-error>
      <ConfigLoadCard
        failed
        title="执行配置读取失败"
        loadingMessage="正在读取执行配置…"
        failedMessage="执行配置读取失败"
        error={loadError}
        retryLabel="重试"
        onRetry={onRetry}
      />
    </div>
  )
}
