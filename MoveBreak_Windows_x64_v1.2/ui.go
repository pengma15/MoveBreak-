package main

import (
	"strconv"
	"time"
)

const (
	mainW  = 430
	mainH  = 580
	noteW  = 360
	noteH  = 166
	left   = 0
	center = 1
	right  = 2
)

func (c *canvas) txt(x, y, w, h int, s string, size, weight int, fg ink, align int) {
	c.labels = append(c.labels, label{box{x, y, w, h}, s, size, weight, fg, align, false})
}
func (c *canvas) num(x, y, w, h int, s string, size, weight int, fg ink, align int) {
	c.labels = append(c.labels, label{box{x, y, w, h}, s, size, weight, fg, align, true})
}

func (c *canvas) button(b box, id action, bg, fg ink, caption string, fs, r int, frame bool) {
	c.hits = append(c.hits, hit{b, id})
	col, edge := bg, border
	if c.hover == id || c.down == id {
		switch bg {
		case teal:
			col = 0x0c6453
		case white, paper:
			col = 0xe8f1ef
		default:
			col = 0xd4eae4
		}
		if c.down == id {
			if bg == teal {
				col = 0x074e41
			} else {
				col = 0xc5e3db
			}
		}
	}
	if c.focus == id {
		c.rect(0x399c89, b.x-2, b.y-2, b.w+4, b.h+4, r+2)
	}
	if frame {
		c.rect(edge, b.x, b.y, b.w, b.h, r)
		c.rect(col, b.x+1, b.y+1, b.w-2, b.h-2, r-1)
	} else {
		c.rect(col, b.x, b.y, b.w, b.h, r)
	}
	if caption != "" {
		c.txt(b.x, b.y, b.w, b.h, caption, fs, 600, fg, center)
	}
}
func (c *canvas) stageCard(a *app, now time.Time) {
	phase := a.Phase
	col := accents[phase]
	c.rect(0xe7eeeb, 20, 62, 390, 196, 18)
	c.rect(white, 20, 60, 390, 196, 18)
	c.txt(42, 81, 177, 30, a.phaseName(phase), 20, 600, col, left)
	c.num(38, 106, 205, 74, clock(a.Left), 58, 650, textColor, left)
	c.scene(240, 61, phase)
	c.rect(0xe7eeec, 42, 198, 346, 6, 3)
	f := max(0., min(1., float64(a.Left)/float64(a.Total)))
	c.round(col, 42, 198, 346*f, 6, 3)
	c.txt(42, 212, 184, 32, a.tr("接下来   ", "Next   ")+a.phaseName((phase+1)%3), 14, 400, fine, left)
	if a.Running {
		at := now.Add(a.Left).Format("15:04")
		c.txt(228, 212, 160, 32, a.tr(at+" 切换", "Starts at "+at), 14, 400, fine, right)
	} else {
		total := a.duration(a.Minutes[0] + a.Minutes[1] + a.Minutes[2])
		c.txt(228, 212, 160, 32, a.tr("每轮 "+total, total+" per cycle"), 14, 400, fine, right)
	}
}
func (c *canvas) switchRow(y int, id action, name, detail string, on, en bool) {
	column := 119
	if en {
		column = 165
	}
	c.txt(38, y, column-43, 46, name, 15, 600, textColor, left)
	c.txt(column, y, 337-column, 46, detail, 14, 400, fine, left)
	c.button(box{338, y + 3, 62, 40}, id, white, fine, "", 0, 12, false)
	track, knob := ink(0x91a29f), 359.
	if on {
		track, knob = teal, 379.
	}
	c.rect(track, 347, y+11, 44, 24, 12)
	c.dot(white, knob, float64(y+23), 9)
}

