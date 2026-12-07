export type ExecutionPlanFailurePolicy = 'stop' | 'continue'

export interface ExecutionProfile {
  readonly id: string
  readonly name: string
  readonly taskFlow: readonly unknown[]
}

export interface ExecutionPlanSchedule {
  readonly enabled: boolean
  readonly times: readonly string[]
}

export interface ExecutionPlan {
  readonly id: string
  readonly name: string
  readonly profileIds: readonly string[]
  readonly failurePolicy: ExecutionPlanFailurePolicy
  readonly switchGameBetweenProfiles: boolean
  readonly schedule: ExecutionPlanSchedule
  readonly timezoneProfileId: string | null
}

export interface ExecutionProfilesDocument {
  readonly version: 2
  readonly revision: number
  readonly activeProfileId: string
  readonly profiles: readonly ExecutionProfile[]
  readonly plans: readonly ExecutionPlan[]
}
