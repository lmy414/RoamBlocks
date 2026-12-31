package main

// 第 20 页「工作台偏好」：外观与快捷键的可复用设置入口，以及本地演示数据
// 摘要。外观与快捷键的详细控件按第二阶段分工由后续模块接入，本页固定提供
// 两条可覆盖的设置区：appearance 与 shortcuts，模块首次初始化时调用
// registerWorkbenchPrefsSection 注册或替换同名区块，不需要再改设置侧栏。
// 全部内容为本地模拟状态，不连接真实模型、终端、文件或后端。

import (
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// workbenchPrefsSection 是工作台偏好页里的一个可复用设置区块。Draw 只画
// 区块正文，标题由页面统一绘制。
type workbenchPrefsSection struct {
	Key   string
	Title string
	Draw  func(*App, Colors)
}

var (
	workbenchPrefsMu       sync.RWMutex
	workbenchPrefsOrder    []string
	workbenchPrefsSections = map[string]workbenchPrefsSection{}
)

func init() {
	registerPage(prefsPage, "工作台偏好", p20Draw)
	// 默认区块只在同名正式注册尚未出现时补上，避免覆盖先执行的 init 注册。
	registerWorkbenchPrefsDefault(workbenchPrefsSection{
		Key: "appearance", Title: "外观", Draw: p20AppearanceDefaults,
	})
	registerWorkbenchPrefsDefault(workbenchPrefsSection{
		Key: "shortcuts", Title: "快捷键", Draw: p20ShortcutsDefaults,
	})
}

// registerWorkbenchPrefsSection 注册或替换一个设置区块。Key、Title 不能为
// 空，Draw 不能为 nil；同名 Key 替换内容并保持原有顺序，新 Key 追加在末尾。
func normalizeWorkbenchPrefsSection(sec workbenchPrefsSection) workbenchPrefsSection {
	sec.Key = strings.TrimSpace(sec.Key)
	sec.Title = strings.TrimSpace(sec.Title)
	if sec.Key == "" {
		panic("workbench prefs: section key is empty")
	}
	if sec.Title == "" {
		panic("workbench prefs: section title is empty")
	}
	if sec.Draw == nil {
		panic("workbench prefs: section Draw is nil")
	}
	return sec
}

// registerWorkbenchPrefsDefault 注册页面自带的默认区块。已有同名正式注册
// 时保持原样，不因 init 顺序覆盖后续模块提供的设置内容。
func registerWorkbenchPrefsDefault(sec workbenchPrefsSection) {
	sec = normalizeWorkbenchPrefsSection(sec)
	workbenchPrefsMu.Lock()
	defer workbenchPrefsMu.Unlock()
	if _, exists := workbenchPrefsSections[sec.Key]; exists {
		return
	}
	workbenchPrefsOrder = append(workbenchPrefsOrder, sec.Key)
	workbenchPrefsSections[sec.Key] = sec
}

// registerWorkbenchPrefsSection 注册或替换一个设置区块。Key、Title 不能为
// 空，Draw 不能为 nil；同名 Key 替换内容并保持原有顺序，新 Key 追加在末尾。
// 后续外观或快捷键模块在自己的 init 里注册同名区块即可接管默认内容。
func registerWorkbenchPrefsSection(sec workbenchPrefsSection) {
	sec = normalizeWorkbenchPrefsSection(sec)
	workbenchPrefsMu.Lock()
	defer workbenchPrefsMu.Unlock()
	if _, exists := workbenchPrefsSections[sec.Key]; !exists {
		workbenchPrefsOrder = append(workbenchPrefsOrder, sec.Key)
	}
	workbenchPrefsSections[sec.Key] = sec
}

// workbenchPrefsSnapshot 返回当前注册的设置区块，按注册顺序排列。
func workbenchPrefsSnapshot() []workbenchPrefsSection {
	workbenchPrefsMu.RLock()
	defer workbenchPrefsMu.RUnlock()
	out := make([]workbenchPrefsSection, 0, len(workbenchPrefsOrder))
	for _, key := range workbenchPrefsOrder {
		if sec, ok := workbenchPrefsSections[key]; ok {
			out = append(out, sec)
		}
	}
	return out
}

func workbenchPrefsByKey(key string) (workbenchPrefsSection, bool) {
	workbenchPrefsMu.RLock()
	defer workbenchPrefsMu.RUnlock()
	sec, ok := workbenchPrefsSections[key]
	return sec, ok
}

func p20Draw(a *App) {
	c := palette(false)
	admin := adminStateFor(a)
	ui.ScrollView().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(28, 40, 48),
		s.Background(c.Card), s.Font(kitFontSans),
	).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill), s.MaxWidth(720), s.AlignSelf(s.Center), s.Gap(20),
		).Children(func() {
			p20Header(c)
			for _, sec := range workbenchPrefsSnapshot() {
				sec := sec
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					kitSectionTitle(false, sec.Title).Style(s.LineHeight(1.5))
					ui.Dynamic(func() {
						_ = admin.rev.Get()
						cur, ok := workbenchPrefsByKey(sec.Key)
						if !ok {
							return
						}
						cur.Draw(a, c)
					})
				})
			}
			p20DataSection(a, admin, c)
		})
	})
}

