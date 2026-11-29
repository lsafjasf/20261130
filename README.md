# 20261130

Repository initialized for 20261130.

## exr_conform — VFX 回套前 EXR 序列校验

纯 Python、零依赖。只解析受限 EXR 头（不解码像素），对序列**每一帧**
核对 AOV 契约；缺 AOV、通道类型冲突、帧缺号、窗口变化、合成引用不符
一律阻断回套（exit 1），绝不只看一张预览图。

```bash
python3 -m exr_conform "renders/shot_010/beauty.####.exr" \
    --spec examples/spec.json --comp examples/comp.json
```

- `exr_conform/header.py` — 受限 EXR 头解析（大小上限、拒绝 multi-part/deep）
- `exr_conform/spec.py` — AOV 契约（每帧名称可变，类型必须一致）
- `exr_conform/sequence.py` — 全帧扫描：通道集合、类型漂移、dataWindow、帧区间
- `exr_conform/compref.py` — 合成引用核对（帧范围覆盖、必需 AOV）
- `exr_conform/cli.py` — 出口码：0 通过 / 1 阻断 / 2 用法错误

测试：`python3 -m unittest discover -s tests`
