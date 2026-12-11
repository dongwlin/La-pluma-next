# 肉鸽

本域维护肉鸽/生息演算的模式、配置字段、命令构造、CLI 与动态任务选择以及执行进度投影。

## 页面、配置与命令

| 内容 | 所有者 | 约束 |
| --- | --- | --- |
| 页面壳与工作区 | `pages/roguelike/RoguelikeTasks.tsx`、`RoguelikeWorkspace` | 工作区是模式、配置订阅、执行订阅与读取门控的唯一容器 |
| 模式分段与主题面板 | `RoguelikeModePanel`、`RoguelikeThemePanel` | 组合共享 `SegmentedTabNav`；主题输入是自由文本，编辑经回调交给工作区 |
| 设置与底部操作 | `RoguelikeSettingsPanel` | 只渲染当前生效字段、执行投影与 `editable`/`fieldError`；不创建执行状态机 |
| 核心干员 | `RoguelikeCoreOperatorField` | 复用 `OperatorSelectModal`；字段值仍是单个中文干员名，目录只用于回显头像 |
| 字段表与候选项 | `roguelikeOptionCatalog.ts`、`roguelikeOptionTables.ts`、`roguelikeOptions.ts` | 纯数据与查询，不含 React 或执行状态 |
| 任务目录、默认值、命令拼接、模式归一化与校验 | `roguelikeTasks.ts`、`roguelikeValidation.ts`、`roguelikeExecution.ts` | 纯模型，不访问 React、Query、配置通道或网络 |
| 执行进度与终态投影 | `RoguelikeProgressPanel`、`runProgress.ts`、`runSummary.ts` | 只消费 `trackedRun`/`lastRun`/模式；不新建观察者 |
| 执行提交、观察、停止与终态提示 | `useRoguelikeExecution` + `task-execution` 控制器 | 页面只订阅一份快照并发送意图 |

状态边界：

- `activeMode` 是跨面板局部状态，决定展示哪一份 `taskInputs`/`advancedParams`；不进入配置 wire，Activity 隐藏保留，真正卸载回到 `roguelike`。
- 配置草稿只由工作区一次 `useUserConfig(roguelikeConfigAdapter)` 读取；主题与高级字段编辑合并后交给同一通道，面板不直接读写配置。
- 配置门控：`loadState==='ready'` 且非 `isRunning || isSubmitting` 时可编辑。未就绪时外壳、进度面板与底部操作区仍渲染；模式 tab 与主题输入禁用，设置面板显示读取中 `Loading`（`role="status"`）或失败 `InlineAlert`（`role="alert"` + `loadError` + 重新加载），高级字段与核心干员不渲染，执行按钮禁用。已有活动 run 时停止入口不因门控丢失。
- 配置同步失败只通过固定 id `roguelike-config-save` 的 error toast 展示，附“重新同步” action；`syncState==='saving'` 时忽略重复触发；错误清空时关闭同 id toast；只有手动 `retry()` 返回 true 才提示“肉鸽配置已同步”。
- 运行或提交在途时模式 tab、主题、高级字段、开关与核心干员全部禁用，开始按钮禁用并以 `aria-busy` 显示“正在启动”；停止按钮始终可达。提交与停止不推送常驻进度 toast，固定 id `execution` 只用于停止受理/退化提示、错误与终态。
- 停止分两种意图：运行中“终止”发 `mode:'now'`，“等待战斗结束”发 `mode:'after-combat'`；空闲仍是单个“开始”。`after-combat` 受理后 run 仍 `running`，等待态由 `progress.stopIntent` 或刚收到的 `pendingStop` 派生，右侧禁用并提示最多 10 分钟，左侧可点用于取消等待并立即停止；响应没有 `pendingStop` 表示退化为立即停止，提示“未在战斗中，已立即终止”。停止请求成功但 15s 内看不到 `stopping`/终态时解锁按钮允许重试；等待态不算停止确认，不触发该超时。
- 字段校验返回首个无效字段的 `{key,message}`；控件设置 `aria-invalid` 与指向 `<字段 id>-error` 的 `aria-errormessage`，控件外显示同一错误文本并聚焦该字段（主题聚焦 `roguelike-<taskId>-theme`，其余 `roguelike-<taskId>-<key>`）；编辑该字段立即清除错误。全局 toast 不重复字段错误。
- 主题归一化：输入过程中的 `S`、`Sark` 等未知中间态不触发归一化；只有确认主题属于当前任务目录时才按新主题重置不支持的模式。执行前再做一次归一化，避免旧草稿把越界模式带进命令。
- 焦点：点击开始后记录意图，run 进入活动态时聚焦“终止”；点击停止后 run 离开活动态时焦点回“开始”；等待战斗结束期间 run 仍活动，焦点不回到“开始”。

