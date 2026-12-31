import { useState } from 'react'
import { clearAccessToken } from '@/features/auth'
import { Button } from '@/shared/ui/button'
import { Card, CardContent } from '@/shared/ui/card'
import AccessTokenDialog from './AccessTokenDialog'

export default function AccessTokenCard() {
  const [replaceOpen, setReplaceOpen] = useState(false)

  return (
    <>
      <Card>
        <CardContent>
          <div className="flex min-h-11 flex-wrap items-center justify-between gap-3.5">
            <h3 className="text-sm font-medium whitespace-nowrap text-foreground">登录会话</h3>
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
                onClick={clearAccessToken}
              >
                退出登录
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>
      <AccessTokenDialog open={replaceOpen} onOpenChange={setReplaceOpen} />
    </>
  )
}
