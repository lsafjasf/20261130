package output

import (
	"fmt"
	"html/template"
	"io"
	"math"

	"shadetrack/internal/model"
)

type series struct {
	Name   string
	Color  string
	Points []point
}

type point struct {
	X, Y float64
}

type chart struct {
	Title string
	YUnit string
	Lines []series
}

var palette = []string{"#2563eb", "#dc2626", "#059669", "#d97706", "#7c3aed", "#0891b2"}

func buildCharts(res *model.SolveResult) []chart {
	camSeries := func(pick func(model.NodeState) float64) []series {
		lines := make([]series, len(res.Cameras))
		for i, cam := range res.Cameras {
			s := series{Name: cam, Color: palette[i%len(palette)]}
			for _, n := range res.Timeline {
				if n.Camera == cam {
					s.Points = append(s.Points, point{n.Time, pick(n)})
				}
			}
			lines[i] = s
		}
		return lines
	}
	return []chart{
		{Title: "Auto-exposure drift (luminance)", YUnit: "stops", Lines: camSeries(func(n model.NodeState) float64 { return n.AEStops })},
		{Title: "AWB drift: red vs green", YUnit: "stops", Lines: camSeries(func(n model.NodeState) float64 { return n.AWBRedX })},
		{Title: "AWB drift: blue vs green", YUnit: "stops", Lines: camSeries(func(n model.NodeState) float64 { return n.AWBBlueX })},
	}
}

