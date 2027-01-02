import { Card } from '@/shared/ui/card'
import { Checkbox } from '@/shared/ui/checkbox'
import { Field, FieldError, FieldLabel } from '@/shared/ui/field'
import { Input } from '@/shared/ui/input'
import { Label } from '@/shared/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/shared/ui/select'
import { Switch } from '@/shared/ui/switch'
import { FieldHint } from '@/shared/components'
import {
  RECLAMATION_INCREMENT_MODES,
  RECLAMATION_MODES,
  RECLAMATION_THEMES,
  SECRET_FRONT_ENDINGS,
  SECRET_FRONT_EVENTS,
  STRONGHOLD_MODES,
  STRONGHOLD_TARGETS,
  STRONGHOLD_THEMES,
  DEFAULT_RECLAMATION_MODE,
} from '../model/miniGameParams'
import { resolveEventShopItemNames } from '../model/miniGameCatalog'
import type {
  MiniGameEntry,
  MiniGameFieldError,
  MiniGameParamsState,
  ReclamationTheme,
  StrongholdMode,
  StrongholdTheme,
} from '../types'

interface MiniGameParamsPanelProps {
  entry: MiniGameEntry
  params: MiniGameParamsState
  clientType: string
  disabled: boolean
  fieldError: MiniGameFieldError | null
  onChange: (next: MiniGameParamsState) => void
}

function ParamError({ id, message }: { id: string; message?: string }) {
  if (!message) return null
  return <FieldError id={id} className="text-xs text-destructive-text">{message}</FieldError>
}

function ParamSelect({
  id,
  label,
  value,
  items,
  disabled,
  error,
  onValueChange,
}: {
  id: string
  label: string
  value: string
  items: readonly { value: string; label: string }[]
  disabled: boolean
  error?: string
  onValueChange: (value: string) => void
}) {
  const errorId = `${id}-error`
  return (
    <Field data-invalid={error ? true : undefined} data-disabled={disabled ? true : undefined}>
      <FieldLabel htmlFor={id} className="text-muted-foreground">{label}</FieldLabel>
      <Select
        items={[...items]}
        value={value}
        disabled={disabled}
        onValueChange={(next, details) => {
          if (disabled || details.reason === 'none' || next === null) return
          onValueChange(next)
        }}
      >
        <SelectTrigger
          id={id}
          aria-invalid={error ? true : undefined}
          aria-errormessage={error ? errorId : undefined}
          className="w-full"
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {items.map(item => (
            <SelectItem key={item.value} value={item.value}>{item.label}</SelectItem>
          ))}
        </SelectContent>
      </Select>
      <ParamError id={errorId} message={error} />
    </Field>
  )
}

function ParamInput({
  id,
  label,
  value,
  disabled,
  error,
  hint,
  min,
  max,
  placeholder,
  onChange,
}: {
  id: string
  label: string
  value: string
  disabled: boolean
  error?: string
  hint?: string
  min?: number
  max?: number
  placeholder?: string
  onChange: (value: string) => void
}) {
  const errorId = `${id}-error`
  const hintId = `${id}-hint`
  return (
    <Field data-invalid={error ? true : undefined} data-disabled={disabled ? true : undefined}>
      <div className="flex items-center gap-1">
        <FieldLabel htmlFor={id} className="text-muted-foreground">{label}</FieldLabel>
        {hint && <FieldHint id={hintId} label={label} hint={hint} />}
      </div>
      <Input
        id={id}
        type="number"
        inputMode="numeric"
        autoComplete="off"
        min={min}
        max={max}
        step={1}
        placeholder={placeholder}
        value={value}
        disabled={disabled}
        aria-invalid={error ? true : undefined}
        aria-errormessage={error ? errorId : undefined}
        aria-describedby={hint ? hintId : undefined}
        onChange={event => onChange(event.target.value)}
      />
      <ParamError id={errorId} message={error} />
    </Field>
  )
}

function ParamCheckbox({
  id,
  label,
  checked,
  disabled,
  onChange,
}: {
  id: string
  label: string
  checked: boolean
  disabled: boolean
  onChange: (checked: boolean) => void
}) {
  return (
    <div className="flex min-h-11 min-w-0 items-center gap-2.5">
      <Checkbox
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={(next) => {
          if (disabled) return
          onChange(next === true)
        }}
      />
      <Label htmlFor={id} className="min-w-0 text-sm font-normal text-foreground">{label}</Label>
    </div>
  )
}

