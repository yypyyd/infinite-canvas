# 第三方声明

本项目包含或连接以下第三方内容。各第三方内容仍适用其自己的许可证、版权和商标规则，根目录的 AGPL-3.0 不会替代这些规则。

## 开发辅助文件

- `frontend-design` skill 来源于 [anthropics/skills](https://github.com/anthropics/skills)，仓库内保留其 Apache-2.0 许可证文本。
- `vercel-react-best-practices` skill 来源于 [vercel-labs/agent-skills](https://github.com/vercel-labs/agent-skills)，其 `SKILL.md` 元数据声明为 MIT，仓库内保留对应许可证文本。

## 漫剧创作方法论与提示词工艺参考

- 漫剧模块的角色设定板、分镜景别切线、参考图职责与提示词方言、口型/旁白区分、瑕疵分级与防模板化返工等创作方法论，吸收并改写自 MIT 许可的开源项目 [zenstory-ai/drama-skills](https://github.com/zenstory-ai/drama-skills)（MIT License）；分镜动作节拍与镜头画面写法参考了 MIT 许可项目 [lixiaoxiao9888-create/manju-laoli-skill](https://github.com/lixiaoxiao9888-create/manju-laoli-skill)（MIT License）。上述参考仅吸收创作理念并以本项目自身代码独立实现，未复制原仓库脚本或完整文档。
- 跨集承接、叙事切分边界、空间锚点与生成前风险门禁等流程思路参考了公开论文 *DramaFlow: Multi-Agent Generative Video Framework for Narrative Drama Production*（arXiv:2612.00084）的研究思想（论文采用 CC BY-NC-ND 4.0，本项目未复制其正文、代码或图片）。

## 软件依赖

后端、前端和文档站的直接与间接依赖分别记录在 `go.mod`、`go.sum`、`web/package.json`、`web/bun.lock`、`docs/package.json` 和 `docs/bun.lock` 中。各依赖仍适用其自身许可证；发布镜像附带软件物料清单（SBOM），用于追踪实际打包版本。

漫剧中文语音对时在服务端使用 [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx) 和 [Zipformer CTC 中文小模型](https://huggingface.co/csukuangfj/sherpa-onnx-zipformer-ctc-small-zh-int8-2025-07-16)（Apache-2.0，镜像内许可证位于 `/usr/share/common-licenses/Apache-2.0`），另使用 pinyin-pro（MIT）和 diff（BSD-3-Clause）。依赖版本见 `scripts/drama-asr/package-lock.json`。

## 提示词仓库

管理后台可以由部署者主动从多个第三方 GitHub 仓库同步提示词。项目源码只提供同步逻辑，不主张这些远程内容的著作权。部署者应在同步、展示或再分发前检查对应仓库的许可证与内容授权，来源列表见[第三方 GitHub 提示词仓库](docs/content/docs/overview/third-party-prompt-repositories.mdx)。

## 商标与演示素材

OpenAI、Claude、Gemini、DeepSeek、Grok、GLM、Linux.do 等名称和图标属于各自权利人，仅用于说明兼容渠道或功能，不表示官方合作或背书。仓库中的项目 Logo、界面截图和模板预览素材不授予第三方商标权。

## 内置 API 网关（Nexa）

`gateway/` 目录及 `web/src/lib/gateway/` 源自 Nexa（imageNexa），按 MIT 许可证并入本项目，原始许可证全文保留在 `gateway/LICENSE`。合并后的整体按本项目许可证发布，但 MIT 部分的版权声明与许可文本须随源码与发行物一并保留。