func (c *canvas) dashboard(a *app, now time.Time) {
	stateColor := teal
	if a.started && !a.Running {
		stateColor = 0xa6531d
	}
	c.dot(stateColor, 30, 31, 4.5)
	c.txt(43, 13, 139, 36, a.state(), 15, 600, stateColor, left)
	labelSound := a.tr("声音已开", "Sound")
	if !a.sound {
		labelSound = a.tr("已静音", "Muted")
	}
	c.button(box{182, 12, 91, 38}, sound, paper, fine, "", 0, 10, false)
	c.txt(212, 12, 61, 38, labelSound, 14, 400, fine, left)
	c.poly(fine, 188, 28, 192, 28, 197, 24, 197, 38, 192, 34, 188, 34)
	if a.sound {
		c.line(fine, 1.6, 200, 28, 202, 31, 200, 34)
		c.line(fine, 1.6, 203, 25, 206, 29, 206, 33, 203, 37)
	} else {
		c.line(fine, 1.6, 200, 28, 206, 34)
		c.line(fine, 1.6, 200, 34, 206, 28)
	}
	c.button(box{274, 12, 87, 38}, settings, paper, fine, "", 0, 10, false)
	offset := 0.
	if !a.en {
		offset = 9
	}
	for i := 0; i < 3; i++ {
		y := 25 + float64(i)*6
		c.line(fine, 1.6, 278+offset, y, 293+offset, y)
		c.dot(fine, 282+offset+float64(i%2)*7, y, 2.6)
	}
	c.txt(299+int(offset), 12, 62-int(offset), 38, a.tr("设置", "Settings"), 14, 400, fine, left)
	c.stageCard(a, now)
	for i := range a.Minutes {
		x := 20 + i*133
		col, bg, muted := textColor, white, fine
		if a.Phase == i {
			col, bg, muted = accents[i], tints[i], accents[i]
		}
		c.button(box{x, 274, 124, 68}, sit+action(i), bg, col, "", 0, 13, a.Phase != i)
		c.txt(x, 281, 124, 26, a.phaseName(i), 15, 600, col, center)
		c.txt(x, 307, 124, 26, a.duration(a.Minutes[i]), 14, 400, muted, center)
		if a.Phase == i {
			c.dot(col, float64(x+16), float64(294), 3)
		}
	}
	c.button(box{20, 361, 186, 50}, toggle, teal, white, "", 0, 12, false)
	if a.Running {
		c.rect(white, 79, 379, 4, 15, 1)
		c.rect(white, 87, 379, 4, 15, 1)
		c.txt(95, 361, 66, 50, a.toggleTitle(), 17, 600, white, center)
	} else {
		c.poly(white, 63, 378, 63, 394, 76, 386)
		c.txt(83, 361, 78, 50, a.toggleTitle(), 17, 600, white, center)
	}
	c.button(box{216, 361, 99, 50}, next, white, textColor, a.tr("下一项", "Next"), 15, 12, true)
	c.button(box{325, 361, 85, 50}, reset, white, textColor, a.tr("重置", "Reset"), 15, 12, true)
	c.rect(white, 20, 429, 390, 102, 15)
	auto := a.tr("已关闭，保持连续计时", "Runs continuously")
	if a.idleMinutes > 0 {
		idle := a.duration(a.idleMinutes)
		auto = a.tr("无操作 "+idle+"后自动暂停", "Pause after "+idle+" idle")
	}
	c.switchRow(432, smartToggle, a.tr("智能计时", "Smart timer"), auto, a.idleMinutes > 0, a.en)
	c.rect(border, 38, 480, 354, 1, 0)
	c.switchRow(483, loginToggle, a.tr("登录自启", "Start at sign-in"), a.tr("登录 Windows 后在托盘运行", "Run in the system tray"), a.login, a.en)
	footer := a.tr("最小化或关闭窗口后，程序留在托盘", "Close or minimize to keep running in the tray.")
	if !a.tray {
		footer = a.tr("最小化后继续计时，关闭窗口退出", "Minimize to keep timing. Close to exit.")
	}
	c.txt(23, 537, 302, 35, footer, 13, 400, fine, left)
	c.button(box{325, 537, 85, 35}, quit, paper, fine, a.tr("退出程序", "Exit"), 13, 8, false)
}
func (c *canvas) editor(a *app) {
	c.txt(22, 10, 195, 42, a.tr("计时设置", "Timer settings"), 22, 600, textColor, left)
	c.button(box{219, 13, 139, 36}, defaults, paper, teal, a.tr("恢复默认", "Restore defaults"), 14, 9, false)
	c.txt(23, 54, 390, 28, a.tr("点击数字可直接输入，每项 1 到 99 分钟。", "Click a number to enter 1 to 99 minutes."), 14, 400, fine, left)
	c.rect(white, 20, 98, 390, 210, 16)
	for i := range a.draft {
		y := 98 + 70*i
		if i > 0 {
			c.rect(border, 38, y, 354, 1, 0)
		}
		c.dot(accents[i], 46, float64(y+35), 4)
		c.txt(61, y, 122, 70, a.phaseName(i), 16, 600, textColor, left)
		for j := 0; j <= 1; j++ {
			x := 188 + 116*j
			c.button(box{x, y + 16, 38, 38}, sub0+action(i+3*j), paper, textColor, "", 0, 10, false)
			c.rect(fine, x+12, y+34, 14, 2, 1)
			if j == 1 {
				c.rect(fine, x+18, y+28, 2, 14, 1)
			}
		}
		n := strconv.Itoa(a.draft[i])
		bg := white
		if a.field == i {
			bg = mint
			if a.entry != "" {
				n = a.entry
			}
		}
		c.button(box{231, y + 15, 68, 40}, field0+action(i), bg, textColor, "", 0, 10, false)
		c.num(231, y+15, 68, 40, n, 22, 600, textColor, center)
		c.txt(356, y, 52, 70, a.tr("分钟", "min"), 15, 400, fine, left)
	}
	c.rect(white, 20, 324, 390, 128, 16)
	c.txt(38, 333, 178, 28, a.tr("无操作多久后暂停", "Pause when idle for"), 16, 600, textColor, left)
	c.txt(216, 333, 176, 28, a.tr("仅在智能计时下生效", "Smart timer only"), 13, 400, fine, right)
	for i, minutes := range []int{3, 5, 10, 15} {
		id := [...]action{idle3, idle5, idle10, idle15}[i]
		bg, fg := paper, textColor
		if minutes == a.draftIdle {
			bg, fg = teal, white
		}
		c.button(box{38 + i*91, 369, 81, 38}, id, bg, fg, a.duration(minutes), 14, 9, false)
	}
	c.txt(38, 413, 354, 30, a.tr("离开满 20 分钟，回来后从坐姿重新计时。", "After 20 min away, a new cycle starts with sitting."), 14, 400, fine, left)
	total := a.duration(a.draft[0] + a.draft[1] + a.draft[2])
	c.txt(23, 465, 230, 40, a.tr("每轮共 "+total, total+" per cycle"), 15, 600, teal, left)
	c.button(box{265, 465, 145, 40}, preview, white, textColor, a.tr("测试提醒", "Test reminder"), 14, 10, true)
	c.button(box{20, 515, 228, 46}, save, teal, white, a.tr("保存设置", "Save settings"), 16, 12, false)
	c.button(box{258, 515, 152, 46}, cancel, white, textColor, a.tr("取消", "Cancel"), 16, 12, true)
}
func (c *canvas) mainView(a *app, now time.Time) {
	c.begin(paper)
	if a.settings {
		c.editor(a)
	} else {
		c.dashboard(a, now)
	}
	c.button(box{365, 15, 45, 32}, languageToggle, white, teal, a.tr("EN", "中文"), 14, 10, true)
}

