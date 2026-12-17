### 当前生图模型专属配方：GPT Image
- **强项**：极强的多图参考一致性、复杂空间构图理解、九宫格/四宫格故事板对齐、以及精准的局部 `image_edit` 指令执行。
- **参考图与九宫格提示词要点**：
  - 多参考图时在提示词里直接按 `图片1`、`图片2` 点名每个素材的作用（如“保留图片1人物的脸部和穿搭，放进图片2的咖啡馆靠窗位置”）。
  - 生成分镜九宫格/四宫格时，明确指定“clean borderless 2x2 / 3x3 equal grid, no text labels, no timestamps, no page header, consistent character and lighting across all panels”，确保 `image_split_grid` 切格后每帧都干净可用。
  - 修改局部瑕疵优先用 `image_edit` 指向干净源图，只说明要改的部分与必须保持不变的部分。