## 纯命令模型

字段与候选项归 `roguelikeOptions.ts`，命令规则归 `roguelikeTasks.ts`。

| 导出 | 作用 |
| --- | --- |
| `ROGUELIKE_TASKS` | 集成战略/生息演算的任务名、命令、图标与占位 |
| `ROGUELIKE_THEME_PRESETS` | 主题快捷项；只影响界面，不进 wire |
| `DEFAULT_RECLAMATION_MODE` | 生息演算默认模式 `'1'`，与 CLI `-m` 缺省一致 |
| `getRoguelikeAdvancedOptions(taskId)` | 字段表：`param`/`coreParam`、`defaultValue`、`hint`、`themes`、`modes`、`requires`、`listChoices`、`span`；未知任务返回空表 |
| `getRoguelikeOptionChoices(option, theme, taskId)` | 模式/难度/分队/职业组按主题与任务返回候选，其余用静态 `options` |
| `resolveRoguelikeAdvancedValue` | 显式值 → 默认值 → 当前主题首项；默认值不属于当前主题时也回落首项 |
| `isRoguelikeOptionVisible` | 字段在当前主题、模式与依赖下是否生效；隐藏字段不下发也不显示 |
| `isRoguelikeOptionValueValid` | 下拉值是否属于当前主题候选表；非下拉恒有效 |
| `isKnownRoguelikeTheme` | 主题代号是否属于该任务已知目录 |
| `normalizeRoguelikeModeForKnownTheme` | 只在主题已知时归一化模式；未知中间态原样返回 |
| `normalizeRoguelikeModeForTheme` | 新主题不支持的模式重置为该主题默认模式（沙洲遗闻 `1`、重启锚点 `16`），无默认值回落首项，其余字段保留 |
| `normalizeRoguelikeAdvancedParams` | 按当前主题补齐缺失或空默认值；无变化返回原引用 |
| `buildRoguelikeCommandParams` | 主题代号在前，生效字段按字段表顺序追加；只含有 CLI 参数名的字段 |
| `requiresRoguelikeDynamicTask` | 主题/模式不在 maa-cli 枚举内，或设置了只有 Core 参数名的字段时为 true |
| `buildRoguelikeDynamicTaskConfig` | 换成 Core 参数名并构造 `{name,type,params}`，补齐 CLI 与 Core 缺省不一致的字段 |
| `buildRoguelikeExecutionPlan` | 返回 `{command, params, taskConfig}`：CLI 可行保持原命令，否则换成 `run` + taskConfig |
| `validateRoguelikeTaskInputError` | 返回首个无效字段 `{key,message}` 或 `null`；顺序为主题已知 → 生效下拉/数字/列表字段合法 → 模式专属必填 |
| `validateRoguelikeTaskInput` | 兼容入口，返回消息或 `null`，不改变命令构造 |

命令拼接：

