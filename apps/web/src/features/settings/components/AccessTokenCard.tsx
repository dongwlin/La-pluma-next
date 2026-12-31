import { useState } from 'react'
import { clearAccessToken } from '@/features/auth'
import { Badge } from '@/shared/ui/badge'
import { Button } from '@/shared/ui/button'
import { Card, CardContent } from '@/shared/ui/card'
import AccessTokenDialog from './AccessTokenDialog'

export default function AccessTokenCard() {
  const [replaceOpen, setReplaceOpen] = useState(false)

  return (
    <>
      <Card>
        <CardContent className="app-stack-card">
          <div className="flex min-h-11 items-center justify-between gap-3.5">
            <span className="text-sm font-medium text-foreground">鉴权状态</span>
            <Badge variant="secondary">已启用</Badge>
          </div>
          <div className="flex min-h-11 flex-wrap items-center justify-between gap-3.5">
            <span className="text-sm font-medium whitespace-nowrap text-foreground">访问令牌</span>
            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                variant="secondary"
                size="sm"
                className="shrink-0"
                onClick={() => setReplaceOpen(true)}
              >
                更换访问令牌
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="shrink-0"
                onClick={() => { clearAccessToken() }}
              >
                清除访问令牌
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>
      <AccessTokenDialog open={replaceOpen} onOpenChange={setReplaceOpen} />
    </>
  )
}