var hints = [3]string{"放下桌面，放松肩膀，双脚踩实。", "升起桌面，手肘自然放在身体两侧。", "双脚交替轻抬，按舒服的节奏踏步。"}

var promptsEN = [3]string{"Sit for ", "Stand for ", "Step in place for "}
var hintsEN = [3]string{"Lower your desk and relax your shoulders.", "Raise your desk and relax your arms.", "Take light, easy steps in place."}

func (c *canvas) notification(n *notice, a *app) {
	c.begin(border)
	c.rect(white, 1, 1, noteW-2, noteH-2, 0)
	if n == nil {
		return
	}
	phase := n.phase
	col := accents[phase]
	c.rect(col, 0, 0, 5, noteH, 0)
	sub := a.tr("动一动", "MoveBreak")
	if n.preview {
		sub += a.tr("   ·   提醒预览", "   ·   Preview")
	}
	c.txt(23, 10, 290, 26, sub, 13, 600, col, left)
	c.txt(22, 36, 324, 36, a.tr(a.phaseName(phase)+"  ", promptsEN[phase])+a.duration(n.minutes), 21, 600, textColor, left)
	c.txt(23, 71, 326, 27, a.tr(hints[phase], hintsEN[phase]), 15, 400, fine, left)
	if n.preview {
		c.txt(23, 108, 186, 40, a.tr("预览不影响当前计时", "Timer unchanged"), 13, 400, fine, left)
	} else {
		c.button(box{23, 108, 180, 40}, delay, paper, textColor, a.tr("5 分钟后再提醒", "Snooze 5 min"), 15, 9, false)
	}
	c.button(box{213, 108, 125, 40}, dismiss, teal, white, a.tr("知道了", "Got it"), 15, 9, false)
}