- 空字符串、未勾选的 checkbox、未设置字段、当前主题/模式不适用的字段、不在当前主题候选表的下拉值与无 CLI 参数名的字段都不写入；checkbox 为 true 时只追加参数名。
- 非 checkbox 字段追加 `参数名 值`；负整数改用 `参数名=值` 单 token（如 `--difficulty=-1`），避免 clap 把空格后的负数当未知选项；`list` 字段按切分后的每一项重复参数名。
- 数字字段只接受字段范围内的整数：运行次数、投资次数与批次为 `1–2147483647`；空值表示未设置，但沙洲遗闻模式 1 的批次数必填。小数、指数、负数或越界不写入，执行前校验返回明确错误。
- 声明 `defaultValue` 的字段在缺失或为空时解析为默认值并始终写入：生息演算 `-m` 因此始终出现（沙洲遗闻 `1`、重启锚点 `16`）；开局职业组缺省“稳扎稳打”，避免 Core 按固定位置点选与核心干员职业不匹配。
- 未声明默认值的 select 不写命令：集成战略 `--mode` 省略，与 CLI 缺省 `0` 一致；界面显示回落首项。
- 集成战略主题为傀影、水月、萨米、萨卡兹、界园与黑流树海；模式候选按主题收敛：通用 `0`/`1`/`4`/`6`/`7`，萨米额外 `5`，萨卡兹额外 `10001`，界园额外 `20001`，黑流树海只有 `0`/`1`/`30001`/`30003`。生息演算主题为沙洲遗闻与重启锚点：沙洲遗闻 `0`/`1`，重启锚点 `16`/`32`/`48`。
- 字段适用条件由字段表声明：`themes` 限定主题（密文板只对萨米、指路鳞只对水月、种子只对萨卡兹刷源石锭、黑流树海参数只对黑流树海），`modes` 限定模式（凹直升只对刷开局、第五层前停止只对刷分、投资多刷只对刷源石锭、常乐节点只对 `20001`、黑流动物与开局奖励只对 `30003`），`requires` 依赖另一字段（非好友助战依赖使用助战、投资次数依赖未禁用投资；种子与凹开局密文板还用 `oneOf` 限定分队）。
- 种子开局是文本参数 `--start-with-seed <种子>`（如 `2b3c4d,rogue_1,120`），仅在萨卡兹刷源石锭且分队为点刺成锭或后勤时显示与下发。凹开局密文板仅在萨米刷开局与生活至上分队下显示。生息演算制作工具名称、加号点击方式与批次数仅在模式 1 显示；`toolsToCraft` 是列表参数，多个工具重复 `-C`；maa-cli 省略 `-C` 时默认制作 16 批荧光棒，执行前校验要求显式填写，服务端 CLI 预检与动态任务预检都会拒绝缺少 `--tools-to-craft` 的模式 1 配置。模式 0 只用“任务完成后清空商店”开关，该字段没有 CLI 参数，只能走动态任务。
- 核心干员是单选：点击打开共享选择模态窗（有识别数据只列已拥有，无数据回退全量目录），只把中文名写回；空值保持未设置，命令不写 `--core-char`，动态任务不写 `core_char`。旧草稿中文名按目录匹配回显，匹配不到原样显示并允许重选。
- 校验 trim 输入判断空值，不修改传给 CLI 的主题字符串。
- 面板只渲染 `isRoguelikeOptionVisible` 过滤后的字段；旧主题残留值不删除，但下拉值必须属于当前主题候选表，越界值标注“不适用于当前主题”、执行校验拒绝且不写入命令；隐藏字段残留值不参与校验与下发。

## 执行路径：CLI 与动态任务

maa-cli 0.7.8 只认识部分主题、模式与参数；黑流树海、界园常乐节点、萨卡兹快速通过、重启锚点及部分开局/结算开关只能通过 dynamic task 下发。

提交顺序固定：先 `normalizeRoguelikeModeForKnownTheme` 归一化，再以同一份结果 `validateRoguelikeTaskInputError`；校验通过且归一化产生变化时提交配置，最后用同一份参数 `buildRoguelikeExecutionPlan` 交给执行 hook。校验失败只设字段错误，不持久化、不提交 run。