export default function MiniGameParamsPanel({
  entry,
  params,
  clientType,
  disabled,
  fieldError,
  onChange,
}: MiniGameParamsPanelProps) {
  if (entry.paramKind === 'none') return null

  const errorFor = (key: string) => fieldError?.key === key ? fieldError.message : undefined
  function update<K extends keyof MiniGameParamsState>(
    section: K,
    patch: Partial<MiniGameParamsState[K]>,
  ) {
    onChange({
      ...params,
      [section]: { ...params[section], ...patch },
    })
  }

  const secretFront = params.secretFront
  const stronghold = params.stronghold
  const reclamation = params.reclamation
  const eventShop = params.eventShop
  const yellowTicket = params.yellowTicket
  const autoRaisePotential = params.autoRaisePotential
  const eventShopNames = resolveEventShopItemNames(clientType)

  const handleReclamationThemeChange = (theme: ReclamationTheme) => {
    const modes = RECLAMATION_MODES[theme]
    const mode = modes.some(item => item.value === reclamation.mode)
      ? reclamation.mode
      : theme === 'Tales'
        ? DEFAULT_RECLAMATION_MODE
        : modes[0]?.value ?? ''
    update('reclamation', {
      theme,
      mode,
      ...(theme === 'RelaunchAnchor' ? { clearStore: false } : {}),
    })
  }

  return (
    <Card className="minigame-panel gap-0 p-0!">
      <div className="minigame-panel-heading">
        <h2>执行参数</h2>
      </div>
      <div className="minigame-panel-body">
        {entry.paramKind === 'secretFront' && (
          <div className="minigame-field-grid">
            <ParamSelect
              id="minigame-param-ending"
              label="结局"
              value={secretFront.ending}
              items={SECRET_FRONT_ENDINGS.map(value => ({ value, label: value }))}
              disabled={disabled}
              error={errorFor('ending')}
              onValueChange={value => update('secretFront', { ending: value as typeof secretFront.ending })}
            />
            <ParamSelect
              id="minigame-param-event"
              label="优先系列事件"
              value={secretFront.event}
              items={SECRET_FRONT_EVENTS}
              disabled={disabled}
              error={errorFor('event')}
              onValueChange={value => update('secretFront', { event: value })}
            />
          </div>
        )}

        {entry.paramKind === 'stronghold' && (
          <div className="minigame-field-grid">
            {stronghold.mode === 'badge' && (
              <ParamSelect
                id="minigame-param-theme"
                label="卫戍协议主题"
                value={stronghold.theme}
                items={STRONGHOLD_THEMES}
                disabled={disabled}
                error={errorFor('theme')}
                onValueChange={value => update('stronghold', { theme: value as StrongholdTheme })}
              />
            )}
            {stronghold.theme !== 'Alliance' && (
              <ParamSelect
                id="minigame-param-mode"
                label="模式"
                value={stronghold.mode}
                items={STRONGHOLD_MODES}
                disabled={disabled}
                error={errorFor('mode')}
                onValueChange={value => update('stronghold', { mode: value as StrongholdMode })}
              />
            )}
            {stronghold.mode === 'badge' && stronghold.theme === 'Regulation' && (
              <>
                <ParamSelect
                  id="minigame-param-target"
                  label="角标目标"
                  value={String(stronghold.target)}
                  items={STRONGHOLD_TARGETS}
                  disabled={disabled}
                  error={errorFor('target')}
                  onValueChange={value => update('stronghold', { target: Number(value) === 6 ? 6 : 3 })}
                />
                <ParamInput
                  id="minigame-param-runs"
                  label="通关局数"
                  value={stronghold.runs}
                  min={1}
                  max={999}
                  disabled={disabled}
                  error={errorFor('runs')}
                  onChange={value => update('stronghold', { runs: value })}
                />
              </>
            )}
          </div>
        )}

        {entry.paramKind === 'reclamation' && (
          <div className="minigame-field-grid">
            <ParamSelect
              id="minigame-param-reclamationTheme"
              label="生息演算主题"
              value={reclamation.theme}
              items={RECLAMATION_THEMES}
              disabled={disabled}
              error={errorFor('reclamationTheme')}
              onValueChange={value => handleReclamationThemeChange(value as ReclamationTheme)}
            />
            <ParamSelect
              id="minigame-param-reclamationMode"
              label="模式"
              value={reclamation.mode}
              items={RECLAMATION_MODES[reclamation.theme]}
              disabled={disabled}
              error={errorFor('reclamationMode')}
              onValueChange={value => update('reclamation', { mode: value })}
            />
            {reclamation.theme === 'Tales' && reclamation.mode === '1' && (
              <>
                <div className="minigame-field-span-full">
                  <Field data-invalid={errorFor('toolsToCraft') ? true : undefined} data-disabled={disabled ? true : undefined}>
                    <FieldLabel htmlFor="minigame-param-toolsToCraft" className="text-muted-foreground">
                      制作工具名称
                    </FieldLabel>
                    <Input
                      id="minigame-param-toolsToCraft"
                      type="text"
                      autoComplete="off"
                      placeholder="荧光棒"
                      value={reclamation.toolsToCraft}
                      disabled={disabled}
                      aria-invalid={errorFor('toolsToCraft') ? true : undefined}
                      aria-errormessage={errorFor('toolsToCraft') ? 'minigame-param-toolsToCraft-error' : undefined}
                      onChange={event => update('reclamation', { toolsToCraft: event.target.value })}
                    />
                    <ParamError id="minigame-param-toolsToCraft-error" message={errorFor('toolsToCraft')} />
                  </Field>
                </div>
                <ParamSelect
                  id="minigame-param-incrementMode"
                  label="增加方式"
                  value={reclamation.incrementMode}
                  items={RECLAMATION_INCREMENT_MODES}
                  disabled={disabled}
                  error={errorFor('incrementMode')}
                  onValueChange={value => update('reclamation', { incrementMode: value === '1' ? '1' : '0' })}
                />
                <ParamInput
                  id="minigame-param-numBatches"
                  label="单次最大组装轮数"
                  value={reclamation.numBatches}
                  min={1}
                  disabled={disabled}
                  error={errorFor('numBatches')}
                  onChange={value => update('reclamation', { numBatches: value })}
                />
              </>
            )}
            {reclamation.theme === 'Tales' && reclamation.mode === '0' && (
              <div className="flex min-h-11 items-center gap-2.5 minigame-field-span-full">
                <Switch
                  id="minigame-param-clearStore"
                  checked={reclamation.clearStore}
                  disabled={disabled}
                  aria-label="任务完成后购买商店"
                  onCheckedChange={checked => update('reclamation', { clearStore: checked })}
                />
                <Label htmlFor="minigame-param-clearStore" className="text-sm font-normal text-foreground">
                  任务完成后购买商店
                </Label>
              </div>
            )}
          </div>
        )}

        {entry.paramKind === 'eventShop' && (
          <div className="minigame-param-stack">
            <p className="minigame-param-note">勾选的商品将加入黑名单，不参与购买。</p>
            <div className="minigame-checkbox-list" role="group" aria-label="常用商品黑名单">
              <ParamCheckbox
                id="minigame-param-event-instrument"
                label={eventShopNames.dataSupplementInstrument}
                checked={eventShop.dataSupplementInstrument}
                disabled={disabled}
                onChange={checked => update('eventShop', { dataSupplementInstrument: checked })}
              />
              <ParamCheckbox
                id="minigame-param-event-stick"
                label={eventShopNames.dataSupplementStick}
                checked={eventShop.dataSupplementStick}
                disabled={disabled}
                onChange={checked => update('eventShop', { dataSupplementStick: checked })}
              />
              <ParamCheckbox
                id="minigame-param-event-lmd"
                label={eventShopNames.lmd}
                checked={eventShop.lmd}
                disabled={disabled}
                onChange={checked => update('eventShop', { lmd: checked })}
              />
              <ParamCheckbox
                id="minigame-param-event-furniture"
                label={eventShopNames.furniturePart}
                checked={eventShop.furniturePart}
                disabled={disabled}
                onChange={checked => update('eventShop', { furniturePart: checked })}
              />
              <ParamCheckbox
                id="minigame-param-event-other"
                label="其他自定义商品"
                checked={eventShop.other}
                disabled={disabled}
                onChange={checked => update('eventShop', { other: checked })}
              />
            </div>
            {eventShop.other && (
              <Field data-disabled={disabled ? true : undefined}>
                <FieldLabel htmlFor="minigame-param-event-keywords" className="text-muted-foreground">
                  自定义商品关键词
                </FieldLabel>
                <Input
                  id="minigame-param-event-keywords"
                  type="text"
                  autoComplete="off"
                  placeholder="多个关键词用分号分隔"
                  value={eventShop.otherKeywords}
                  disabled={disabled}
                  onChange={event => update('eventShop', { otherKeywords: event.target.value })}
                />
              </Field>
            )}
          </div>
        )}

        {entry.paramKind === 'yellowTicket' && (
          <Field
            id="minigame-param-yellowTicketTargets"
            tabIndex={-1}
            data-invalid={errorFor('yellowTicketTargets') ? true : undefined}
            data-disabled={disabled ? true : undefined}
          >
            <FieldLabel className="text-muted-foreground">兑换目标</FieldLabel>
            <div className="minigame-checkbox-list" role="group" aria-label="黄票商店兑换目标">
              <ParamCheckbox
                id="minigame-param-yellow-permit"
                label="寻访凭证"
                checked={yellowTicket.headhuntingPermit}
                disabled={disabled}
                onChange={checked => update('yellowTicket', { headhuntingPermit: checked })}
              />
              <ParamCheckbox
                id="minigame-param-yellow-module"
                label="模组数据块"
                checked={yellowTicket.moduleDataBlock}
                disabled={disabled}
                onChange={checked => update('yellowTicket', { moduleDataBlock: checked })}
              />
            </div>
            <ParamError id="minigame-param-yellowTicketTargets-error" message={errorFor('yellowTicketTargets')} />
          </Field>
        )}

        {entry.paramKind === 'autoRaisePotential' && (
          <Field orientation="horizontal" className="minigame-switch-row" data-disabled={disabled ? true : undefined}>
            <FieldLabel htmlFor="minigame-param-useNormalToken" className="text-sm font-normal text-foreground">
              中坚信物不足时使用普通信物
            </FieldLabel>
            <Switch
              id="minigame-param-useNormalToken"
              checked={autoRaisePotential.useNormalToken}
              disabled={disabled}
              aria-label="中坚信物不足时使用普通信物"
              onCheckedChange={checked => update('autoRaisePotential', { useNormalToken: checked })}
            />
          </Field>
        )}
      </div>
    </Card>
  )
}
