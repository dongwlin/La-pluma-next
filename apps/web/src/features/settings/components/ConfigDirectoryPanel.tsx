import { FolderOpen } from 'lucide-react'
import { Card, CardContent } from '@/shared/ui/card'

export default function ConfigDirectoryPanel() {
  return (
    <Card>
      <CardContent className="flex flex-wrap items-center justify-between gap-3.5">
        <div className="flex min-w-0 flex-1 items-start gap-2">
          <FolderOpen size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-muted-foreground" />
          <p className="min-w-0 wrap-break-word font-mono text-xs leading-5 text-muted-foreground wrap-anywhere">
            MAA 配置目录由服务端环境变量 MAA_CONFIG_DIR 管理（容器默认 /app/config/maa），Web 不再直接打开宿主机目录。
          </p>
        </div>
      </CardContent>
    </Card>
  )
}