- `taskConfig === null` 时保持 `command=roguelike|reclamation` 与空格分隔参数，停止、轮询与结果展示不变。
- 主题或模式不在 CLI 枚举内，或设置了仅声明 Core 参数名的字段时，改用 `command=run`，首参为任务前缀，`taskConfig={name,type:'Roguelike'|'Reclamation',params}`；服务端复用既有动态任务通路生成临时任务文件。
- Core 参数由字段表 `coreParam`/`coreType` 生成；与 Core 布尔语义相反的开关按 `coreInvert` 取反；CLI 与 Core 缺省不一致的字段在动态任务中显式补齐（如补 `stop_when_investment_full:true`、刷开局补空 `blackflow_start_animals`/`blackflow_start_rewards`）。
- 动态任务仍落到 `run_task`，幂等键、Run 身份、停止与终态提示与 CLI 共用控制器。提交体携带当前执行配置 `profileId`，服务端据此解析连接与设备租约；本页只观察和停止该配置发起的 run，切换配置后不展示上一配置的执行投影。
- 服务端两条通路都校验：动态任务由 `validateGameTaskParams` 校验主题/模式组合、字段类型、常乐节点目标、黑流动物/奖励与重启锚点模式；CLI 由 `validateRoguelikeCommandArgs` 在创建 Run 前预检，越界返回 `AGENT_VALIDATION_TASK_ARGS_INVALID`。

## 执行进度

| 内容 | 规则 |
| --- | --- |
| 数据来源 | 活动 Run 读 `run.progress.roguelike`；终态读 `run.result.summary.progress`，失败/中断回退 `run.error.details.summary.progress`；`runSummary.ts` 只用于终态摘要与旧服务端最小回退 |
| 模式字段 | `mode` 原样取自 Run input；缺失或非整数按未知处理，不用主题/模式名反推 |
| 模式化统计 | mode `0`/`30001`/`30003` 展示已结束、通关、成功率（分母>0）与已结算；mode `1` 展示已开始/已结束，通关与成功率仅在 `roundsPassed>0` 时展示；其它已知 mode 展示已开始/已结束，已结算仅在 `roundsSettled>0` 时展示；未知 mode 只展示已开始、已结束与已观察计数，不假设支持结算或投资。`settlementSupported===false` 显示“该模式不提供结算数据”，不显示“已结算 0 局” |
| 投资 | `investment` 非空时独立成组展示轮次、次数、总额与存款；`total`/`deposit` 缺失时整项不渲染，不补 0；`deposit` 固定称“投资存款” |
| 模式过滤 | 用 `progress.command`/`summary.command` 判定模式，不用 `theme` 猜；只保留与当前模式一致的一侧；都没有 command 时仍按终态展示但不带结构化数据；都不匹配时拒绝该 run，改用匹配的 `lastRun` 或空态/加载态 |
| 首屏与身份 | `hasSnapshot=false` 显示“正在确认执行状态…”；身份已恢复但详情未取回（`resolvingIdentity`）继续加载，不冒充空闲、不展示旧结果 |
| 活动期 | 当前局、结束/结算/通关局数、成功率、当前动作、本次任务与本局耗时、最近事件相对时间、目标/剩余局数、最近 5 局与 `degraded` 提示；`targetRounds` 未知不显示目标行，分母为 0 不显示成功率 |
| 终态 | 有 `summary.progress` 时复用活动统计与最近 5 局；没有时用摘要 message 与 settlement 关键字段最小回退；再没有摘要时明确“本次执行没有可用的结构化结果” |
| 黑流子区块 | 仅 `mode==='roguelike'` 且 `progress.blackflow` 非空时渲染：楼层、当前节点名/类型（身份未知显示“当前节点未知”）、观测行动力、最近路由/节点完成、最多 3 条里程碑、策略 profile/结果/建议与相对更新时间。新鲜度按 60/180/300 秒分档：60 内当前语义、60–180“最近已知”、180–300“可能已过期”、超过 300 隐藏当前节点与行动力但保留楼层；终态统一“最后记录”。不展示地图、节点边、候选、OCR/搜索耗时、内部 ID 与原因细节；策略结果与任务 Badge 分离 |
| 徽章 | 只表达任务状态（未开始/启动中/运行中/正在停止/已完成/失败/已停止/已中断）；通关与否放独立结果行 |
| 刷新回退 | `lastRun` 只在 `operationId==='run_task'` 且摘要 `command` 等于当前模式时展示；不继承当前 tracked run 的任务标签 |
| 模式空态 | 空闲按模式显示“还没有开始探索/演算”，无图标、无执行入口 |
| 生息演算 | 只显示任务级状态、本次时长、最近活动相对时间与上次结果；不显示天数、批次、资源、基地或局数 |

