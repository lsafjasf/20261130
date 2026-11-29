#!/usr/bin/env bash
# 合成测试片: 母版与审片版在色彩/帧率/增益上不同(代理差异),
# 并注入真实剪辑差异(审片版少一段镜头、少一条字幕、少一声提示音、多一个红框)。
set -euo pipefail
cd "$(dirname "$0")"

# 母版: 4 镜头 x 6s = 24s, 24fps, 1280x720, Rec.709
# 提示音: 4s 10s 16s 20s 22.5s
M_AUDIO="0.15*sin(2*PI*300*t)+0.6*sin(2*PI*1200*t)*(between(t\,4\,4.3)+between(t\,10\,10.3)+between(t\,16\,16.3)+between(t\,20\,20.3)+between(t\,22.5\,22.8))"
ffmpeg -y -v error \
  -f lavfi -t 6 -i "testsrc2=size=1280x720:rate=24" \
  -f lavfi -t 6 -i "smptebars=size=1280x720:rate=24" \
  -f lavfi -t 6 -i "mandelbrot=size=1280x720:rate=24" \
  -f lavfi -t 6 -i "gradients=size=1280x720:rate=24" \
  -f lavfi -i "aevalsrc=$M_AUDIO:d=24" \
  -filter_complex "[0:v][1:v][2:v][3:v]concat=n=4:v=1:a=0[v]" \
  -map "[v]" -map 4:a \
  -c:v libx264 -crf 18 -pix_fmt yuv420p \
  -color_primaries bt709 -color_trc bt709 -colorspace bt709 \
  -c:a aac master_v.mp4

# 审片版: 从母版派生, 去掉 12-18s 镜头(少镜头3) = 18s, 25fps, 640x360, 色彩偏移, -8dB
# 12-14s 叠加红框(画面差异); 提示音仅 4s 10s 14s(=母版20s), 母版 16s/22.5s 提示音缺失
P_AUDIO="0.15*sin(2*PI*300*t)+0.6*sin(2*PI*1200*t)*(between(t\,4\,4.3)+between(t\,10\,10.3)+between(t\,14\,14.3))"
ffmpeg -y -v error \
  -i master_v.mp4 \
  -f lavfi -i "aevalsrc=$P_AUDIO:d=18" \
  -filter_complex "[0:v]trim=0:12,setpts=PTS-STARTPTS[v1];[0:v]trim=18:24,setpts=PTS-STARTPTS[v2];[v1][v2]concat=n=2:v=1:a=0,scale=640:360,fps=25,hue=h=25:s=1.4,eq=brightness=0.05:saturation=1.3,drawbox=x=100:y=80:w=120:h=90:color=red:t=fill:enable='between(t\,12\,14)'[v]" \
  -map "[v]" -map 1:a -af volume=-8dB \
  -c:v libx264 -crf 30 -pix_fmt yuv420p \
  -color_primaries bt470bg -color_trc gamma28 -colorspace bt470bg \
  -c:a aac proxy_v.mp4

cat > master.srt <<'EOF'
1
00:00:01,000 --> 00:00:02,500
Opening title

2
00:00:07,000 --> 00:00:08,500
Second line

3
00:00:13,000 --> 00:00:14,500
Third line

4
00:00:19,000 --> 00:00:20,500
Final line
EOF

# 审片版字幕: 缺第 2 条; 第 4 条时间平移 -6s
cat > proxy.srt <<'EOF'
1
00:00:01,000 --> 00:00:02,500
Opening title

2
00:00:13,000 --> 00:00:14,500
Final line
EOF

ffmpeg -y -v error -i master_v.mp4 -i master.srt -c copy -c:s mov_text master.mp4
ffmpeg -y -v error -i proxy_v.mp4 -i proxy.srt -c copy -c:s mov_text proxy.mp4
rm -f master_v.mp4 proxy_v.mp4
echo "生成完成: master.mp4 proxy.mp4"
