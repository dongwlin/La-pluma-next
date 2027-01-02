export interface GachaSubmission {
  readonly type: 'Gacha'
  readonly name: string
  readonly params: { once: boolean }
}