func p20Header(c Colors) {
	ui.Column().Style(
		s.Width(s.Fill), s.PaddingBottom(18),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	).Children(func() {
		ui.Text("工作台偏好").Style(
			s.FontSize(kitFont(20)), s.FontWeight(s.Semibold), s.LetterSpacing(-0.4),
			s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		ui.Text("外观与快捷键的共享设置入口。").Style(
			s.FontSize(kitFont(13)), s.LineHeight(1.5), s.TextColor(c.Subtle), s.MarginTop(4),
		)
	})
}

func p20InfoRow(label, value string, mono bool, c Colors) {
	ui.Row().Style(s.Of(
		s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Gap(16), s.Padding(12, 0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(c.Line),
	)).Children(func() {
		ui.Text(label).Style(
			s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeBody)),
			s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(c.Ink),
		)
		style := []s.Attr{
			s.NoShrink(true), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
			s.LineHeight(1.5), s.TextColor(c.Muted), s.FontFeatures("tnum"),
		}
		if mono {
			style[0] = s.NoShrink(true)
			style[1] = s.Font(kitFontMono)
		}
		ui.Text(value).Style(style...)
	})
}

func p20Note(text string, c Colors) {
	ui.Text(text).Style(
		s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)), s.LineHeight(1.5),
		s.TextColor(c.Subtle), s.MarginTop(10),
	)
}

// p20AppearanceDefaults 是外观区块的默认说明；#145 接入主题与显示偏好时
// 注册同名 appearance 区块即可替换，不需要改动本页和外壳。
func p20AppearanceDefaults(a *App, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		p20InfoRow("当前主题", "01 浅色，02 至 18 深色", false, c)
		p20InfoRow("界面缩放", "100%", true, c)
		p20InfoRow("减弱动效", "跟随系统设置", false, c)
		p20Note("当前保持定稿默认，主题切换、字号、缩放与减弱动效的调整由本区块继续提供。", c)
	})
}

// p20ShortcutsDefaults 是快捷键区块的默认说明；#147 接入可配置快捷键时
// 注册同名 shortcuts 区块即可替换。
func p20ShortcutsDefaults(a *App, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		p20InfoRow("折叠或展开侧栏", "Ctrl+\\", true, c)
		p20InfoRow("命令面板", "Ctrl+K", true, c)
		p20InfoRow("关闭浮层", "Esc", true, c)
		p20Note("当前保持默认绑定，输入状态与中文组词时不触发折叠。查阅、修改与冲突提示由本区块继续提供。", c)
	})
}

func p20DataSection(a *App, admin *adminState, c Colors) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		kitSectionTitle(false, "演示数据").Style(s.LineHeight(1.5))
		ui.Dynamic(func() {
			_ = admin.rev.Get()
			status := a.WorkspaceStore().Status()
			summary := "仅内存模式，修改只在本次会话内保留。"
			if !status.Memory {
				summary = "已写入独立本地演示文件，写入 " + adminStorageWrites(status.Writes) + " 次。"
				if adminStorageAbnormal(status) {
					summary = "本地演示存储需要处理，当前修改只在内存中保留。"
				}
			}
			ui.Row().Style(s.Of(
				s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center),
				s.Justify(s.SpaceBetween), s.Gap(16), s.Padding(14, 16), s.Radius(10),
				s.Background(c.Well), s.BorderWidth(1), s.BorderColor(c.Strong),
			)).Children(func() {
				ui.Text(summary).Style(
					s.Grow(1), s.MinWidth(0), s.Font(kitFontSans), s.FontSize(kitFont(kitSizeCaption)),
					s.LineHeight(1.5), s.TextColor(c.Muted),
				)
				kitButton(false, kitBtnSecondary, "管理本地演示存储", func() {
					a.GoTo(ownerPage)
				})
			})
		})
	})
}
