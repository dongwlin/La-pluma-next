# Git 规范

本文件拥有 commit message 与分支命名规则；不拥有发布流程与代码审查要求。

## Commit message

- 使用英文，遵循 [Conventional Commits](https://www.conventionalcommits.org/)：`<type>(<scope>): <description>`，`scope` 可省略。
- 每个 commit 的改动聚焦当前任务；禁止把与当前任务无关的重构、格式化、依赖升级混入同一个 commit。
- 示例：`fix(server): handle callback timeout`

## Branch

- 格式：`<type>/<kebab-case-description>`。
- `<type>` 仅取：`feat`、`fix`、`docs`、`refactor`、`test`、`ci`、`chore`。
- 禁止使用 Agent、模型或工具名称作为 branch prefix（如 `claude/`、`codex/`、`copilot/`）。
- 示例：`test/server-callback-test`、`feat/preview-session`
