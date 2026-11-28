# CLAUDE.md

本项目的全部规则在 AGENTS.md，Claude 与其他 agent 遵守同一份：

@AGENTS.md

## Claude 额外注意

- 用子 agent 并行时，按 `docs/tasks/README.md` 第 2 节的线划分，一个子 agent 只做一条线、只改那条线的目录，并让它在自己的 git worktree 里工作。
- 写代码前先写测试并确认失败，这条对子 agent 同样适用，在给它的说明里写明。
- 设计文档（根目录 `00_governance`–`08_operations`）不进 git。提交前用 `git status` 确认没有把它们加进来。