相对时间与已用时由面板内 1 秒 interval 驱动，仅在活动 Run 且时间戳有效时启动，卸载清理。未知动作显示“任务执行中”，未知字段不显示，不用 0 补齐；最近局最多 5 条且最新在前；投资统计独立成组。进度面板不改变执行身份、提交、停止或终态提示。

## 回归与关联

- 命令拼接：空值与未勾选项不写入；声明 `defaultValue` 的字段始终写入（沙洲遗闻 `-m 1`、重启锚点 `-m 16`、集成战略 `--roles 稳扎稳打`）；未声明默认值的 select 省略；不适用字段、越界下拉值与非法整数不写入；列表字段逐项重复参数名；无 CLI 参数名的字段不进入命令行。
- 执行路径：全部被 maa-cli 支持时保持原 CLI；黑流树海、`10001`/`20001`/`30001`/`30003`、重启锚点、`clearStore` 或任一只有 Core 参数名的开关生效时改写为 `run` + taskConfig，并补齐 CLI 与 Core 不一致的缺省。
- 可见性：主题/模式专属字段随切换隐藏并停止下发；`requires` 未满足时隐藏（含开关缺省为关）。
- 取值：生效下拉值必须属于当前主题候选表，越界标注且执行拒绝；数字只接受范围内整数；隐藏字段残留值不影响校验。
- 校验：主题 trim 后非空且属于已知目录；越界下拉、非整数/越界数字、列表项不在候选表、刷坍缩范式缺期望范式、刷常乐节点缺目标节点、黑流动物超过两项/羽蛇超过一项、培育目标与黑流策略不匹配时拒绝；切换主题后模式重置为该主题默认（无默认值才回落首项）。
- 归一化不修改入参；`resolveRoguelikeAdvancedValue` 的首项回落只用于显示，不参与命令构造；重启锚点缺模式时补 `16`。
- 配置门控：非 `ready` 时外壳、进度面板与停止入口保留，只门控可编辑区；读取中 `Loading`，失败 `InlineAlert` + `loadError`，“重新加载”走 `reload({force:true})`。
- 编辑锁定：运行/提交在途时模式、主题、字段、开关与核心干员全部禁用，停止可达；提交中按钮显示“正在启动”，重复点击不产生第二次提交。
- 主题归一化：逐字符输入未知中间态不重置；确认已知主题后不支持的模式回落默认；执行按“归一化 → 同参数校验 → 必要时持久化 → 构造 plan”处理。
- 字段错误：结构化校验返回首个错误字段；`aria-invalid`/`aria-errormessage`、可见错误文本与聚焦一致，编辑后清除；全局 toast 不重复。
- 配置同步：失败只出现一个固定 id `roguelike-config-save` 的 error toast 与“重新同步”，不渲染页内 alert；重试成功关闭同 id toast，仅在 `retry()` 返回 true 时提示成功。
- 执行进度：活动 Run 展示当前局、结束/结算/通关计数、成功率、当前动作、计时、目标与最近 5 局；统计项按 `mode` 控制可见性；投资独立成组且 `deposit` 只称“投资存款”；终态复用 `summary.progress` 或摘要回退；徽章只表达任务状态，失败/停止/中断即使无结构化摘要也保留终态；`degraded` 提示进度可能不完整；模式不匹配的进度/摘要/`lastRun` 不展示。
- 焦点：执行后到“终止”，停止并终态后回“开始”；等待战斗结束期间不被抢走。
- 旧草稿：缺新字段的 wire 与本地草稿仍可读，未知扩展字段与显式值原样往返。
- 模式是局部状态：不进 wire，跨模式合并草稿，Activity 保留，真正卸载回到 `roguelike`。
- 执行接线：按当前模式提交，停止/超时/失败/断线恢复由控制器 `runId` 持有，不重新提交；等待战斗结束期间 run 仍 `running`，不触发 15s 停止确认超时，也不显示“正在终止”。
