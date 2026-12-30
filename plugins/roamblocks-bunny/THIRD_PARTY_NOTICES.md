# 第三方版权与许可声明

RoamBlocks Bunny 插件移植自 MiniMax-AI/minimax-code 的开源 Bunny。
上游版本为提交 `83d6ef8`，第一方代码采用 MIT 许可证。
[上游源码](https://github.com/MiniMax-AI/minimax-code/tree/83d6ef8/packages/local-runtime-v2/src)

## 上游组件

以下路径相对于上游仓库的 `packages/local-runtime-v2/src/`。

- `service/bunny/orchestration/workline.service.ts` 管理任务空间和会话关联。
- `service/working-state/` 管理近期约定、过期、替代和简报篇幅。
- `service/assignment/orchestration/assignment.service.ts` 和 `service/assignment/orchestration/assignment-queue.ts` 管理派单和排队。
- `service/assignment/orchestration/report.service.ts` 和 `service/bunny/feedback-report.ts` 处理任务报告。
- `infra/db/schema/bunny-store.ts` 和 `infra/db/bunny-store-migrations.ts` 定义数据表和迁移。
- `service/assignment/orchestration/execution-location.ts` 管理任务工作目录和独立 Git 工作树。
- `service/memory-system/` 提供记忆采集、召回、整理与遗忘流程。工作台使用本地数据库，按明确授权保存内容。
- `service/cron/` 和 `application/session/activity-application.ts` 区分一次性跟进提醒和常规定时任务。工作台使用 Pi 的持久任务调度两类提醒。

## 上游 NOTICE

```text
MiniMax Code
Copyright 2026 MiniMax Code

This first-party project attribution does not replace existing file-level or
package-level licenses, third-party copyright notices, or upstream attributions.
See LICENSE-STATUS.md and THIRD_PARTY_NOTICES.md for the applicable declarations.
```

## 上游 MIT 许可证

```text
MIT License

Copyright (c) 2026 MiniMax Code

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
