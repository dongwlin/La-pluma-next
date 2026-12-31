import { useState } from 'react'
import { clearAccessToken } from '@/features/auth'
import { Button } from '@/shared/ui/button'
import { Card, CardContent } from '@/shared/ui/card'
import { Field, FieldLabel } from '@/shared/ui/field'
import AccessTokenDialog from './AccessTokenDialog'

export default function AccessTokenCard() {
  const [replaceOpen, setReplaceOpen] = useState(false)

  return (
    <>
      <Card>
        <CardContent className="app-stack-card">
          <Field orientation="horizontal" className="min-h-11 gap-3.5">
            <FieldLabel className="text-sm font-medium whitespace-nowrap text-foreground">访问令牌</FieldLabel>
            <Button
              type="button"
              variant="secondary"
              size="sm"
              className="shrink-0"
              aria-label="更换访问令牌"
              onClick={() => setReplaceOpen(true)}
            >
              更换
            </Button>
          </Field>
          <Field orientation="horizontal" className="min-h-11 gap-3.5">
            <FieldLabel className="text-sm font-medium whitespace-nowrap text-foreground">会话</FieldLabel>
            <Button
              type="button"
              variant="destructive"
              size="sm"
              className="shrink-0"
              aria-label="退出登录"
              onClick={clearAccessToken}
            >
              退出
            </Button>
          </Field>
        </CardContent>
      </Card>
      <AccessTokenDialog open={replaceOpen} onOpenChange={setReplaceOpen} />
    </>
  )
}