// svgChart renders one inline line chart, roughly 720x260.
func svgChart(c chart) template.HTML {
	const (
		w, h         = 720.0, 260.0
		left, bottom = 64.0, 34.0
		top, right   = 18.0, 14.0
	)
	plotW, plotH := w-left-right, h-top-bottom
	xmin, xmax := math.Inf(1), math.Inf(-1)
	ymin, ymax := math.Inf(1), math.Inf(-1)
	for _, l := range c.Lines {
		for _, p := range l.Points {
			xmin = math.Min(xmin, p.X)
			xmax = math.Max(xmax, p.X)
			ymin = math.Min(ymin, p.Y)
			ymax = math.Max(ymax, p.Y)
		}
	}
	if xmax <= xmin {
		xmax = xmin + 1
	}
	if ymax <= ymin {
		ymax, ymin = ymin+0.01, ymin-0.01
	}
	pad := (ymax - ymin) * 0.08
	ymin -= pad
	ymax += pad
	if ymin < 0 && ymax < 0 {
		ymax = 0
	}
	if ymin > 0 && ymax > 0 {
		ymin = 0
	}
	sx := func(v float64) float64 { return left + (v-xmin)/(xmax-xmin)*plotW }
	sy := func(v float64) float64 { return top + (ymax-v)/(ymax-ymin)*plotH }

	s := fmt.Sprintf("<svg viewBox='0 0 %.0f %.0f' role='img' aria-label='%s'>", w, h, c.Title)
	s += fmt.Sprintf("<rect x='0' y='0' width='%.0f' height='%.0f' fill='white'/>", w, h)
	// gridlines and y labels (5 rows)
	for i := 0; i <= 4; i++ {
		yv := ymin + (ymax-ymin)*float64(i)/4
		yy := sy(yv)
		s += fmt.Sprintf("<line x1='%.1f' y1='%.1f' x2='%.1f' y2='%.1f' stroke='#e5e7eb'/>", left, yy, w-right, yy)
		s += fmt.Sprintf("<text x='%.1f' y='%.1f' font-size='10' fill='#374151' text-anchor='end'>%.3f</text>", left-6, yy+3, yv)
	}
	// zero line emphasized
	if ymin < 0 && ymax > 0 {
		z := sy(0)
		s += fmt.Sprintf("<line x1='%.1f' y1='%.1f' x2='%.1f' y2='%.1f' stroke='#9ca3af' stroke-dasharray='4 3'/>", left, z, w-right, z)
	}
	// axes
	s += fmt.Sprintf("<line x1='%.1f' y1='%.1f' x2='%.1f' y2='%.1f' stroke='#6b7280'/>", left, top, left, h-bottom)
	s += fmt.Sprintf("<line x1='%.1f' y1='%.1f' x2='%.1f' y2='%.1f' stroke='#6b7280'/>", left, h-bottom, w-right, h-bottom)
	for _, l := range c.Lines {
		path := ""
		for i, p := range l.Points {
			cmd := "M"
			if i > 0 {
				cmd = "L"
			}
			path += fmt.Sprintf("%s%.1f,%.1f ", cmd, sx(p.X), sy(p.Y))
		}
		s += fmt.Sprintf("<path d='%s' fill='none' stroke='%s' stroke-width='1.8'/>", path, l.Color)
		for _, p := range l.Points {
			s += fmt.Sprintf("<circle cx='%.1f' cy='%.1f' r='2.4' fill='%s'/>", sx(p.X), sy(p.Y), l.Color)
		}
	}
	// x labels (up to 6 ticks)
	ticks := 6
	if len(c.Lines) > 0 && len(c.Lines[0].Points) < ticks {
		ticks = len(c.Lines[0].Points)
	}
	for i := 0; i < ticks; i++ {
		xv := xmin + (xmax-xmin)*float64(i)/float64(maxInt(ticks-1, 1))
		s += fmt.Sprintf("<text x='%.1f' y='%.1f' font-size='10' fill='#374151' text-anchor='middle'>%.0fs</text>", sx(xv), h-bottom+15, xv)
	}
	s += fmt.Sprintf("<text x='%.1f' y='14' font-size='13' font-weight='600' fill='#111827'>%s (%s)</text>", left, c.Title, c.YUnit)
	// legend
	lx := w - right - 10
	for i := len(c.Lines) - 1; i >= 0; i-- {
		l := c.Lines[i]
		s += fmt.Sprintf("<rect x='%.1f' y='20' width='10' height='10' fill='%s'/><text x='%.1f' y='29' font-size='11' fill='#111827' text-anchor='end'>%s</text>", lx-90, l.Color, lx-12, l.Name)
		lx -= 96
	}
	s += "</svg>"
	return template.HTML(s)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

const reportTmpl = `<!doctype html>
<html lang="zh">
<head><meta charset="utf-8"><title>shadetrack 漂移校正报告</title>
<style>
body{font-family:-apple-system,Segoe UI,Roboto,"Helvetica Neue",sans-serif;margin:28px;color:#1f2937;background:#f9fafb}
h1{font-size:22px} h2{font-size:16px;margin-top:28px}
table{border-collapse:collapse;background:white;font-size:12px}
th,td{border:1px solid #d1d5db;padding:5px 9px;text-align:right}
th:first-child,td:first-child{text-align:left}
.card{background:white;border:1px solid #e5e7eb;border-radius:8px;padding:14px;margin-bottom:16px}
.muted{color:#6b7280;font-size:12px}
svg{max-width:100%;height:auto;background:white;border:1px solid #e5e7eb;border-radius:8px}
.tag{display:inline-block;padding:2px 8px;border-radius:999px;font-size:11px;margin-right:6px}
.ok{background:#dcfce7;color:#166534}.bad{background:#fee2e2;color:#991b1b}
</style></head><body>
<h1>shadetrack 自动曝光 / 白平衡漂移报告</h1>
<p class="muted">估计在对数域进行；t0 各相机增益固定为 0，因此校正只抵消相对漂移，不改变各机位初始创意曝光。</p>
<div class="card">
	<strong>锚点统计</strong><br>
	灰卡 {{.AnchorCount.gray}} 条 · 肤色 {{.AnchorCount.skin}} 条 · 重叠区 {{.AnchorCount.overlap}} 条
	{{if .Connected}}<span class="tag ok">相机图连通</span>{{else}}<span class="tag bad">相机图不连通</span>{{end}}
	{{range .Residuals}}<br><span class="muted">{{.Kind}} 拟合残差 RMS：{{printf "%.4f" .RMSStops}} stops（{{.Count}} 行约束）</span>{{end}}
</div>
{{range .Charts}}{{.}}{{end}}
<h2>校正倍率（线性光，末时刻）</h2>
<table><tr><th>相机</th><th>R ×</th><th>G ×</th><th>B ×</th></tr>
{{range .LastCorrections}}<tr><td>{{.Camera}}</td><td>{{printf "%.4f" .MultR}}</td><td>{{printf "%.4f" .MultG}}</td><td>{{printf "%.4f" .MultB}}</td></tr>{{end}}
</table>
<p class="muted">完整逐时刻数据见 drift_timeline.csv 与 corrections.json；关键帧 1D LUT 见 luts/ 目录。</p>
</body></html>`

type reportData struct {
	AnchorCount     map[string]int
	Connected       bool
	Residuals       []model.Residual
	Charts          []template.HTML
	LastCorrections []model.Correction
}

// WriteReport renders the standalone HTML report.
func WriteReport(w io.Writer, res *model.SolveResult) error {
	charts := buildCharts(res)
	htmlCharts := make([]template.HTML, len(charts))
	for i, c := range charts {
		htmlCharts[i] = svgChart(c)
	}
	var last []model.Correction
	if len(res.Times) > 0 {
		tEnd := res.Times[len(res.Times)-1]
		for _, c := range res.Corrections {
			if c.Time == tEnd {
				last = append(last, c)
			}
		}
	}
	t, err := template.New("report").Parse(reportTmpl)
	if err != nil {
		return err
	}
	return t.Execute(w, reportData{
		AnchorCount:     res.AnchorCount,
		Connected:       res.Connected,
		Residuals:       res.Residuals,
		Charts:          htmlCharts,
		LastCorrections: last,
	})
}
