# subbus-audit

5.1 子总线折叠到立体声的印前审计工具。它逐个 subbus 对比折叠系数、相位和
中心占比，标出错误路由，并列出所有人工可调项。只读会话描述文件，不碰音频。

典型症状：折叠后对白被侧声道拉偏，但主输出峰值仍然达标——峰值表只看电平，
看不到声像偏移和反相抵消，必须用中心占比和相位检查才能抓到。

## 快速使用

无第三方依赖，Python 3.9+ 即可。

```bash
./subbus-audit examples/session_51.json            # 文本报告
./subbus-audit examples/session_51.json --format json
./subbus-audit examples/session_51.json --out report.txt
```

退出码：`0` 无错误级问题；`1` 存在错误级发现；`2` 会话文件读不进。

`examples/session_51.json` 复现了上述症状（峰值 -1.2 dBFS 达标，但 DIA 对白
中心占比只有 60.9%）；`examples/session_51_fixed.json` 是修好的对照组。

## 会话文件格式

```json
{
  "session": "REEL5_FINAL_51",
  "fold_standard": "loro",
  "peak_ceiling_dbfs": -1.0,
  "subbuses": [
    {
      "name": "DIA",
      "role": "dialogue",
      "downmix": {
        "C":  {"to_L": 0.7071, "to_R": 0.7071},
        "Ls": {"to_L": 0.7071, "phase_L_deg": 0.0},
        "Rs": {"to_R": 0.7071, "phase_R_deg": 0.0}
      }
    }
  ],
  "stems": [
    {"name": "DIA_MAIN", "role": "dialogue", "subbus": "DIA",
     "channel": "C", "rms_dbfs": -24.0, "peak_dbfs": -13.0}
  ]
}
```

- `fold_standard`：`loro`（C/环绕 -3 dB 同相）或 `ltrt`（环绕 ±90°）。
- `downmix` 的键是 5.1 声道 `L/R/C/LFE/Ls/Rs`；`to_L`/`to_R` 是线性增益，
  `phase_L_deg`/`phase_R_deg` 是该支路相移。缺省声道按不折叠处理。
- stem 的 `role` 取 `dialogue/music/fx/bg/other`，`channel` 是它进入子总线
  的声道；`rms_dbfs` 用于中心占比，`peak_dbfs` 用于主输出峰值估计。

## 检查项

| 代码 | 级别 | 含义 |
|---|---|---|
| `COEFFICIENT_OFF_STANDARD` | 警告/错误 | 折叠系数偏离标准（>1 dB 警告，>3 dB 错误） |
| `FOLD_LEG_MISSING` | 错误 | 标准要求的折叠支路缺失 |
| `PHASE_OFF_STANDARD` | 警告/错误 | 支路相位偏离标准（>90° 判错误） |
| `SURROUND_POLARITY_MISMATCH` | 错误 | Ls→L 与 Rs→R 互为反相，环绕抵入 S 侧拉扯声像 |
| `SURROUND_SWAP_SUSPECT` | 错误 | 环绕串入对侧，疑似 Ls/Rs 接反 |
| `CROSS_CHANNEL_LEAK` | 错误 | 前声道泄漏到对侧 |
| `LFE_FOLDED` | 警告 | LFE 折入立体声（LoRo/LtRt 通常应丢弃） |
| `DIALOGUE_IN_SURROUND` | 错误 | 对白 stem 送进了 Ls/Rs |
| `DIALOGUE_OFF_CENTER` | 警告 | 对白 stem 硬贴 L 或 R |
| `DIALOGUE_CENTER_RATIO_LOW` | 警告/错误 | 对白中心占比 <85%（<70% 判错误） |
| `ROUTE_ROLE_MISMATCH` | 警告 | stem 角色与子总线角色不符 |

中心占比 = 折叠后 M 分量功率 / (M+S) 功率，按各声道不相关、以 stem RMS 为
权重计算；对白子总线单独给出 `dialogue_center_ratio`。主输出峰值按最坏相干
和估计，与 `peak_ceiling_dbfs` 比较——它达标不代表声像正确。

## 人工可调项

每条发现都带 `adjustables`，报告末尾有去重汇总，路径直接对应会话文件：

- `subbus[名].downmix.<声道>.to_L/to_R` —— 折叠系数（推子/矩阵增益）
- `subbus[名].downmix.<声道>.phase_L_deg/phase_R_deg` —— 相位/极性开关
- `stem[名].channel` —— stem 进子总线的声道（路由错误改这里）
- `stem[名].subbus` —— stem 所属子总线

## 测试

```bash
PYTHONPATH=src python3 -m unittest discover -s tests -v
```
